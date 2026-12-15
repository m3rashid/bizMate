package oauth

import (
	"encoding/json"
	"errors"
	"net/http"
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

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func protectedResourceMetadata(w http.ResponseWriter, _ *http.Request) error {
	utils.SendJSON(w, http.StatusOK, contracts.OAuthProtectedResourceMetadata{
		Resource:               utils.Env.McpBaseUrl,
		AuthorizationServers:   []string{utils.Env.OAuthServerIssuerUrl},
		BearerMethodsSupported: []string{"header"},
	})
	return nil
}

func authorizationServerMetadata(w http.ResponseWriter, _ *http.Request) error {
	issuer := strings.TrimRight(utils.Env.OAuthServerIssuerUrl, "/")
	utils.SendJSON(w, http.StatusOK, contracts.OAuthAuthorizationServerMetadata{
		Issuer:                            issuer,
		AuthorizationEndpoint:             issuer + "/api/oauth/authorize",
		TokenEndpoint:                     issuer + "/api/oauth/token",
		RegistrationEndpoint:              issuer + "/api/oauth/register",
		RevocationEndpoint:                issuer + "/api/oauth/revoke",
		ResponseTypesSupported:            []string{"code"},
		GrantTypesSupported:               []string{"authorization_code", "refresh_token"},
		CodeChallengeMethodsSupported:     []string{"S256"},
		TokenEndpointAuthMethodsSupported: []string{"none"},
		ScopesSupported:                   oauthdomain.KnownScopes,
	})
	return nil
}

func oauthJSONError(w http.ResponseWriter, _ *http.Request, status int, code, description string) error {
	w.Header().Set("Cache-Control", "no-store")
	body := contracts.OAuthError{Error: code}
	if description != "" {
		body.ErrorDescription = &description
	}
	utils.SendJSON(w, status, body)
	return nil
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

func limited(w http.ResponseWriter, r *http.Request, perMinute, burst float64) bool {
	if oauthLimiter.allow(utils.ClientIP(r), perMinute, burst) {
		return false
	}
	w.Header().Set("Retry-After", "60")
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
func validateClient(r *http.Request, queries *repository.Queries, clientID uuid.UUID, redirectURI, responseType, challenge, challengeMethod, resource string) (repository.OauthClient, error) {
	client, err := queries.GetOAuthClient(r.Context(), clientID)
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

func getAuthorize(w http.ResponseWriter, r *http.Request) error {
	if limited(w, r, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(w, r, http.StatusTooManyRequests, "slow_down", "too many requests")
	}
	userId := utils.UserIDFromContext(r.Context())
	if userId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	query := r.URL.Query()
	clientID, err := uuid.Parse(query.Get("client_id"))
	if err != nil {
		return oauthJSONError(w, r, http.StatusBadRequest, "invalid_client", "unknown client")
	}
	client, err := validateClient(
		r, queries, clientID,
		query.Get("redirect_uri"), query.Get("response_type"),
		query.Get("code_challenge"), query.Get("code_challenge_method"), query.Get("resource"),
	)
	if err != nil {
		return oauthJSONError(w, r, http.StatusBadRequest, err.Error(), "invalid authorization request")
	}
	if client.Status != "approved" {
		return oauthJSONError(w, r, http.StatusForbidden, "client_not_allowed", "This client is waiting for an admin to approve it")
	}

	workspaces, err := queries.GetCurrentUserWorkspaces(r.Context(), userId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	// only offer workspaces where this client is allowed and the user can
	// actually exercise the requested scopes (PRD AC-8)
	requested := oauthdomain.ParseScopes(query.Get("scope"))
	workspaceViews := []contracts.OAuthConsentWorkspace{}
	for _, workspace := range workspaces {
		externalPolicy := "allowlist"
		if policy, err := queries.GetWorkspaceAgentPolicy(r.Context(), workspace.ID); err == nil {
			externalPolicy = policy.ExternalPolicy
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusInternalServerError)
		}
		if externalPolicy == "closed" {
			continue
		}

		maxScopes := oauthdomain.KnownScopes
		allowed, err := queries.GetAllowedClient(r.Context(), repository.GetAllowedClientParams{WorkspaceID: workspace.ID, ClientID: client.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			if externalPolicy != "open" {
				continue
			}
		} else if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		} else {
			maxScopes = oauthdomain.UnmarshalStrings(allowed.MaxScopes)
		}

		userPermissions, err := permissionservice.GetUserPermissions(r.Context(), userId, workspace.ID)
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
		return oauthJSONError(w, r, http.StatusForbidden, "client_not_allowed", "This client is not allowed in any of your workspaces")
	}

	origin := ""
	if parsed, err := url.Parse(query.Get("redirect_uri")); err == nil {
		origin = parsed.Scheme + "://" + parsed.Host
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.OAuthConsent{
		Client:      contracts.OAuthConsentClient{ID: client.ID, Name: client.Name, Origin: origin},
		RedirectURI: query.Get("redirect_uri"),
		Scopes:      requested,
		State:       query.Get("state"),
		Resource:    query.Get("resource"),
		Workspaces:  workspaceViews,
	}, "Authorization request"))
	return nil
}

func decideAuthorize(w http.ResponseWriter, r *http.Request) error {
	if limited(w, r, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(w, r, http.StatusTooManyRequests, "slow_down", "too many requests")
	}
	userId := utils.UserIDFromContext(r.Context())
	if userId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	var body contracts.AuthorizeDecision
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return utils.NewError(http.StatusBadRequest)
	}

	workspaceID, err := uuid.Parse(body.WorkspaceID)
	if err != nil {
		return utils.NewError(http.StatusBadRequest)
	}
	clientID, err := uuid.Parse(body.ClientID)
	if err != nil {
		return utils.NewError(http.StatusBadRequest)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{UserID: userId, WorkspaceID: workspaceID})
	if err != nil || !member {
		return utils.NewError(http.StatusForbidden)
	}

	client, err := validateClient(r, queries, clientID, body.RedirectURI, body.ResponseType, body.CodeChallenge, body.CodeChallengeMethod, body.Resource)
	if err != nil {
		return oauthJSONError(w, r, http.StatusBadRequest, err.Error(), "invalid authorization request")
	}
	if _, err := queries.ClaimOAuthClientWorkspace(r.Context(), repository.ClaimOAuthClientWorkspaceParams{
		ID:          clientID,
		WorkspaceID: pgtype.UUID{Bytes: workspaceID, Valid: true},
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	// a dynamically registered client cannot obtain a code until an admin
	// approves it (the claim above makes it visible in that workspace)
	if client.Status != "approved" {
		return oauthJSONError(w, r, http.StatusForbidden, "client_not_allowed", "This client is waiting for an admin to approve it")
	}

	policy, err := queries.GetWorkspaceAgentPolicy(r.Context(), workspaceID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusInternalServerError)
	}
	externalPolicy := "allowlist"
	if err == nil {
		externalPolicy = policy.ExternalPolicy
	}
	if externalPolicy == "closed" {
		return oauthJSONError(w, r, http.StatusForbidden, "client_not_allowed", "External connections are disabled in this workspace")
	}

	maxScopes := oauthdomain.KnownScopes
	allowed, err := queries.GetAllowedClient(r.Context(), repository.GetAllowedClientParams{WorkspaceID: workspaceID, ClientID: clientID})
	if errors.Is(err, pgx.ErrNoRows) {
		if externalPolicy != "open" {
			return oauthJSONError(w, r, http.StatusForbidden, "client_not_allowed", "This client is not allowed in this workspace")
		}
	} else if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	} else {
		maxScopes = oauthdomain.UnmarshalStrings(allowed.MaxScopes)
	}

	granted := body.GrantedScopes
	if len(granted) == 0 {
		granted = oauthdomain.ParseScopes(body.Scope)
	}
	if err := oauthdomain.ValidateScopes(granted, maxScopes); err != nil {
		return oauthJSONError(w, r, http.StatusBadRequest, err.Error(), "invalid scope")
	}

	userPermissions, err := permissionservice.GetUserPermissions(r.Context(), userId, workspaceID)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !canUseAgents(userPermissions) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You do not have access to agents in this workspace"))
	}

	granted = capScopesToUser(granted, userPermissions)
	if len(granted) == 0 {
		return oauthJSONError(w, r, http.StatusForbidden, "invalid_scope", "You do not have permission for the requested scopes")
	}

	consentID, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	decision := "denied"
	if body.Decision == "approve" {
		decision = "approved"
	}
	if _, err := queries.CreateConsentGrant(r.Context(), repository.CreateConsentGrantParams{
		ID:          consentID,
		UserID:      userId,
		ClientID:    clientID,
		WorkspaceID: workspaceID,
		Scopes:      marshalScopes(granted),
		Decision:    decision,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	if decision != "approved" {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.OAuthRedirect{
			RedirectTo: redirectWith(body.RedirectURI, url.Values{"error": {"access_denied"}, "state": {body.State}}),
		}, "Denied"))
		return nil
	}

	code, err := (oauthdomain.Service{Queries: queries}).CreateCode(
		r.Context(), userId, workspaceID, clientID, body.RedirectURI, granted, body.CodeChallenge, body.Resource,
	)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.OAuthRedirect{
		RedirectTo: redirectWith(body.RedirectURI, url.Values{"code": {code}, "state": {body.State}}),
	}, "Approved"))
	return nil
}

