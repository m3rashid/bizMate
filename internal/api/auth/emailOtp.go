package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/mailer"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	emailOtpTTL      = 10 * time.Minute
	emailOtpCooldown = 60 * time.Second
)

// shortcut: without REDIS_URL the cooldown is per-instance and resets on restart; with Redis it is shared.
var emailOtpRequests = authn.NewCooldown(10_000)

func claimEmailOtpRequest(userID uuid.UUID) bool {
	return emailOtpRequests.Allow("cooldown:email-otp:"+userID.String(), emailOtpCooldown)
}

func hashEmailOtp(code string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(code)))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func generateEmailOtp() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// requestEmailOtp emails a short-lived fallback code for a pending 2FA login.
func requestEmailOtp(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.TwoFactorChallengeReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	user, err := queries.GetUserById(r.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || !twoFactorChallengeMatches(user, email, tokenVersion) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Invalid or expired login challenge"))
	}
	if authn.IsLoginLocked(user.Email) {
		return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many attempts, try again in some time"))
	}
	if env.Env.MailerEmail == "" {
		return httpx.NewError(http.StatusServiceUnavailable, i18n.ToLocalStringCtx(r.Context(), "Email is not configured on this server"))
	}
	if !claimEmailOtpRequest(user.ID) {
		return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Wait a minute before requesting another code"))
	}

	code, err := generateEmailOtp()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.DeleteSettledEmailOtps(r.Context(), user.ID); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.CreateEmailOtp(r.Context(), repository.CreateEmailOtpParams{
		ID:        id,
		UserID:    user.ID,
		CodeHash:  hashEmailOtp(code),
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(emailOtpTTL), Valid: true},
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go func() {
		if err := mailer.Enqueue(context.Background(), queries, mailer.EmailLoginCodeToUser(user.Locale, user.Email, user.Name, code)); err != nil {
			jobs.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		}
	}()

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "If this account has email access, a login code is on its way")))
	return nil
}

// verifyEmailOtp consumes an emailed code; it is single-use and short-lived.
func verifyEmailOtp(r *http.Request, queries *repository.Queries, user repository.User, code string) bool {
	rows, err := queries.ConsumeEmailOtp(r.Context(), repository.ConsumeEmailOtpParams{
		UserID:   user.ID,
		CodeHash: hashEmailOtp(code),
	})
	return err == nil && rows > 0
}
