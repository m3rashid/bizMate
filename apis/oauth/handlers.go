package oauth

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	oauthdomain "bizMate/services/oauth"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func protectedResourceMetadata(ctx *fiber.Ctx) error {
	return ctx.JSON(fiber.Map{
		"resource":                 utils.Env.McpBaseUrl,
		"authorization_servers":    []string{utils.Env.OAuthServerIssuerUrl},
		"bearer_methods_supported": []string{"header"},
	})
}

func authorizationServerMetadata(ctx *fiber.Ctx) error {
	issuer := strings.TrimRight(utils.Env.OAuthServerIssuerUrl, "/")
	return ctx.JSON(fiber.Map{
		"issuer":                                issuer,
		"authorization_endpoint":                issuer + "/api/oauth/authorize",
		"token_endpoint":                        issuer + "/api/oauth/token",
		"registration_endpoint":                 issuer + "/api/oauth/register",
		"revocation_endpoint":                   issuer + "/api/oauth/revoke",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                      oauthdomain.KnownScopes,
	})
}

func oauthJSONError(ctx *fiber.Ctx, status int, code, description string) error {
	ctx.Set("Cache-Control", "no-store")
	body := fiber.Map{"error": code}
	if description != "" {
		body["error_description"] = description
	}
	return ctx.Status(status).JSON(body)
}

