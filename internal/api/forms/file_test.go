package forms

import (
	"bizMate/internal/data/repository"
	formservice "bizMate/internal/services/forms"
	"testing"

	"github.com/google/uuid"
)

func TestResponseAssetIdsOnlyReadsFileFields(t *testing.T) {
	formBody := repository.FormBody{
		{Name: repository.FileUploadInput, Props: map[string]interface{}{"name": "resume"}},
		{Name: repository.Input, Props: map[string]interface{}{"name": "note"}},
	}
	assetId := uuid.Must(uuid.NewV7())
	ids := formservice.ResponseAssetIDs(formBody, map[string]interface{}{
		"resume": assetId.String(),
		"note":   uuid.Must(uuid.NewV7()).String(), // a text answer that looks like an id is ignored
	})
	if len(ids) != 1 || ids[0] != assetId {
		t.Fatalf("asset ids = %v, want [%s]", ids, assetId)
	}

	if ids := formservice.ResponseAssetIDs(formBody, map[string]interface{}{"resume": "not-an-id"}); len(ids) != 0 {
		t.Fatalf("malformed asset id must be ignored, got %v", ids)
	}
}

func TestFindResponseEmailNormalizesAndRequiresAValidAddress(t *testing.T) {
	formBody := repository.FormBody{
		{Name: repository.Input, Props: map[string]interface{}{"name": "contact", "type": "email"}},
	}
	if got := formservice.FindResponseEmail(formBody, map[string]interface{}{"contact": "A@Example.COM"}); got != "a@example.com" {
		t.Fatalf("email = %q, want normalized a@example.com", got)
	}
	if got := formservice.FindResponseEmail(formBody, map[string]interface{}{"contact": "not an email"}); got != "" {
		t.Fatalf("invalid email must resolve to empty, got %q", got)
	}
}
