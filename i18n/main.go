package i18n

import (
	"context"
	"embed"
	"net/http"
	"sync"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v2"
)

const (
	English = "en"
	Hindi   = "hi"
	Urdu    = "ur"
)

var (
	supportedLanguages    = []language.Tag{language.English, language.Hindi, language.Urdu}
	supportedLanguagesStr = []string{English, Hindi, Urdu}
	languageMatcher       = language.NewMatcher(supportedLanguages)
)

//go:embed en.json hi.json ur.json
var bundleFiles embed.FS

var (
	bundleOnce sync.Once
	bundle     *goi18n.Bundle
)

type langContextKey struct{}

// WithLang stores the resolved request language for handlers that no longer
// have a Fiber context.
func WithLang(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, langContextKey{}, lang)
}

// LangFromContext returns the request language, or English outside a request.
func LangFromContext(ctx context.Context) string {
	if lang, ok := ctx.Value(langContextKey{}).(string); ok && lang != "" {
		return lang
	}
	return English
}

// ToLocalStringCtx localizes a message from a plain request context.
func ToLocalStringCtx(ctx context.Context, key string) string {
	return ToLocalStringInLang(LangFromContext(ctx), key, nil)
}

// ToLocalStringCtxWithParams localizes an interpolated message from a plain request context.
func ToLocalStringCtxWithParams(ctx context.Context, key string, data map[string]interface{}) string {
	return ToLocalStringInLang(LangFromContext(ctx), key, data)
}

// Middleware resolves the request language once and stores it in the context,
// mirroring what the fiberi18n middleware does for the Fiber chain.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("lang")
		if lang == "" {
			lang = r.Header.Get("Accept-Language")
		}
		next.ServeHTTP(w, r.WithContext(WithLang(r.Context(), MatchLang(lang))))
	})
}

// MatchLang returns the supported language closest to raw (or English).
func MatchLang(raw string) string {
	tags, _, err := language.ParseAcceptLanguage(raw)
	if err != nil || len(tags) == 0 {
		return English
	}
	_, index, _ := languageMatcher.Match(tags...)
	return supportedLanguages[index].String()
}

// ToLocalStringInLang localizes outside a request (emails, background jobs).
func ToLocalStringInLang(lang, key string, data map[string]interface{}) string {
	localize, err := goi18n.NewLocalizer(getBundle(), MatchLang(lang)).Localize(&goi18n.LocalizeConfig{
		MessageID:    key,
		TemplateData: data,
	})
	if err != nil {
		return key
	}
	return localize
}

func getBundle() *goi18n.Bundle {
	bundleOnce.Do(func() {
		bundle = goi18n.NewBundle(language.English)
		// YAML parses the JSON bundles and applies the same simple key/value layout
		// the fiberi18n middleware already uses.
		bundle.RegisterUnmarshalFunc("json", yaml.Unmarshal)
		for _, locale := range supportedLanguagesStr {
			if _, err := bundle.ParseMessageFileBytes(mustReadBundle(locale+".json"), locale+".json"); err != nil {
				panic("i18n: " + err.Error())
			}
		}
	})
	return bundle
}

func mustReadBundle(name string) []byte {
	data, err := bundleFiles.ReadFile(name)
	if err != nil {
		panic("i18n: " + err.Error())
	}
	return data
}
