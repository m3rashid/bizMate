// Package forms is the form domain shared by HTTP handlers and workers.
package forms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/mail"
	"strings"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

// FormFileFieldNames lists the answer names of every file upload element.
func FormFileFieldNames(formBody repository.FormBody) []string {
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

// ResponseAssetIDs lists the asset ids a response references through file answers.
func ResponseAssetIDs(formBody repository.FormBody, response map[string]interface{}) []uuid.UUID {
	ids := []uuid.UUID{}
	for _, name := range FormFileFieldNames(formBody) {
		if value, ok := response[name].(string); ok {
			if id, err := uuid.Parse(value); err == nil {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// ResponseAnswersHash fingerprints an answer set: encoding/json sorts map keys, so equal answers hash equally.
func ResponseAnswersHash(responses map[string]interface{}) string {
	encoded, err := json.Marshal(responses)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// FindResponseEmail returns the normalized email for one-response-per-email from an email field or email-typed input.
func FindResponseEmail(formBody repository.FormBody, responses map[string]interface{}) string {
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

// ClearDraft removes a saved draft once its answers are in a response.
func ClearDraft(ctx context.Context, form repository.Form, draftKey string) {
	if draftKey == "" {
		return
	}
	mongoDb, err := dbx.GetMongoDB()
	if err != nil {
		return
	}
	_ = repository.DeleteFormDraft(ctx, mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: draftKey,
	})
}
