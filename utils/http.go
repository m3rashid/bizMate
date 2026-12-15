package utils

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
)

// Handler is an http.Handler whose handler can fail: ServeHTTP renders the
// returned error with the same envelope the Fiber error handler produced.
type Handler func(http.ResponseWriter, *http.Request) error

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h(w, r); err != nil {
		WriteError(w, r, err)
	}
}

// Error carries a status and a client-facing message; it replaces *fiber.Error.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

// NewError mirrors fiber.NewError: the message defaults to the status text.
func NewError(status int, message ...string) *Error {
	err := &Error{Status: status, Message: http.StatusText(status)}
	if len(message) > 0 {
		err.Message = message[0]
	}
	return err
}

// WriteError renders err as the standard failure envelope: handled errors keep
// their status and message, everything else becomes a localized 500.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	message := i18n.ToLocalStringCtx(r.Context(), "Something went wrong!")

	var appErr *Error
	if errors.As(err, &appErr) {
		status = appErr.Status
		message = appErr.Message
		if message == "" {
			message = http.StatusText(status)
		}
		// default status texts are English and live in the bundles; explicit
		// messages were localized at their call site and pass through as-is
		if message == http.StatusText(status) {
			message = i18n.ToLocalStringCtx(r.Context(), message)
		}
	}

	SendJSON(w, status, contracts.ApiResponse[any]{
		Data:    nil,
		Success: false,
		Message: message,
	})
}

// SendJSON writes payload with the given status.
func SendJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// SendStatus matches Fiber's SendStatus: the status text is the body.
func SendStatus(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	if text := http.StatusText(status); text != "" {
		_, _ = w.Write([]byte(text))
	}
}

// SendString writes plain text with the given status; like Fiber's SendString
// it leaves an explicitly set Content-Type alone.
func SendString(w http.ResponseWriter, status int, value string) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(value))
}

type contextKey string

const requestIDContextKey contextKey = "requestid"

// WithRequestID stores the request id so downstream handlers and logs can
// correlate without reading framework-specific locals.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDContextKey, requestID)
}

func RequestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDContextKey).(string)
	return requestID
}
