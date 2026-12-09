package forms

import (
	"bizMate/repository"
	"testing"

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

func TestResponseFileIdsOnlyReadsFileFields(t *testing.T) {
	formBody := repository.FormBody{
		{Name: repository.FileUploadInput, Props: map[string]interface{}{"name": "resume"}},
		{Name: repository.Input, Props: map[string]interface{}{"name": "note"}},
	}
	fileId := primitive.NewObjectID()
	ids := responseFileIds(formBody, map[string]interface{}{
		"resume": fileId.Hex(),
		"note":   "65f000000000000000000000", // a text answer that looks like an id is ignored
	})
	if len(ids) != 1 || ids[0] != fileId {
		t.Fatalf("file ids = %v, want [%s]", ids, fileId.Hex())
	}

	if ids := responseFileIds(formBody, map[string]interface{}{"resume": "not-an-id"}); len(ids) != 0 {
		t.Fatalf("malformed file id must be ignored, got %v", ids)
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
