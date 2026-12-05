package i18n

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gofiber/contrib/fiberi18n/v2"
	"github.com/gofiber/fiber/v2"
	"golang.org/x/text/language"
)

func TestGoTranslationKeysExistInBothBundles(t *testing.T) {
	bundles := make(map[string]map[string]string)
	for _, locale := range []string{"en", "hi"} {
		data, err := os.ReadFile(filepath.Join("..", "i18n", locale+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var bundle map[string]string
		if err := json.Unmarshal(data, &bundle); err != nil {
			t.Fatal(err)
		}
		bundles[locale] = bundle
	}

	keyPattern := regexp.MustCompile(`ToLocalString\(ctx,\s*"([^"]+)"\)`)
	calendarValidationPattern := regexp.MustCompile(`errors.New\("([^"]+)"\)`)
	err := filepath.WalkDir("..", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == "web") {
			return filepath.SkipDir
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		matches := keyPattern.FindAllSubmatch(source, -1)
		if strings.HasSuffix(filepath.ToSlash(path), "apis/calendar/helpers.go") {
			matches = append(matches, calendarValidationPattern.FindAllSubmatch(source, -1)...)
		}
		for _, match := range matches {
			key := string(match[1])
			for _, locale := range []string{"en", "hi"} {
				if _, ok := bundles[locale][key]; !ok {
					t.Errorf("%s is missing from i18n/%s.json (used in %s)", key, locale, path)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAcceptLanguageSelectsStaticResponseLocale(t *testing.T) {
	app := fiber.New()
	app.Use(fiberi18n.New(&fiberi18n.Config{
		FormatBundleFile: "json",
		RootPath:         "../i18n",
		DefaultLanguage:  language.English,
		AcceptLanguages:  []language.Tag{language.English, language.Hindi},
	}))
	app.Get("/", func(ctx *fiber.Ctx) error {
		return ctx.SendString(ToLocalString(ctx, "Hello, World!"))
	})

	for _, test := range []struct {
		language string
		want     string
	}{
		{language: "en", want: "Hello, World!"},
		{language: "hi", want: "हैलो वर्ल्ड!"},
	} {
		t.Run(test.language, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, "/", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept-Language", test.language)
			res, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(body); got != test.want {
				t.Fatalf("response = %q, want %q", got, test.want)
			}
		})
	}
}
