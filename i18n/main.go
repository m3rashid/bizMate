package i18n

import (
	"embed"
	"sync"

	"github.com/gofiber/contrib/fiberi18n/v2"
	"github.com/gofiber/fiber/v2"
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

func ToLocalString(ctx *fiber.Ctx, key string) string {
	localize, err := fiberi18n.Localize(ctx, key)
	if err != nil {
		return key
	}
	return localize
}

// ToLocalStringWithParams localizes a message that interpolates template data.
func ToLocalStringWithParams(ctx *fiber.Ctx, key string, data map[string]interface{}) string {
	localize, err := fiberi18n.Localize(ctx, &goi18n.LocalizeConfig{
		MessageID:    key,
		TemplateData: data,
	})
	if err != nil {
		return key
	}
	return localize
}

// LangFromCtx resolves the request language the way the fiberi18n middleware does.
func LangFromCtx(ctx *fiber.Ctx) string {
	if lang := ctx.Query("lang"); lang != "" {
		return MatchLang(lang)
	}
	return MatchLang(ctx.Get("Accept-Language"))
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