func token(w http.ResponseWriter, r *http.Request) error {
	if limited(w, r, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(w, r, http.StatusTooManyRequests, "slow_down", "too many requests")
	}
	clientID, err := uuid.Parse(r.FormValue("client_id"))
	if err != nil {
		return oauthJSONError(w, r, http.StatusBadRequest, "invalid_client", "unknown client")
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return oauthJSONError(w, r, http.StatusInternalServerError, "server_error", "")
	}
	service := oauthdomain.Service{Queries: repository.New(pgConn)}

	var tokens oauthdomain.Tokens
	switch r.FormValue("grant_type") {
	case "authorization_code":
		tokens, err = service.ExchangeCode(
			r.Context(), clientID,
			r.FormValue("code"), r.FormValue("redirect_uri"),
			r.FormValue("code_verifier"), r.FormValue("resource"),
		)
	case "refresh_token":
		tokens, err = service.Refresh(r.Context(), clientID, r.FormValue("refresh_token"))
	default:
		return oauthJSONError(w, r, http.StatusBadRequest, "unsupported_grant_type", "")
	}

	if err != nil {
		if errors.Is(err, oauthdomain.ErrInvalidGrant) {
			return oauthJSONError(w, r, http.StatusBadRequest, "invalid_grant", "")
		}
		return oauthJSONError(w, r, http.StatusInternalServerError, "server_error", "")
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	utils.SendJSON(w, http.StatusOK, tokens)
	return nil
}

func registerClient(w http.ResponseWriter, r *http.Request) error {
	if limited(w, r, 10, 20) {
		return oauthJSONError(w, r, http.StatusTooManyRequests, "slow_down", "too many requests")
	}
	var body contracts.RegisterClientReqBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return oauthJSONError(w, r, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON")
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return oauthJSONError(w, r, http.StatusInternalServerError, "server_error", "")
	}
	client, err := (oauthdomain.Service{Queries: repository.New(pgConn)}).RegisterClient(r.Context(), body.ClientName, body.RedirectURIs)
	if err != nil {
		return oauthJSONError(w, r, http.StatusBadRequest, "invalid_client_metadata", err.Error())
	}

	w.Header().Set("Cache-Control", "no-store")
	utils.SendJSON(w, http.StatusCreated, contracts.OAuthClientRegistration{
		ClientID:                client.ID.String(),
		ClientName:              client.Name,
		RedirectURIs:            oauthdomain.UnmarshalStrings(client.RedirectUris),
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	})
	return nil
}

func revokeToken(w http.ResponseWriter, r *http.Request) error {
	if limited(w, r, float64(utils.Env.AgentRateLimitPerMinute), float64(utils.Env.AgentRateLimitBurst)) {
		return oauthJSONError(w, r, http.StatusTooManyRequests, "slow_down", "too many requests")
	}
	clientID, err := uuid.Parse(r.FormValue("client_id"))
	tokenValue := r.FormValue("token")
	if err == nil && tokenValue != "" {
		pgConn, dbErr := utils.GetPostgresDB()
		if dbErr == nil {
			_ = (oauthdomain.Service{Queries: repository.New(pgConn)}).Revoke(r.Context(), clientID, tokenValue)
		}
	}
	utils.SendStatus(w, http.StatusOK)
	return nil
}

func marshalScopes(scopes []string) []byte {
	raw, _ := json.Marshal(scopes)
	return raw
}
