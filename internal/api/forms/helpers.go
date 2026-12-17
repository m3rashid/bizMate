package forms

import (
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/i18n"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
)

const create_form = "create_form"
const update_form = "update_form"
const delete_form = "delete_form"
const update_form_body = "update_form_body"
const create_form_response = "create_form_response"

func normalizeFormTitle(title string) (string, bool) {
	title = strings.TrimSpace(title)
	return title, title != ""
}

// formFieldNames flattens the form body into field names, mirroring the keys responses are submitted under.
func formFieldNames(formBody repository.FormBody) []string {
	names := []string{}
	var walk func(elements repository.FormBody)
	walk = func(elements repository.FormBody) {
		for _, element := range elements {
			if name, ok := element.Props["name"].(string); ok && name != "" {
				names = append(names, name)
			}
			if len(element.Children) > 0 {
				walk(element.Children)
			}
		}
	}
	walk(formBody)
	return names
}

// formFileFieldNames lists the answer names of every file upload element.
func formFileFieldNames(formBody repository.FormBody) []string {
	names := []string{}
	var walk func(elements repository.FormBody)
	walk = func(elements repository.FormBody) {
		for _, element := range elements {
			if element.Name == repository.FileUploadInput {
				if name, ok := element.Props["name"].(string); ok && name != "" {
					names = append(names, name)
				}
			}
			walk(element.Children)
		}
	}
	walk(formBody)
	return names
}

func responseAssetIds(formBody repository.FormBody, response map[string]interface{}) []uuid.UUID {
	ids := []uuid.UUID{}
	for _, name := range formFileFieldNames(formBody) {
		if value, ok := response[name].(string); ok {
			if id, err := uuid.Parse(value); err == nil {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// responseAnswersHash fingerprints an answer set: encoding/json sorts map keys, so equal answers hash equally.
func responseAnswersHash(responses map[string]interface{}) string {
	encoded, err := json.Marshal(responses)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// findResponseEmail returns the normalized email for one-response-per-email from an email field or email-typed input.
func findResponseEmail(formBody repository.FormBody, responses map[string]interface{}) string {
	email := ""
	var walk func(elements repository.FormBody)
	walk = func(elements repository.FormBody) {
		for _, element := range elements {
			if email != "" {
				return
			}
			name, _ := element.Props["name"].(string)
			isEmailField := name == "email" || (element.Name == repository.Input && element.Props["type"] == "email")
			if isEmailField {
				if value, ok := responses[name].(string); ok {
					if address, err := mail.ParseAddress(value); err == nil {
						email = strings.ToLower(address.Address)
					}
				}
			}
			walk(element.Children)
		}
	}
	walk(formBody)
	return email
}

// parseResponseFilterTime accepts RFC3339 or YYYY-MM-DD; a date-only upper bound covers the whole day, not midnight.
func parseResponseFilterTime(raw string, isUpperBound bool) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return nil, err
	}
	if isUpperBound {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return &parsed, nil
}

type FormAnalysisResponse struct {
	Title       string              `json:"title"`
	Description string              `json:"description"`
	Analysis    []Analysis          `json:"analysis"`
	Summary     FormAnalysisSummary `json:"summary"`
}

type TimeBucket struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type FieldDropOff struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Answered int    `json:"answered"`
	Dropped  int    `json:"dropped"`
}

type FormAnalysisSummary struct {
	Views             int64          `json:"views"`
	Responses         int64          `json:"responses"`
	CompletionRate    *float64       `json:"completion_rate"`
	ResponsesOverTime []TimeBucket   `json:"responses_over_time"`
	Sources           map[string]int `json:"sources"`
	Devices           map[string]int `json:"devices"`
	DropOff           []FieldDropOff `json:"drop_off"`
}

type AnalysisFieldType = string

const (
	booleanField      AnalysisFieldType = "boolean"
	singleSelectField AnalysisFieldType = "singleSelect"
	multiSelectField  AnalysisFieldType = "multiSelect"
	numberField       AnalysisFieldType = "number"
	dateField         AnalysisFieldType = "date"
	textField         AnalysisFieldType = "text"
	fileField         AnalysisFieldType = "file"
)

type Field struct {
	Name  string            `json:"name"`
	Label string            `json:"label"`
	Type  AnalysisFieldType `json:"-"`
}

type Analysis struct {
	Field
	Counts map[string]int `json:"counts"`
	// Shown and Answered count the responses where the field's logic displayed it, and where it was actually answered.
	Shown    int `json:"shown"`
	Answered int `json:"answered"`
}

// localizeFormValidationErrors turns repository validation keys into the localized strings the API returns.
func localizeFormValidationErrors(ctx context.Context, groups [][]repository.FormValidationError) [][]string {
	localized := make([][]string, len(groups))
	for i, group := range groups {
		localized[i] = localizeFormValidationErrorList(ctx, group)
	}
	return localized
}

func localizeFormValidationErrorList(ctx context.Context, group []repository.FormValidationError) []string {
	localized := make([]string, len(group))
	for i, validationError := range group {
		localized[i] = i18n.ToLocalStringCtxWithParams(ctx, validationError.Key, validationError.Params)
	}
	return localized
}
