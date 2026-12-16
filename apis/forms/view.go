package forms

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// formViewerKey identifies a viewer for de-duplication without storing their
// IP: an HMAC of the IP keyed by the server secret. The user agent is
// deliberately not part of the key: it is fully client-controlled and every
// spoofed value used to create a new document.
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

// viewDevice classifies the user agent into the device families the analytics
// page reports.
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

// recordFormView stores one public view of a form for the form analytics
// page; the caller is anonymous, so the form is resolved by URL and a failed
// insert never blocks the form page.
func recordFormView(w http.ResponseWriter, r *http.Request) error {
	formId, err := utils.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	// mirror the page's display checks: a visitor who only sees "not accepting
	// responses" or a login prompt must not count as a view
	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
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
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
	}
	if (form.AllowAnonymousResponses == nil || !*form.AllowAnonymousResponses) && userId == uuid.Nil {
		// login-only forms are open to any signed-in visitor, not just members
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	userAgent := r.Header.Get("User-Agent")
	viewerKey := formViewerKey(utils.Env.SessionSecret, utils.ClientIP(r))
	if err := repository.CreateFormView(r.Context(), mongoDb, repository.CreateFormViewParams{
		FormID:      formId,
		WorkspaceID: workspaceId,
		ViewerKey:   viewerKey,
		Source:      viewSource(r.Header.Get("Referer")),
		Device:      viewDevice(userAgent),
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendStatus(w, http.StatusNoContent)
	return nil
}
