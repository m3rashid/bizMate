package auth

import (
	"time"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

// securityEventCodes are the account-security events shown in the personal
// feed; everything else in the activity log is workspace business.
var securityEventCodes = []string{
	user_login, user_logout, user_register,
	forgot_password, reset_password, verify_email, resend_verification_email,
	update_profile, change_password, change_email, delete_account, revoke_session,
	setup_2fa, enable_2fa, disable_2fa, regenerate_recovery_codes, two_factor_login,
	add_passkey, remove_passkey, passkey_login,
}

type securityActivityQuery struct {
	Code string `query:"code"`
	From string `query:"from"`
	To   string `query:"to"`
}

func parseSecurityActivityTime(ctx *fiber.Ctx, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return &parsed, nil
		}
	}
	return nil, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid date, use RFC3339 or YYYY-MM-DD"))
}

func getSecurityActivity(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	paginationRes := utils.PaginationResponse[repository.Log]{}
	if err := paginationRes.ParseQuery(ctx, 20); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	query := securityActivityQuery{}
	if err := ctx.QueryParser(&query); err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}
	filters := repository.ActivityFilters{Codes: securityEventCodes, Code: query.Code}
	from, err := parseSecurityActivityTime(ctx, query.From)
	if err != nil {
		return err
	}
	to, err := parseSecurityActivityTime(ctx, query.To)
	if err != nil {
		return err
	}
	if to != nil && query.To == to.Format("2006-01-02") {
		endOfDay := to.Add(24*time.Hour - time.Nanosecond)
		to = &endOfDay
	}
	filters.From, filters.To = from, to

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	user, err := repository.New(pgConn).GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	logs, err := repository.PaginateUserActivity(ctx.Context(), mongoConn, repository.PaginateUserActivityParams{
		Limit:     int64(paginationRes.Limit),
		Offset:    int64(paginationRes.CurrentPage-1) * int64(paginationRes.Limit),
		UserEmail: user.Email,
		Filters:   filters,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	count, err := repository.GetUserActivityCount(ctx.Context(), mongoConn, user.Email, filters)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = logs
	paginationRes.TotalDocs = count
	paginationRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Security activity fetched successfully")),
	)
}
