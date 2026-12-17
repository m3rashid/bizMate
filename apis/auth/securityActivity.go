package auth

import (
	"net/http"
	"time"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
)

// securityEventCodes are the account-security events in the personal feed; everything else is workspace business.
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

func parseSecurityActivityTime(r *http.Request, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return &parsed, nil
		}
	}
	return nil, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid date, use RFC3339 or YYYY-MM-DD"))
}

func getSecurityActivity(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	paginationRes := httpx.PaginationResponse[repository.Log]{}
	paginationRes.ParseQueryHTTP(r, 20)

	values := r.URL.Query()
	query := securityActivityQuery{Code: values.Get("code"), From: values.Get("from"), To: values.Get("to")}
	filters := repository.ActivityFilters{Codes: securityEventCodes, Code: query.Code}
	from, err := parseSecurityActivityTime(r, query.From)
	if err != nil {
		return err
	}
	to, err := parseSecurityActivityTime(r, query.To)
	if err != nil {
		return err
	}
	if to != nil && query.To == to.Format("2006-01-02") {
		endOfDay := to.Add(24*time.Hour - time.Nanosecond)
		to = &endOfDay
	}
	filters.From, filters.To = from, to

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	user, err := repository.New(pgConn).GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}

	mongoConn, err := dbx.GetMongoDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	logs, err := repository.PaginateUserActivity(r.Context(), mongoConn, repository.PaginateUserActivityParams{
		Limit:     int64(paginationRes.Limit),
		Offset:    int64(paginationRes.Page-1) * int64(paginationRes.Limit),
		UserEmail: user.Email,
		Filters:   filters,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	count, err := repository.GetUserActivityCount(r.Context(), mongoConn, user.Email, filters)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = logs
	paginationRes.TotalDocs = count
	paginationRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Security activity fetched successfully")))
	return nil
}
