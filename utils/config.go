package utils

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/contrib/fiberi18n/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/joho/godotenv"
	"golang.org/x/text/language"
)

type Environment struct {
	Port         string
	AppName      string
	ServerMode   string
	IsProduction *bool

	PostgresUrl       string
	MongoUrl          string
	MongoDatabaseName string
	// RedisUrl enables shared short-lived state (rate limits, throttles) across
	// API instances; empty keeps everything in-process.
	RedisUrl string

	GmailPassword           string
	GmailAddress            string
	GoogleOauthCallbackUrl  string
	GoogleOauthClientId     string
	GoogleOauthClientSecret string
	// OAuthIssuerUrl swaps the Google provider for a generic OIDC one; only the
	// e2e stack sets it (to a mock provider), never a real deployment.
	OAuthIssuerUrl     string
	AuthClientCallback string
	FrontendUrl        string
	FrontendOrigin     string
	MailerEmail        string

	StripePublicKey  string
	StripePrivateKey string

	AwsRegion          string
	AwsBucketName      string
	AwsAccessKeyId     string
	AwsSecretAccessKey string
	// AwsSqsEndpoint points the SQS client at localstack in dev; empty means
	// the real AWS endpoint from the region.
	AwsSqsEndpoint string
	// AwsS3Endpoint is the server-side S3 endpoint (localstack/minio in dev).
	AwsS3Endpoint string
	// AwsS3PublicEndpoint is the endpoint written into presigned URLs, which
	// must be reachable by the browser: in dev the API runs in Docker but the
	// browser is on the host, so they can differ.
	AwsS3PublicEndpoint string

	WorkflowQueueEnabled      bool
	WorkflowJobsQueueUrl      string
	WorkflowWorkerConcurrency int

	AgentsEnabled           bool
	AgentModelProvider      string
	AgentModel              string
	AgentMeteringEnabled    bool
	AgentApiKey             string
	AgentBaseUrl            string
	AgentQueueEnabled       bool
	AgentJobsQueueUrl       string
	AgentWorkerConcurrency  int
	AgentMaxSteps           int
	AgentMaxToolCalls       int
	AgentMaxContextTokens   int
	AgentRateLimitPerMinute int
	AgentRateLimitBurst     int
	// AgentRunTimeout bounds one run; the worker also stops at step
	// boundaries, so this is the wall clock backstop.
	AgentRunTimeout time.Duration
	RetentionEnabled        bool
	// McpBaseUrl is the public MCP endpoint tokens are bound to; the issuer is
	// the OAuth authorization server's public URL.
	McpBaseUrl           string
	OAuthServerIssuerUrl string
	McpSessionSecret     string

	// ThumbnailQueueEnabled gates the thumbnail worker; the API never uses
	// these, it only serves the generated jpgs.
	ThumbnailQueueEnabled bool
	ThumbnailJobsQueueUrl string

	SeedDefaultPassword string
	SessionSecret       string
	// TwoFactorEncryptionKey encrypts 2FA secrets and signs 2FA challenges,
	// trusted-device tokens and WebAuthn ceremonies. It is deliberately
	// independent of SessionSecret so rotating the session key cannot lock
	// 2FA users out of their accounts.
	TwoFactorEncryptionKey string
	CookieDomain           string
	TrustedProxies         []string

	PasskeysEnabled bool
	WebauthnRpID    string
	WebauthnOrigins []string
}

var Env Environment

func getEnv(key string, defaultValue ...string) string {
	value := os.Getenv(key)
	if value == "" && len(defaultValue) > 0 {
		return defaultValue[0]
	}

	return value
}

func getEnvInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// SetupEnv loads the given env files and builds Env from the process
// environment. Variables already exported in the environment win over file
// values, and a missing file is expected when they come from the shell, so
// only real load errors are reported. With no paths it reads the environment
// as-is, which is how tests run.
func SetupEnv(paths ...string) {
	for _, path := range paths {
		if err := godotenv.Load(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Println("Error loading env file", path, err)
		}
	}

	serverMode := getEnv("SERVER_MODE", "development")
	isProduction := serverMode == "production"
	frontendURL := getEnv("FRONTEND_URL", "http://localhost:3000")
	frontendOrigin, err := frontendOriginFromURL(frontendURL)
	if err != nil {
		log.Fatal("FRONTEND_URL must be an absolute URL with a scheme and host")
	}
	frontendHost := ""
	if parsed, err := url.Parse(frontendURL); err == nil {
		frontendHost = parsed.Hostname()
	}
	webauthnRpID := getEnv("WEBAUTHN_RP_ID", frontendHost)
	webauthnOrigins := []string{}
	for _, origin := range strings.Split(getEnv("WEBAUTHN_RP_ORIGINS", frontendOrigin), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			webauthnOrigins = append(webauthnOrigins, origin)
		}
	}

	trustedProxies := []string{}
	for _, proxy := range strings.Split(getEnv("TRUSTED_PROXIES"), ",") {
		if proxy = strings.TrimSpace(proxy); proxy != "" {
			if net.ParseIP(proxy) == nil {
				if _, _, err := net.ParseCIDR(proxy); err != nil {
					log.Fatalf("TRUSTED_PROXIES contains invalid IP or CIDR %q", proxy)
				}
			}
			trustedProxies = append(trustedProxies, proxy)
		}
	}

	serverEnv := Environment{
		Port:         getEnv("PORT", "4000"),
		AppName:      getEnv("APP_NAME", "bizMate"),
		ServerMode:   serverMode,
		IsProduction: &isProduction,

		PostgresUrl:       getEnv("POSTGRES_URI", "postgres://genos:genos@postgresdb:5432/bizmatedb"),
		MongoUrl:          getEnv("MONGO_URI", "mongodb://genos:genos@mongodb:27017/bizmatedb?ssl=false&authSource=admin"),
		MongoDatabaseName: getEnv("MONGO_DATABASE_NAME", "bizmatedb"),
		RedisUrl:          getEnv("REDIS_URL"),

		GmailPassword:           getEnv("GMAIL_PASSWORD"),
		GmailAddress:            getEnv("GMAIL_ADDRESS"),
		GoogleOauthCallbackUrl:  getEnv("GOOGLE_OAUTH_CALLBACK_URL", "http://localhost:4000/auth/google/callback"),
		GoogleOauthClientId:     getEnv("GOOGLE_OAUTH_CLIENT_ID"),
		GoogleOauthClientSecret: getEnv("GOOGLE_OAUTH_CLIENT_SECRET"),
		OAuthIssuerUrl:          getEnv("OAUTH_ISSUER_URL"),
		AuthClientCallback:      getEnv("AUTH_CLIENT_CALLBACK", "http://localhost:3000/auth/login"),
		FrontendUrl:             strings.TrimRight(frontendURL, "/"),
		FrontendOrigin:          frontendOrigin,
		MailerEmail:             getEnv("MAILER_EMAIL"),

		StripePublicKey:  getEnv("STRIPE_PUBLIC_KEY"),
		StripePrivateKey: getEnv("STRIPE_PRIVATE_KEY"),

		AwsRegion:           getEnv("AWS_REGION"),
		AwsBucketName:       getEnv("AWS_BUCKET_NAME"),
		AwsAccessKeyId:      getEnv("AWS_ACCESS_KEY_ID"),
		AwsSecretAccessKey:  getEnv("AWS_SECRET_ACCESS_KEY"),
		AwsSqsEndpoint:      getEnv("AWS_ENDPOINT_URL_SQS"),
		AwsS3Endpoint:       getEnv("AWS_ENDPOINT_URL_S3", getEnv("AWS_ENDPOINT_URL")),
		AwsS3PublicEndpoint: getEnv("AWS_S3_PUBLIC_ENDPOINT", getEnv("AWS_ENDPOINT_URL_S3", getEnv("AWS_ENDPOINT_URL"))),

		WorkflowQueueEnabled:      getEnv("WORKFLOW_QUEUE_ENABLED", "false") == "true",
		WorkflowJobsQueueUrl:      getEnv("WORKFLOW_JOBS_QUEUE_URL"),
		WorkflowWorkerConcurrency: getEnvInt("WORKFLOW_WORKER_CONCURRENCY", 5),

		ThumbnailQueueEnabled: getEnv("THUMBNAIL_QUEUE_ENABLED", "false") == "true",
		ThumbnailJobsQueueUrl: getEnv("THUMBNAIL_JOBS_QUEUE_URL"),

		// the workspace policy is the real gate; this is only the global kill
		// switch, so it defaults on for self-hosted installs
		AgentsEnabled:           getEnv("AGENTS_ENABLED", "true") == "true",
		AgentModelProvider:      getEnv("AGENT_MODEL_PROVIDER", "openai_compatible"),
		AgentModel:              getEnv("AGENT_MODEL"),
		AgentMeteringEnabled:    getEnv("AGENT_METERING_ENABLED", "true") == "true",
		AgentApiKey:             getEnv("AGENT_API_KEY"),
		AgentBaseUrl:            getEnv("AGENT_BASE_URL"),
		AgentQueueEnabled:       getEnv("AGENT_QUEUE_ENABLED", "false") == "true",
		AgentJobsQueueUrl:       getEnv("AGENT_JOBS_QUEUE_URL"),
		AgentWorkerConcurrency:  getEnvInt("AGENT_WORKER_CONCURRENCY", 4),
		AgentMaxSteps:           getEnvInt("AGENT_MAX_STEPS", 20),
		AgentMaxToolCalls:       getEnvInt("AGENT_MAX_TOOL_CALLS", 30),
		AgentMaxContextTokens:   getEnvInt("AGENT_MAX_CONTEXT_TOKENS", 120000),
		AgentRateLimitPerMinute: getEnvInt("AGENT_RATE_LIMIT_PER_MINUTE", 60),
		AgentRateLimitBurst:     getEnvInt("AGENT_RATE_LIMIT_BURST", 120),
		AgentRunTimeout:         getEnvDuration("AGENT_RUN_TIMEOUT", 10*time.Minute),
		RetentionEnabled:        getEnv("RETENTION_ENABLED", "false") == "true",
		McpBaseUrl:              getEnv("MCP_BASE_URL", "http://localhost:4000/mcp"),
		OAuthServerIssuerUrl:    getEnv("OAUTH_SERVER_ISSUER_URL", "http://localhost:4000"),
		McpSessionSecret:        getEnv("MCP_SESSION_SECRET", ""),

		SeedDefaultPassword:    getEnv("SEED_DEFAULT_PASSWORD"),
		SessionSecret:          getEnv("SESSION_SECRET"),
		TwoFactorEncryptionKey: getEnv("TWO_FACTOR_ENCRYPTION_KEY"),
		CookieDomain:           getEnv("COOKIE_DOMAIN"),
		TrustedProxies:         trustedProxies,
		PasskeysEnabled:        getEnv("PASSKEYS_ENABLED", "false") == "true",
		WebauthnRpID:           webauthnRpID,
		WebauthnOrigins:        webauthnOrigins,
	}
	Env = serverEnv
}

