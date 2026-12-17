package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"bizMate/internal/platform/i18n"

	"github.com/go-playground/validator/v10"
)

// shortcut: JSON bodies only, add form/multipart binding when a client needs it.
func ParseBodyAndValidateHTTP[T interface{}](r *http.Request, str *T) error {
	if err := json.NewDecoder(r.Body).Decode(str); err != nil {
		return errors.New(i18n.ToLocalStringCtx(r.Context(), "invalid data provided"))
	}

	validate := validator.New()
	if err := validate.Struct(str); err != nil {
		if validationErrors, ok := err.(validator.ValidationErrors); ok {
			return errors.New(formatValidatorErrors(func(key string) string {
				return i18n.ToLocalStringCtx(r.Context(), key)
			}, validationErrors))
		}
		return errors.New(i18n.ToLocalStringCtx(r.Context(), "invalid data provided"))
	}

	return nil
}

// ParseBodyAndValidateWithFieldsHTTP also returns present top-level JSON keys, so updates tell omitted (keep) from null (clear).
func ParseBodyAndValidateWithFieldsHTTP[T interface{}](r *http.Request, str *T) (map[string]json.RawMessage, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, errors.New(i18n.ToLocalStringCtx(r.Context(), "invalid data provided"))
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	if err := ParseBodyAndValidateHTTP(r, str); err != nil {
		return nil, err
	}

	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, errors.New(i18n.ToLocalStringCtx(r.Context(), "invalid data provided"))
	}
	return fields, nil
}

func formatValidatorErrors(localize func(string) string, valErrors validator.ValidationErrors) string {
	allErrors := []string{}
	for _, validationErr := range valErrors {
		tagName := validationErr.Tag()
		fieldName := localize(validationErr.Field())
		validationParam := validationErr.Param()

		errorMsg := ""
		switch tagName {
		case _required:
			errorMsg = fmt.Sprintf("%s %s", fieldName, localize("is required"))
		case _min:
			errorMsg = fmt.Sprintf(
				"%s %s %s %s",
				fieldName,
				localize("length must be greater than"),
				validationParam,
				localize("characters"),
			)
		case _max:
			errorMsg = fmt.Sprintf(
				"%s %s %s %s",
				fieldName,
				localize("length must be less than"),
				validationParam,
				localize("characters"),
			)
		case _email:
			errorMsg = fmt.Sprintf("%s %s", fieldName, localize("must be a valid email address"))
		case _phone:
			errorMsg = fmt.Sprintf("%s %s", fieldName, localize("must be a valid phone number"))
		default:
			errorMsg = fmt.Sprintf("%s %s", fieldName, localize("is invalid"))
		}

		allErrors = append(allErrors, errorMsg)
	}

	return strings.Join(allErrors, "\n")
}

// Route registers handler under pattern, applying middleware outermost-first.
// Queries is the outermost middleware, so auth and handlers share one repository handle per request.
func Route(mux *http.ServeMux, pattern string, handler Handler, middleware ...func(http.Handler) http.Handler) {
	var h http.Handler = handler
	for i := len(middleware) - 1; i >= 0; i-- {
		h = middleware[i](h)
	}
	mux.Handle(pattern, Queries(h))
}
