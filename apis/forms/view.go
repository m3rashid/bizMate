package forms

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// formViewerKey identifies a viewer for de-duplication without storing their
// IP: an HMAC of IP and user agent keyed by the server secret.
func formViewerKey(secret, ip, userAgent string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ip + "|" + userAgent))
	return hex.EncodeToString(mac.Sum(nil))
}

// recordFormView stores one public view of a form. Views feed the loop
// metric "share viewed within 24h"; the caller is anonymous, so the form is
// resolved by URL and a failed insert never blocks the form page.
func recordFormView(ctx *fiber.Ctx) error {
	formId, err := utils.StringToUuid(ctx.Params("formId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if _, err := repository.New(pgConn).GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	viewerKey := formViewerKey(utils.Env.SessionSecret, ctx.IP(), ctx.Get(fiber.HeaderUserAgent))
	if err := repository.CreateFormView(ctx.Context(), mongoDb, formId, workspaceId, viewerKey); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.SendStatus(fiber.StatusNoContent)
}
