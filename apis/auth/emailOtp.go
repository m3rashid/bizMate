package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	emailOtpTTL      = 10 * time.Minute
	emailOtpCooldown = 60 * time.Second
)

// shortcut: in-memory per-instance cooldown, resets on restart; move to redis when the app scales past one instance
var emailOtpRequests = struct {
	sync.Mutex
	m map[uuid.UUID]time.Time
}{m: map[uuid.UUID]time.Time{}}

func emailOtpCooldownActive(userID uuid.UUID) bool {
	emailOtpRequests.Lock()
	defer emailOtpRequests.Unlock()

	if len(emailOtpRequests.m) > 10_000 {
		cutoff := time.Now().Add(-emailOtpCooldown)
		for id, at := range emailOtpRequests.m {
			if at.Before(cutoff) {
				delete(emailOtpRequests.m, id)
			}
		}
	}
	last, ok := emailOtpRequests.m[userID]
	return ok && time.Since(last) < emailOtpCooldown
}

func markEmailOtpRequest(userID uuid.UUID) {
	emailOtpRequests.Lock()
	defer emailOtpRequests.Unlock()
	emailOtpRequests.m[userID] = time.Now()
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

type twoFactorChallengeReq struct {
	Challenge string `json:"challenge" validate:"required"`
}

// requestEmailOtp emails a short-lived fallback code for a pending 2FA login.
func requestEmailOtp(ctx *fiber.Ctx) error {
	reqBody := twoFactorChallengeReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	userID, email, tokenVersion, err := parseTwoFactorChallenge(reqBody.Challenge)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired login challenge"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	user, err := queries.GetUserById(ctx.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || !twoFactorChallengeMatches(user, email, tokenVersion) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Invalid or expired login challenge"))
	}
	if utils.IsLoginLocked(user.Email) {
		return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "Too many attempts, try again in some time"))
	}
	if utils.Env.MailerEmail == "" {
		return fiber.NewError(fiber.StatusServiceUnavailable, i18n.ToLocalString(ctx, "Email is not configured on this server"))
	}
	if emailOtpCooldownActive(user.ID) {
		return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "Wait a minute before requesting another code"))
	}

	code, err := generateEmailOtp()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := queries.DeleteSettledEmailOtps(ctx.Context(), user.ID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := queries.CreateEmailOtp(ctx.Context(), repository.CreateEmailOtpParams{
		ID:        id,
		UserID:    user.ID,
		CodeHash:  hashEmailOtp(code),
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(emailOtpTTL), Valid: true},
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	markEmailOtpRequest(user.ID)

	go func() {
		if err := mailer.EmailLoginCodeToUser(user.Locale, user.Email, user.Name, code).Send(); err != nil {
			utils.LogError(two_factor_login, user.Email, uuid.Nil, repository.UserObjectType, repository.LogData{"error": err.Error()})
		}
	}()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "If this account has email access, a login code is on its way")),
	)
}

// verifyEmailOtp consumes an emailed code; it is single-use and short-lived.
func verifyEmailOtp(ctx *fiber.Ctx, queries *repository.Queries, user repository.User, code string) bool {
	rows, err := queries.ConsumeEmailOtp(ctx.Context(), repository.ConsumeEmailOtpParams{
		UserID:   user.ID,
		CodeHash: hashEmailOtp(code),
	})
	return err == nil && rows > 0
}
