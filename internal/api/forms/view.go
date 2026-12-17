package forms

import (
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// formViewerKey identifies viewers without storing IP: an HMAC of the IP; user agent is excluded as spoofable.
func formViewerKey(secret, ip string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ip))
	return hex.EncodeToString(mac.Sum(nil))
}

// viewSource names where a visitor came from, without keeping the full URL.
func viewSource(referer string) string {
	if referer == "" {
		return "direct"
	}
	parsed, err := url.Parse(referer)
	if err != nil || parsed.Hostname() == "" {
		return "direct"
	}
	return parsed.Hostname()
}

// viewDevice classifies the user agent into the device families the analytics page reports.
func viewDevice(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") || (strings.Contains(ua, "android") && !strings.Contains(ua, "mobile")):
		return "tablet"
	case strings.Contains(ua, "mobi") || strings.Contains(ua, "android") || strings.Contains(ua, "iphone"):
		return "mobile"
	default:
		return "desktop"
	}
}

// recordFormView stores a public view; anonymous callers resolve the form by URL, and failures never block the page.
func recordFormView(w http.ResponseWriter, r *http.Request) error {
	formId, err := shared.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	// mirror the page's display checks: a visitor seeing only "not accepting responses" or a login prompt is not a view
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if form.Active == nil || !*form.Active {
		// inactive forms are members-only, matching getOneForm
		member := false
		if userId != uuid.Nil {
			member, err = queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
				UserID:      userId,
				WorkspaceID: workspaceId,
			})
		}
		if err != nil || !member {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
	}
	if (form.AllowAnonymousResponses == nil || !*form.AllowAnonymousResponses) && userId == uuid.Nil {
		// login-only forms are open to any signed-in visitor, not just members
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	mongoDb, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	userAgent := r.Header.Get("User-Agent")
	viewerKey := formViewerKey(env.Env.SessionSecret, httpx.ClientIP(r))
	if err := mongostore.CreateFormView(r.Context(), mongoDb, mongostore.CreateFormViewParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
		ViewerKey:   viewerKey,
		Source:      viewSource(r.Header.Get("Referer")),
		Device:      viewDevice(userAgent),
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendStatus(w, http.StatusNoContent)
	return nil
}