// ValidateAPIEnv checks the settings only the HTTP API needs: session and 2FA
// secrets, passkeys, proxy trust and email. Workers never serve requests or
// authenticate users, so they call SetupEnv alone and do not need these.
func ValidateAPIEnv() {
	// signing JWTs with a weak/empty secret lets anyone forge admin sessions
	if len(Env.SessionSecret) < 32 {
		log.Fatal("SESSION_SECRET must be set to at least 32 characters of entropy — generate one with: openssl rand -base64 32")
	}

	// 2FA secrets, login challenges and trusted devices are keyed off this
	// secret; a weak one would make them forgeable and an empty one would
	// silently fall back to predictable key material
	if len(Env.TwoFactorEncryptionKey) < 32 {
		log.Fatal("TWO_FACTOR_ENCRYPTION_KEY must be set to at least 32 characters of entropy — generate one with: openssl rand -base64 32")
	}

	if Env.PasskeysEnabled && Env.WebauthnRpID == "" {
		log.Fatal("PASSKEYS_ENABLED requires a WebAuthn relying-party id: set FRONTEND_URL or WEBAUTHN_RP_ID")
	}

	// an empty trusted-proxy list behind a reverse proxy means every client
	// shares the proxy's IP — one rate-limit bucket for the whole user base
	if len(Env.TrustedProxies) == 0 {
		if *Env.IsProduction {
			log.Fatal("TRUSTED_PROXIES must be set in production to the reverse proxy's IP or CIDR (e.g. 127.0.0.1) — without it every client shares one rate-limit bucket")
		}
		log.Println("WARNING: TRUSTED_PROXIES is empty — if the server runs behind a reverse proxy, all clients share one rate-limit bucket. Set TRUSTED_PROXIES to the proxy's IP or CIDR.")
	}

	// signup verification and password recovery depend on email; without a
	// sender those flows silently do nothing
	if Env.MailerEmail == "" {
		if *Env.IsProduction {
			log.Fatal("MAILER_EMAIL must be set in production: without it signup verification and password recovery emails are never sent")
		}
		log.Println("WARNING: MAILER_EMAIL is empty — verification and password recovery emails will not be sent, and registration is refused")
	}
}

