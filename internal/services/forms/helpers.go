package forms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/mail"
	"strings"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"

	"github.com/google/uuid"
)

// FormFileFieldNames lists the answer names of every file upload element.
func FormFileFieldNames(formBody model.FormBody) []string {
	names := []string{}
	var walk func(elements model.FormBody)
	walk = func(elements model.FormBody) {
		for _, element := range elements {
			if element.Name == model.FileUploadInput {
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
func ResponseAssetIDs(formBody model.FormBody, response map[string]interface{}) []uuid.UUID {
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
func FindResponseEmail(formBody model.FormBody, responses map[string]interface{}) string {
	email := ""
	var walk func(elements model.FormBody)
	walk = func(elements model.FormBody) {
		for _, element := range elements {
			if email != "" {
				return
			}
			name, _ := element.Props["name"].(string)
			isEmailField := name == "email" || (element.Name == model.Input && element.Props["type"] == "email")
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
	_ = mongostore.DeleteFormDraft(ctx, mongoDb, mongostore.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: draftKey,
	})
}
