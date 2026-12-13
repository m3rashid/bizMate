package assets

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"bizMate/utils"

	"github.com/google/uuid"
)

func TestObjectKeyIsScopedByWorkspace(t *testing.T) {
	workspaceID, assetID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	want := "workspaces/" + workspaceID.String() + "/assets/" + assetID.String()
	if got := ObjectKey(workspaceID, assetID); got != want {
		t.Fatalf("ObjectKey = %q, want %q", got, want)
	}
}

func TestNormalizeContentType(t *testing.T) {
	for _, test := range []struct{ in, want string }{
		{"", "application/octet-stream"},
		{"text/plain", "text/plain"},
		{"text/plain; charset=utf-8", "text/plain"},
		{"not a type", "application/octet-stream"},
	} {
		if got := normalizeContentType(test.in); got != test.want {
			t.Errorf("normalizeContentType(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestNormalizeFileName(t *testing.T) {
	if got := normalizeFileName("../../etc/passwd"); got != "passwd" {
		t.Fatalf("normalizeFileName = %q, want passwd", got)
	}
	if got := normalizeFileName("   "); got != "file" {
		t.Fatalf("normalizeFileName = %q, want file", got)
	}
}

// TestPresignedUploadAndDownload exercises the real S3 contract against
// localstack; it skips unless a bucket and endpoint are provided.
func TestPresignedUploadAndDownload(t *testing.T) {
	endpoint, bucket := os.Getenv("TEST_S3_ENDPOINT"), os.Getenv("TEST_S3_BUCKET")
	if endpoint == "" || bucket == "" {
		t.Skip("TEST_S3_ENDPOINT and TEST_S3_BUCKET not set; skipping S3 test")
	}
	utils.Env = utils.Environment{
		AwsRegion:           "us-east-1",
		AwsBucketName:       bucket,
		AwsS3Endpoint:       endpoint,
		AwsS3PublicEndpoint: endpoint,
	}

	key := ObjectKey(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()))
	body := []byte("hello signed world")
	uploadURL, headers, err := utils.PresignPutObject(key, "text/plain", int64(len(body)))
	if err != nil {
		t.Fatalf("presign put: %v", err)
	}

	req, err := http.NewRequest(http.MethodPut, uploadURL, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	for name, values := range headers {
		req.Header[name] = values
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("put status = %d, want 200", res.StatusCode)
	}

	downloadURL, err := utils.PresignGetObject(key, "hello.txt", "text/plain")
	if err != nil {
		t.Fatalf("presign get: %v", err)
	}
	res, err = http.Get(downloadURL)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
		t.Fatalf("get = %d %q, want 200 %q", res.StatusCode, got, body)
	}
	if disposition := res.Header.Get("Content-Disposition"); !strings.Contains(disposition, "attachment") {
		t.Fatalf("Content-Disposition = %q, want an attachment", disposition)
	}

	if err := utils.DeleteS3Object(key); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