func frontendOriginFromURL(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("invalid frontend URL")
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host), nil
}

type Server struct {
	ExecDir         string
	AppConfig       fiber.Config
	CorsConfig      cors.Config
	RateLimitConfig limiter.Config
	I18nConfig      fiberi18n.Config
}

func NewServer() (Server, error) {
	exePath, err := os.Executable()
	if err != nil {
		return Server{}, err
	}
	exeDir := filepath.Dir(exePath)

	return Server{
		ExecDir:         exeDir,
		AppConfig:       getFiberConfig(),
		CorsConfig:      getCorsConfig(),
		RateLimitConfig: getRateLimitConfig(),
		I18nConfig:      getI18nConfig(exeDir),
	}, nil
}

func getFiberConfig() fiber.Config {
	return fiber.Config{
		CaseSensitive:     true,
		PassLocalsToViews: true,
		// WriteTimeout stays generous because exports stream large files to slow clients
		AppName:                 Env.AppName,
		RequestMethods:          []string{"GET", "POST", "HEAD", "OPTIONS"},
		Concurrency:             8192,
		ReadTimeout:             30 * time.Second,
		WriteTimeout:            5 * time.Minute,
		IdleTimeout:             2 * time.Minute,
		ServerHeader:            Env.AppName,
		DisableStartupMessage:   true,
		EnableTrustedProxyCheck: true,
		EnableIPValidation:      true,
		ProxyHeader:             "X-Forwarded-For",
		TrustedProxies:          Env.TrustedProxies,
		ErrorHandler: func(ctx *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			message := i18n.ToLocalString(ctx, "Something went wrong!")
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
				message = e.Message
			}
			// default status texts are English and live in the bundles; explicit
			// messages were localized at their call site and pass through as-is
			if _, ok := err.(*fiber.Error); ok && message == fiber.NewError(code).Message {
				message = i18n.ToLocalString(ctx, message)
			}
			return ctx.Status(code).JSON(contracts.ApiResponse[any]{
				Data:    nil,
				Success: false,
				Message: message,
			})
		},
	}
}

func getCorsConfig() cors.Config {
	return cors.Config{
		AllowCredentials: true,
		AllowOrigins:     Env.FrontendOrigin,
	}
}

func getRateLimitConfig() limiter.Config {
	max, err := strconv.Atoi(getEnv("RATE_LIMIT_MAX", "100"))
	if err != nil || max <= 0 {
		max = 100
	}
	config := limiter.Config{
		Max:               max,
		Expiration:        1 * time.Minute,
		LimiterMiddleware: limiter.SlidingWindow{},
	}
	// one counter across instances when Redis is configured; per-process otherwise
	if client := GetRedisClient(); client != nil {
		config.Storage = &redisStorage{client: client}
	}
	return config
}

func getI18nConfig(exeDir string) fiberi18n.Config {
	return fiberi18n.Config{
		FormatBundleFile: "json",
		RootPath:         Ternary(*Env.IsProduction, filepath.Join(exeDir, "i18n"), "./i18n"),
		DefaultLanguage:  language.English,
		AcceptLanguages:  []language.Tag{language.English, language.Hindi, language.Urdu},
		// normalize regional tags (hi-IN) the same way stored user locales are
		LangHandler: func(ctx *fiber.Ctx, _ string) string {
			return i18n.LangFromCtx(ctx)
		},
	}
}
