package utils

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestRequestIDIsSetAndUnique(t *testing.T) {
	app := fiber.New()
	app.Use(RequestID)
	locals := []string{}
	app.Get("/", func(ctx *fiber.Ctx) error {
		locals = append(locals, ctx.Locals("requestid").(string))
		return ctx.SendStatus(fiber.StatusOK)
	})

	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
		if err != nil {
			t.Fatal(err)
		}
		header := resp.Header.Get(RequestIDHeader)
		if header == "" {
			t.Fatal("response must carry the request id header")
		}
		if locals[i] != header {
			t.Fatalf("local %q and header %q must match", locals[i], header)
		}
		if seen[header] {
			t.Fatalf("request id %q reused across requests", header)
		}
		seen[header] = true
	}
}
