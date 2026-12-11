package utils

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"testing"

	"bizMate/i18n"

	"github.com/gofiber/contrib/fiberi18n/v2"
	"github.com/gofiber/fiber/v2"
	"golang.org/x/text/language"
)

func TestErrorHandlerLocalizesMessages(t *testing.T) {
	app := fiber.New(getFiberConfig())
	app.Use(fiberi18n.New(&fiberi18n.Config{
		FormatBundleFile: "json",
		RootPath:         "../i18n",
		DefaultLanguage:  language.English,
		AcceptLanguages:  []language.Tag{language.English, language.Hindi},
	}))
	app.Get("/specific", func(ctx *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Role ID"))
	})
	app.Get("/bare", func(ctx *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusUnauthorized)
	})
	app.Get("/internal", func(ctx *fiber.Ctx) error {
		return errors.New("pq: relation does not exist")
	})

	tests := []struct {
		name string
		path string
		want string
	}{
		{"explicit localized error", "/specific", "अमान्य भूमिका आईडी"},
		{"default status text", "/bare", "अनधिकृत"},
		{"internal errors never leak", "/internal", "कुछ गड़बड़ हो गई!"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(fiber.MethodGet, test.path, nil)
			request.Header.Set("Accept-Language", "hi")
			response, err := app.Test(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			var payload struct {
				Message string `json:"message"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatalf("invalid JSON %q: %v", body, err)
			}
			if payload.Message != test.want {
				t.Fatalf("message = %q, want %q", payload.Message, test.want)
			}
		})
	}
}
