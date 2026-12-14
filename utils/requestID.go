package utils

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const RequestIDHeader = "X-Request-Id"

// RequestID stamps every request with an id so a client error report can be
// matched to its log line. Inbound values are ignored: they come from the
// client and could poison log correlation.
func RequestID(ctx *fiber.Ctx) error {
	id, err := uuid.NewV7()
	if err != nil {
		return ctx.Next()
	}
	requestID := id.String()
	ctx.Locals("requestid", requestID)
	ctx.Set(RequestIDHeader, requestID)
	return ctx.Next()
}
