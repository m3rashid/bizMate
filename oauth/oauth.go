// Package oauth implements the OAuth 2.1 authorization server that external
// agents use to connect to BizMate over MCP. It is Fiber-free.
package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"

	"bizMate/repository"
)

const (
	ScopeRead    = "mcp:read"
	ScopeDraft   = "mcp:draft"
	ScopeAct     = "mcp:act"
	ScopeOffline = "offline_access"

	CodePrefix    = "bzm_ac_"
	AccessPrefix  = "bzm_at_"
	RefreshPrefix = "bzm_rt_"

	AccessTokenTTL  = 30 * 60 // seconds
	RefreshTokenTTL = 30 * 24 * 60 * 60
	CodeTTL         = 60
)

var KnownScopes = []string{ScopeRead, ScopeDraft, ScopeAct, ScopeOffline}

var (
	ErrInvalidRequest       = errors.New("invalid_request")
	ErrInvalidClient        = errors.New("invalid_client")
	ErrInvalidGrant         = errors.New("invalid_grant")
	ErrUnsupportedGrantType = errors.New("unsupported_grant_type")
	ErrInvalidScope         = errors.New("invalid_scope")
	ErrAccessDenied         = errors.New("access_denied")
	ErrClientNotAllowed     = errors.New("client_not_allowed")
)

// NewSecret makes an opaque token with a recognizable prefix.
func NewSecret(prefix string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// HashSecret is what the database stores: tokens are never persisted in clear.
func HashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// VerifyPKCE checks an S256 challenge. "plain" is rejected.
func VerifyPKCE(challenge, method, verifier string) bool {
	if challenge == "" || verifier == "" {
		return false
	}
	if method != "" && method != "S256" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]) == challenge
}

// ParseScopes splits and de-duplicates a space-delimited scope string.
func ParseScopes(raw string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, field := range strings.Fields(raw) {
		if !seen[field] {
			seen[field] = true
			out = append(out, field)
		}
	}
	return out
}

func JoinScopes(scopes []string) string {
	return strings.Join(scopes, " ")
}

func IsKnownScope(scope string) bool {
	for _, known := range KnownScopes {
		if known == scope {
			return true
		}
	}
	return false
}

// ValidateScopes rejects unknown scopes and scopes outside the allowed set.
func ValidateScopes(requested, allowed []string) error {
	allowedSet := map[string]bool{}
	for _, scope := range allowed {
		allowedSet[scope] = true
	}
	for _, scope := range requested {
		if !IsKnownScope(scope) || !allowedSet[scope] {
			return ErrInvalidScope
		}
	}
	return nil
}

// RedirectURIMatches compares the requested URI against the registered list
// exactly: no prefix or wildcard matching.
func RedirectURIMatches(registered []string, candidate string) bool {
	if candidate == "" {
		return false
	}
	for _, uri := range registered {
		if uri == candidate {
			return true
		}
	}
	return false
}

// ValidRedirectURI is the registration-time rule: an absolute URI, no
// fragment, and https unless it is a loopback address.
func ValidRedirectURI(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Fragment != "" || parsed.Host == "" {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	if parsed.Scheme == "http" {
		host := parsed.Hostname()
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	return false
}

// MCPTierForScopes returns the highest MCP tier the granted scopes allow.
func MCPTierForScopes(scopes []string) string {
	tier := "none"
	for _, scope := range scopes {
		switch scope {
		case ScopeRead:
			if tier == "none" {
				tier = "read"
			}
		case ScopeDraft:
			if tier == "none" || tier == "read" {
				tier = "draft"
			}
		case ScopeAct:
			tier = "act"
		}
	}
	return tier
}

// agentObjectTypes are the domains a connected external agent can touch. They
// mirror the registry's tools; permissions are still intersected at call time.
var agentObjectTypes = []repository.ObjectType{
	repository.WorkspaceObjectType,
	repository.FormObjectType,
	repository.FormResponsesObjectType,
	repository.ActivityObjectType,
	repository.TaskObjectType,
	repository.ProjectObjectType,
	repository.CalendarEventObjectType,
	repository.WorkflowObjectType,
	repository.AgentObjectType,
}

// AgentScopesForOAuth turns coarse OAuth scopes into the agent scope rows the
// existing permission machinery understands. The OAuth scopes stay the outer
// envelope checked by the MCP pipeline.
func AgentScopesForOAuth(scopes []string) []repository.SingleRolePermission {
	level := repository.PermissionLevel(0)
	for _, scope := range scopes {
		switch scope {
		case ScopeRead:
			level |= repository.PermissionLevelRead
		case ScopeDraft:
			level |= repository.PermissionLevelCreate
		case ScopeAct:
			level |= repository.PermissionLevelCreate | repository.PermissionLevelUpdate
		}
	}
	if level == 0 {
		return nil
	}

	out := []repository.SingleRolePermission{}
	for _, objectType := range agentObjectTypes {
		out = append(out, repository.SingleRolePermission{ObjectType: objectType, Level: level})
	}
	return out
}
