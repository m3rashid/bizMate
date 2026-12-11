package utils

import (
	"bizMate/i18n"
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
	"github.com/gofiber/fiber/v2/middleware/favicon"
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

	SeedDefaultPassword string
	SessionSecret       string
	CookieDomain        string
	TrustedProxies      []string
}

var Env Environment

func getEnv(key string, defaultValue ...string) string {
	value := os.Getenv(key)
	if value == "" && len(defaultValue) > 0 {
		return defaultValue[0]
	}

	return value
}

func SetupEnv() {
	err := godotenv.Load(".env.local") // this will fail in production because we set environment variables in the server directly
	if err != nil {
		fmt.Println("Error loading .env file", err)
	}

	serverMode := getEnv("SERVER_MODE", "development")
	isProduction := serverMode == "production"
	frontendURL := getEnv("FRONTEND_URL", "http://localhost:3000")
	frontendOrigin, err := frontendOriginFromURL(frontendURL)
	if err != nil {
		log.Fatal("FRONTEND_URL must be an absolute URL with a scheme and host")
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

		AwsRegion:          getEnv("AWS_REGION"),
		AwsBucketName:      getEnv("AWS_BUCKET_NAME"),
		AwsAccessKeyId:     getEnv("AWS_ACCESS_KEY_ID"),
		AwsSecretAccessKey: getEnv("AWS_SECRET_ACCESS_KEY"),

		SeedDefaultPassword: getEnv("SEED_DEFAULT_PASSWORD"),
		SessionSecret:       getEnv("SESSION_SECRET"),
		CookieDomain:        getEnv("COOKIE_DOMAIN"),
		TrustedProxies:      trustedProxies,
	}
	Env = serverEnv

	// signing JWTs with a weak/empty secret lets anyone forge admin sessions
	if len(Env.SessionSecret) < 32 {
		log.Fatal("SESSION_SECRET must be set to at least 32 characters of entropy — generate one with: openssl rand -base64 32")
	}

	// an empty trusted-proxy list behind a reverse proxy means every client
	// shares the proxy's IP — one rate-limit bucket for the whole user base
	if len(trustedProxies) == 0 {
		if isProduction {
			log.Fatal("TRUSTED_PROXIES must be set in production to the reverse proxy's IP or CIDR (e.g. 127.0.0.1) — without it every client shares one rate-limit bucket")
		}
		log.Println("WARNING: TRUSTED_PROXIES is empty — if the server runs behind a reverse proxy, all clients share one rate-limit bucket. Set TRUSTED_PROXIES to the proxy's IP or CIDR.")
	}

	// signup verification and password recovery depend on email; without a
	// sender those flows silently do nothing
	if Env.MailerEmail == "" {
		if isProduction {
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

type PublicFolderConfig struct {
	Path   string
	Config fiber.Static
}

type Server struct {
	ExecDir            string
	AppConfig          fiber.Config
	CorsConfig         cors.Config
	FaviconConfig      favicon.Config
	RateLimitConfig    limiter.Config
	I18nConfig         fiberi18n.Config
	PublicFolderConfig PublicFolderConfig
}

func NewServer() (Server, error) {
	exePath, err := os.Executable()
	if err != nil {
		return Server{}, err
	}
	exeDir := filepath.Dir(exePath)

	return Server{
		ExecDir:            exeDir,
		AppConfig:          getFiberConfig(),
		CorsConfig:         getCorsConfig(),
		FaviconConfig:      getFaviconConfig(exeDir),
		RateLimitConfig:    getRateLimitConfig(),
		I18nConfig:         getI18nConfig(exeDir),
		PublicFolderConfig: getPublicConfig(exeDir),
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
			return ctx.Status(code).JSON(fiber.Map{
				"data":    nil,
				"success": false,
				"message": message,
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

func getFaviconConfig(exeDir string) favicon.Config {
	return favicon.Config{
		URL:  "/favicon.ico",
		File: Ternary(*Env.IsProduction, filepath.Join(exeDir, "public/icons/favicon.ico"), "./public/icons/favicon.ico"),
	}
}

func getRateLimitConfig() limiter.Config {
	max, err := strconv.Atoi(getEnv("RATE_LIMIT_MAX", "100"))
	if err != nil || max <= 0 {
		max = 100
	}
	return limiter.Config{
		Max:               max,
		Expiration:        1 * time.Minute,
		LimiterMiddleware: limiter.SlidingWindow{},
	}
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

func getPublicConfig(exeDir string) PublicFolderConfig {
	return PublicFolderConfig{
		Path:   Ternary(*Env.IsProduction, filepath.Join(exeDir, "public"), "./public"),
		Config: fiber.Static{MaxAge: 3600, CacheDuration: 10 * time.Second},
	}
}
