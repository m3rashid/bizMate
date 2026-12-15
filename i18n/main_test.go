package i18n

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/contrib/fiberi18n/v2"
	"github.com/gofiber/fiber/v2"
	"golang.org/x/text/language"
)

func TestGoTranslationKeysExistInAllBundles(t *testing.T) {
	bundles := make(map[string]map[string]string)
	for _, locale := range []string{"en", "hi", "ur"} {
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

	keyPatterns := []*regexp.Regexp{
		regexp.MustCompile(`ToLocalString\(ctx,\s*"((?:[^"\\]|\\.)+)"`),
		regexp.MustCompile(`ToLocalStringWithParams\(ctx,\s*"((?:[^"\\]|\\.)+)"`),
		regexp.MustCompile(`ToLocalStringInLang\([^,]+,\s*"((?:[^"\\]|\\.)+)"`),
		regexp.MustCompile(`tr\([^,]+,\s*"((?:[^"\\]|\\.)+)"`),
	}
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
		matches := [][][]byte{}
		for _, pattern := range keyPatterns {
			matches = append(matches, pattern.FindAllSubmatch(source, -1)...)
		}
		if strings.HasSuffix(filepath.ToSlash(path), "apis/calendar/helpers.go") {
			matches = append(matches, calendarValidationPattern.FindAllSubmatch(source, -1)...)
		}
		for _, match := range matches {
			key, err := strconv.Unquote(`"` + string(match[1]) + `"`)
			if err != nil {
				t.Fatalf("bad quoted key %q in %s: %v", match[1], path, err)
			}
			for _, locale := range []string{"en", "hi", "ur"} {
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
		AcceptLanguages:  []language.Tag{language.English, language.Hindi, language.Urdu},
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
		{language: "ur", want: "ہیلو، دنیا!"},
	} {
		t.Run(test.language, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, "http://example.com/", nil)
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

func TestValidatedFieldLabelsExistInAllBundles(t *testing.T) {
	bundles := readBundles(t)
	fieldPattern := regexp.MustCompile(`(?m)^\s*([A-Z][A-Za-z0-9_]*)[ \t]+[^\n]*validate:"`)
	err := walkGoFiles(func(path string, source []byte) error {
		for _, match := range fieldPattern.FindAllSubmatch(source, -1) {
			field := string(match[1])
			for _, locale := range []string{"en", "hi", "ur"} {
				if _, ok := bundles[locale][field]; !ok {
					t.Errorf("validated field %q is missing from i18n/%s.json (used in %s)", field, locale, path)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoRawEnglishResponseLiterals(t *testing.T) {
	err := walkGoFiles(func(path string, source []byte) error {
		for _, line := range strings.Split(string(source), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if hasRawMessageArgument(line) {
				t.Errorf("raw English response literal in %s: %s", path, trimmed)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestToLocalStringInLang(t *testing.T) {
	if got := ToLocalStringInLang("hi", "Role created successfully", nil); got != "भूमिका बन गई" {
		t.Fatalf("hindi message = %q", got)
	}
	got := ToLocalStringInLang("hi", "missing required field: {{.Name}}", map[string]interface{}{"Name": "email"})
	if got != "आवश्यक फ़ील्ड गायब है: email" {
		t.Fatalf("hindi template = %q", got)
	}
	if got := ToLocalStringInLang("ur", "Role created successfully", nil); got != "کردار کامیابی سے بن گیا" {
		t.Fatalf("urdu message = %q", got)
	}
	got = ToLocalStringInLang("ur", "missing required field: {{.Name}}", map[string]interface{}{"Name": "email"})
	if got != "لازمی فیلڈ موجود نہیں: email" {
		t.Fatalf("urdu template = %q", got)
	}
}

// hasRawMessageArgument reports whether a response helper is called with an
// unwrapped string as its message argument.
func hasRawMessageArgument(line string) bool {
	for _, call := range []string{"NewError(", "SendResponse("} {
		index := strings.Index(line, call)
		if index == -1 {
			continue
		}
		rest := line[index+len(call):]
		depth, start := 1, 0
		args := []string{}
		inString, escaped := false, false
		for i, char := range rest {
			if inString {
				if escaped {
					escaped = false
				} else if char == '\\' {
					escaped = true
				} else if char == '"' {
					inString = false
				}
				continue
			}
			switch char {
			case '"':
				inString = true
			case '(', '{':
				depth++
			case ')', '}':
				depth--
				if depth == 0 {
					args = append(args, rest[start:i])
					return len(args) > 1 && strings.HasPrefix(strings.TrimSpace(args[1]), `"`)
				}
			case ',':
				if depth == 1 {
					args = append(args, rest[start:i])
					start = i + 1
				}
			}
		}
	}
	return false
}

func readBundles(t *testing.T) map[string]map[string]string {
	t.Helper()
	bundles := make(map[string]map[string]string)
	for _, locale := range []string{"en", "hi", "ur"} {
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
	return bundles
}

func walkGoFiles(visit func(path string, source []byte) error) error {
	return filepath.WalkDir("..", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == "web") {
			return filepath.SkipDir
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return visit(path, source)
	})
}

func TestMatchLangNormalizesRegionalTags(t *testing.T) {
	for raw, want := range map[string]string{
		"hi":     Hindi,
		"hi-IN":  Hindi,
		"ur":     Urdu,
		"ur-PK":  Urdu,
		"en-US":  English,
		"fr":     English,
		"":       English,
		"hi, en": Hindi,
	} {
		if got := MatchLang(raw); got != want {
			t.Errorf("MatchLang(%q) = %q, want %q", raw, got, want)
		}
	}
}