func redirectWith(base string, values url.Values) string {
	parsed, err := url.Parse(base)
	if err != nil {
		return base
	}
	query := parsed.Query()
	for key, items := range values {
		for _, item := range items {
			query.Set(key, item)
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

var oauthLimiter = newIPLimiter()

type ipLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*ipBucket
	lastSweep time.Time
}

type ipBucket struct {
	tokens float64
	last   time.Time
}

func newIPLimiter() *ipLimiter {
	return &ipLimiter{buckets: map[string]*ipBucket{}, lastSweep: time.Now()}
}

// allow consumes one token for ip, refilling at perMinute up to burst.
func (l *ipLimiter) allow(ip string, perMinute, burst float64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	if now.Sub(l.lastSweep) > time.Hour {
		for key, bucket := range l.buckets {
			if now.Sub(bucket.last) > time.Hour {
				delete(l.buckets, key)
			}
		}
		l.lastSweep = now
	}

	bucket, ok := l.buckets[ip]
	if !ok {
		bucket = &ipBucket{tokens: burst, last: now}
		l.buckets[ip] = bucket
	}
	bucket.tokens += now.Sub(bucket.last).Minutes() * perMinute
	if bucket.tokens > burst {
		bucket.tokens = burst
	}
	bucket.last = now
	if bucket.tokens < 1 {
		return false
	}
	bucket.tokens--
	return true
}

func limited(ctx *fiber.Ctx, perMinute, burst float64) bool {
	if oauthLimiter.allow(ctx.IP(), perMinute, burst) {
		return false
	}
	ctx.Set("Retry-After", "60")
	return true
}

// capScopesToUser drops scopes the user has no permission to exercise. The
// workspace is chosen at decision time, so this can only run on POST.
func capScopesToUser(scopes []string, permissions repository.RolePermissions) []string {
	out := []string{}
	for _, scope := range scopes {
		if scope == oauthdomain.ScopeOffline {
			out = append(out, scope)
			continue
		}
		level := repository.PermissionLevelRead
		switch scope {
		case oauthdomain.ScopeDraft:
			level = repository.PermissionLevelCreate
		case oauthdomain.ScopeAct:
			level = repository.PermissionLevelUpdate
		}
		if userCanAny(permissions, level) {
			out = append(out, scope)
		}
	}
	return out
}

func userCanAny(permissions repository.RolePermissions, level repository.PermissionLevel) bool {
	for _, permission := range permissions {
		if permission.ObjectID != uuid.Nil {
			continue
		}
		if permission.ObjectType == repository.WorkspaceObjectType && permission.Level == repository.PermissionLevelAdmin {
			return true
		}
		if permission.Level&level != 0 {
			return true
		}
	}
	return false
}

func canUseAgents(permissions repository.RolePermissions) bool {
	for _, permission := range permissions {
		if permission.ObjectID != uuid.Nil {
			continue
		}
		if permission.ObjectType == repository.WorkspaceObjectType && permission.Level == repository.PermissionLevelAdmin {
			return true
		}
		if permission.ObjectType == repository.AgentObjectType && permission.Level&repository.PermissionLevelRead != 0 {
			return true
		}
	}
	return false
}

// validateClient checks the client exists, is allowed to use this redirect URI,
// and that the request is a PKCE authorization-code request for our MCP
// resource.
func validateClient(ctx *fiber.Ctx, queries *repository.Queries, clientID uuid.UUID, redirectURI, responseType, challenge, challengeMethod, resource string) (repository.OauthClient, error) {
	client, err := queries.GetOAuthClient(ctx.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.OauthClient{}, oauthdomain.ErrInvalidClient
	}
	if err != nil {
		return repository.OauthClient{}, err
	}
	if responseType != "code" || challenge == "" || challengeMethod != "S256" || resource != utils.Env.McpBaseUrl {
		return repository.OauthClient{}, oauthdomain.ErrInvalidRequest
	}
	if !oauthdomain.RedirectURIMatches(oauthdomain.UnmarshalStrings(client.RedirectUris), redirectURI) {
		return repository.OauthClient{}, oauthdomain.ErrInvalidRequest
	}
	return client, nil
}

// intersectScopes keeps the requested scopes the client is allowed to use.
func intersectScopes(requested, allowed []string) []string {
	allowedSet := map[string]bool{}
	for _, scope := range allowed {
		allowedSet[scope] = true
	}
	out := []string{}
	for _, scope := range requested {
		if allowedSet[scope] {
			out = append(out, scope)
		}
	}
	return out
}

func getAuthorize(ctx *fiber.Ctx) error {
	if limited(ctx, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(ctx, fiber.StatusTooManyRequests, "slow_down", "too many requests")
	}
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	clientID, err := uuid.Parse(ctx.Query("client_id"))
	if err != nil {
		return oauthJSONError(ctx, fiber.StatusBadRequest, "invalid_client", "unknown client")
	}
	client, err := validateClient(
		ctx, queries, clientID,
		ctx.Query("redirect_uri"), ctx.Query("response_type"),
		ctx.Query("code_challenge"), ctx.Query("code_challenge_method"), ctx.Query("resource"),
	)
	if err != nil {
		return oauthJSONError(ctx, fiber.StatusBadRequest, err.Error(), "invalid authorization request")
	}
	if client.Status != "approved" {
		return oauthJSONError(ctx, fiber.StatusForbidden, "client_not_allowed", "This client is waiting for an admin to approve it")
	}

	workspaces, err := queries.GetCurrentUserWorkspaces(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// only offer workspaces where this client is allowed and the user can
	// actually exercise the requested scopes (PRD AC-8)
	requested := oauthdomain.ParseScopes(ctx.Query("scope"))
	workspaceViews := []contracts.OAuthConsentWorkspace{}
	for _, workspace := range workspaces {
		externalPolicy := "allowlist"
		if policy, err := queries.GetWorkspaceAgentPolicy(ctx.Context(), workspace.ID); err == nil {
			externalPolicy = policy.ExternalPolicy
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if externalPolicy == "closed" {
			continue
		}

		maxScopes := oauthdomain.KnownScopes
		allowed, err := queries.GetAllowedClient(ctx.Context(), repository.GetAllowedClientParams{WorkspaceID: workspace.ID, ClientID: client.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			if externalPolicy != "open" {
				continue
			}
		} else if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		} else {
			maxScopes = oauthdomain.UnmarshalStrings(allowed.MaxScopes)
		}

		userPermissions, err := permissionservice.GetUserPermissions(ctx.Context(), userId, workspace.ID)
		if err != nil || !canUseAgents(userPermissions) {
			continue
		}
		granted := capScopesToUser(intersectScopes(requested, maxScopes), userPermissions)
		if len(granted) == 0 {
			continue
		}
		workspaceViews = append(workspaceViews, contracts.OAuthConsentWorkspace{ID: workspace.ID, Name: workspace.Name, Scopes: granted})
	}
	if len(workspaceViews) == 0 {
		return oauthJSONError(ctx, fiber.StatusForbidden, "client_not_allowed", "This client is not allowed in any of your workspaces")
	}

	origin := ""
	if parsed, err := url.Parse(ctx.Query("redirect_uri")); err == nil {
		origin = parsed.Scheme + "://" + parsed.Host
	}

	return ctx.JSON(utils.SendResponse(contracts.OAuthConsent{
		Client:      contracts.OAuthConsentClient{ID: client.ID, Name: client.Name, Origin: origin},
		RedirectURI: ctx.Query("redirect_uri"),
		Scopes:      requested,
		State:       ctx.Query("state"),
		Resource:    ctx.Query("resource"),
		Workspaces:  workspaceViews,
	}, "Authorization request"))
}

type authorizeDecision struct {
	ClientID            string   `json:"client_id"`
	RedirectURI         string   `json:"redirect_uri"`
	ResponseType        string   `json:"response_type"`
	Scope               string   `json:"scope"`
	State               string   `json:"state"`
	CodeChallenge       string   `json:"code_challenge"`
	CodeChallengeMethod string   `json:"code_challenge_method"`
	Resource            string   `json:"resource"`
	WorkspaceID         string   `json:"workspace_id"`
	Decision            string   `json:"decision"`
	GrantedScopes       []string `json:"granted_scopes"`
}

func decideAuthorize(ctx *fiber.Ctx) error {
	if limited(ctx, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(ctx, fiber.StatusTooManyRequests, "slow_down", "too many requests")
	}
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	var body authorizeDecision
	if err := ctx.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	workspaceID, err := uuid.Parse(body.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}
	clientID, err := uuid.Parse(body.ClientID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	member, err := queries.IsUserWorkspaceMember(ctx.Context(), repository.IsUserWorkspaceMemberParams{UserID: userId, WorkspaceID: workspaceID})
	if err != nil || !member {
		return fiber.NewError(fiber.StatusForbidden)
	}

	client, err := validateClient(ctx, queries, clientID, body.RedirectURI, body.ResponseType, body.CodeChallenge, body.CodeChallengeMethod, body.Resource)
	if err != nil {
		return oauthJSONError(ctx, fiber.StatusBadRequest, err.Error(), "invalid authorization request")
	}
	if _, err := queries.ClaimOAuthClientWorkspace(ctx.Context(), repository.ClaimOAuthClientWorkspaceParams{
		ID:          clientID,
		WorkspaceID: pgtype.UUID{Bytes: workspaceID, Valid: true},
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	// a dynamically registered client cannot obtain a code until an admin
	// approves it (the claim above makes it visible in that workspace)
	if client.Status != "approved" {
		return oauthJSONError(ctx, fiber.StatusForbidden, "client_not_allowed", "This client is waiting for an admin to approve it")
	}

	policy, err := queries.GetWorkspaceAgentPolicy(ctx.Context(), workspaceID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	externalPolicy := "allowlist"
	if err == nil {
		externalPolicy = policy.ExternalPolicy
	}
	if externalPolicy == "closed" {
		return oauthJSONError(ctx, fiber.StatusForbidden, "client_not_allowed", "External connections are disabled in this workspace")
	}

	maxScopes := oauthdomain.KnownScopes
	allowed, err := queries.GetAllowedClient(ctx.Context(), repository.GetAllowedClientParams{WorkspaceID: workspaceID, ClientID: clientID})
	if errors.Is(err, pgx.ErrNoRows) {
		if externalPolicy != "open" {
			return oauthJSONError(ctx, fiber.StatusForbidden, "client_not_allowed", "This client is not allowed in this workspace")
		}
	} else if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	} else {
		maxScopes = oauthdomain.UnmarshalStrings(allowed.MaxScopes)
	}

	granted := body.GrantedScopes
	if len(granted) == 0 {
		granted = oauthdomain.ParseScopes(body.Scope)
	}
	if err := oauthdomain.ValidateScopes(granted, maxScopes); err != nil {
		return oauthJSONError(ctx, fiber.StatusBadRequest, err.Error(), "invalid scope")
	}

	userPermissions, err := permissionservice.GetUserPermissions(ctx.Context(), userId, workspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !canUseAgents(userPermissions) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You do not have access to agents in this workspace"))
	}

	granted = capScopesToUser(granted, userPermissions)
	if len(granted) == 0 {
		return oauthJSONError(ctx, fiber.StatusForbidden, "invalid_scope", "You do not have permission for the requested scopes")
	}

	consentID, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	decision := "denied"
	if body.Decision == "approve" {
		decision = "approved"
	}
	if _, err := queries.CreateConsentGrant(ctx.Context(), repository.CreateConsentGrantParams{
		ID:          consentID,
		UserID:      userId,
		ClientID:    clientID,
		WorkspaceID: workspaceID,
		Scopes:      marshalScopes(granted),
		Decision:    decision,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if decision != "approved" {
		return ctx.JSON(utils.SendResponse(contracts.OAuthRedirect{
			RedirectTo: redirectWith(body.RedirectURI, url.Values{"error": {"access_denied"}, "state": {body.State}}),
		}, "Denied"))
	}

	code, err := (oauthdomain.Service{Queries: queries}).CreateCode(
		ctx.Context(), userId, workspaceID, clientID, body.RedirectURI, granted, body.CodeChallenge, body.Resource,
	)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.JSON(utils.SendResponse(contracts.OAuthRedirect{
		RedirectTo: redirectWith(body.RedirectURI, url.Values{"code": {code}, "state": {body.State}}),
	}, "Approved"))
}

func token(ctx *fiber.Ctx) error {
	if limited(ctx, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(ctx, fiber.StatusTooManyRequests, "slow_down", "too many requests")
	}
	clientID, err := uuid.Parse(ctx.FormValue("client_id"))
	if err != nil {
		return oauthJSONError(ctx, fiber.StatusBadRequest, "invalid_client", "unknown client")
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return oauthJSONError(ctx, fiber.StatusInternalServerError, "server_error", "")
	}
	service := oauthdomain.Service{Queries: repository.New(pgConn)}

	var tokens oauthdomain.Tokens
	switch ctx.FormValue("grant_type") {
	case "authorization_code":
		tokens, err = service.ExchangeCode(
			ctx.Context(), clientID,
			ctx.FormValue("code"), ctx.FormValue("redirect_uri"),
			ctx.FormValue("code_verifier"), ctx.FormValue("resource"),
		)
	case "refresh_token":
		tokens, err = service.Refresh(ctx.Context(), clientID, ctx.FormValue("refresh_token"))
	default:
		return oauthJSONError(ctx, fiber.StatusBadRequest, "unsupported_grant_type", "")
	}

	if err != nil {
		if errors.Is(err, oauthdomain.ErrInvalidGrant) {
			return oauthJSONError(ctx, fiber.StatusBadRequest, "invalid_grant", "")
		}
		return oauthJSONError(ctx, fiber.StatusInternalServerError, "server_error", "")
	}

	ctx.Set("Cache-Control", "no-store")
	ctx.Set("Pragma", "no-cache")
	return ctx.JSON(tokens)
}

func registerClient(ctx *fiber.Ctx) error {
	if limited(ctx, 10, 20) {
		return oauthJSONError(ctx, fiber.StatusTooManyRequests, "slow_down", "too many requests")
	}
	var body struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := ctx.BodyParser(&body); err != nil {
		return oauthJSONError(ctx, fiber.StatusBadRequest, "invalid_client_metadata", "invalid JSON")
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return oauthJSONError(ctx, fiber.StatusInternalServerError, "server_error", "")
	}
	client, err := (oauthdomain.Service{Queries: repository.New(pgConn)}).RegisterClient(ctx.Context(), body.ClientName, body.RedirectURIs)
	if err != nil {
		return oauthJSONError(ctx, fiber.StatusBadRequest, "invalid_client_metadata", err.Error())
	}

	ctx.Set("Cache-Control", "no-store")
	return ctx.Status(fiber.StatusCreated).JSON(fiber.Map{
		"client_id":                  client.ID,
		"client_name":                client.Name,
		"redirect_uris":              oauthdomain.UnmarshalStrings(client.RedirectUris),
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

func revokeToken(ctx *fiber.Ctx) error {
	if limited(ctx, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(ctx, fiber.StatusTooManyRequests, "slow_down", "too many requests")
	}
	clientID, err := uuid.Parse(ctx.FormValue("client_id"))
	tokenValue := ctx.FormValue("token")
	if err == nil && tokenValue != "" {
		pgConn, dbErr := utils.GetPostgresDB()
		if dbErr == nil {
			_ = (oauthdomain.Service{Queries: repository.New(pgConn)}).Revoke(ctx.Context(), clientID, tokenValue)
		}
	}
	return ctx.SendStatus(fiber.StatusOK)
}

func marshalScopes(scopes []string) []byte {
	raw, _ := json.Marshal(scopes)
	return raw
}
