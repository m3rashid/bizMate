package forms

import (
	"bizMate/repository"
	"testing"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestSafeFileNameStripsHeaderBytes(t *testing.T) {
	for _, test := range []struct{ name, want string }{
		{"resume.pdf", "resume.pdf"},
		{"../../etc/passwd", "passwd"},
		{"x\r\nContent-Disposition: inline\r\n\r\n<script>", "xContent-Disposition: inline<script>"},
		{`quote"back\slash.txt`, "quotebackslash.txt"},
		{"   ", "file"},
		{"", "file"},
	} {
		if got := safeFileName(test.name); got != test.want {
			t.Errorf("safeFileName(%q) = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestResponseAssetIdsOnlyReadsFileFields(t *testing.T) {
	formBody := repository.FormBody{
		{Name: repository.FileUploadInput, Props: map[string]interface{}{"name": "resume"}},
		{Name: repository.Input, Props: map[string]interface{}{"name": "note"}},
	}
	assetId := uuid.Must(uuid.NewV7())
	ids := responseAssetIds(formBody, map[string]interface{}{
		"resume": assetId.String(),
		"note":   uuid.Must(uuid.NewV7()).String(), // a text answer that looks like an id is ignored
	})
	if len(ids) != 1 || ids[0] != assetId {
		t.Fatalf("asset ids = %v, want [%s]", ids, assetId)
	}

	if ids := responseAssetIds(formBody, map[string]interface{}{"resume": "not-an-id"}); len(ids) != 0 {
		t.Fatalf("malformed asset id must be ignored, got %v", ids)
	}
}

func TestResponseFileIdsReadsLegacyMongoIds(t *testing.T) {
	formBody := repository.FormBody{
		{Name: repository.FileUploadInput, Props: map[string]interface{}{"name": "resume"}},
	}
	fileId := primitive.NewObjectID()
	if ids := responseFileIds(formBody, map[string]interface{}{"resume": fileId.Hex()}); len(ids) != 1 || ids[0] != fileId {
		t.Fatalf("legacy file ids = %v, want [%s]", ids, fileId.Hex())
	}
	// a new asset id is not a legacy id
	if ids := responseFileIds(formBody, map[string]interface{}{"resume": uuid.Must(uuid.NewV7()).String()}); len(ids) != 0 {
		t.Fatalf("asset id must not parse as a legacy file id, got %v", ids)
	}
}

func TestFindResponseEmailNormalizesAndRequiresAValidAddress(t *testing.T) {
	formBody := repository.FormBody{
		{Name: repository.Input, Props: map[string]interface{}{"name": "contact", "type": "email"}},
	}
	if got := findResponseEmail(formBody, map[string]interface{}{"contact": "A@Example.COM"}); got != "a@example.com" {
		t.Fatalf("email = %q, want normalized a@example.com", got)
	}
	if got := findResponseEmail(formBody, map[string]interface{}{"contact": "not an email"}); got != "" {
		t.Fatalf("invalid email must resolve to empty, got %q", got)
	}
}
