package tasks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

// TestTaskAttachmentUsesAssets walks the signed-upload lifecycle: presign, PUT to S3, attach, signed download, delete.
func TestTaskAttachmentUsesAssets(t *testing.T) {
	env := harness.Require(t)
	harness.RequireS3(t)

	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/tasks", mux)

	workspaceID := env.Workspace.ID
	route := "/api/" + workspaceID.String() + "/tasks"

	created := post(t, mux, env, route+"/create", map[string]any{"title": "Attachment harness task"})
	if created.Status != http.StatusOK && created.Status != http.StatusCreated {
		t.Fatalf("create task status = %d: %s", created.Status, created.Raw)
	}
	taskData, _ := created.Body["data"].(map[string]any)
	taskID, _ := taskData["id"].(string)

	presign := post(t, mux, env, route+"/"+taskID+"/attachments/upload-url", map[string]any{
		"name": "note.txt", "content_type": "text/plain", "size": 5,
	})
	if presign.Status != http.StatusCreated {
		t.Fatalf("presign status = %d: %s", presign.Status, presign.Raw)
	}
	data, _ := presign.Body["data"].(map[string]any)
	assetID, _ := data["asset_id"].(string)
	uploadURL, _ := data["upload_url"].(string)
	headers, _ := data["headers"].(map[string]any)
	if assetID == "" || uploadURL == "" {
		t.Fatalf("presign response missing fields: %s", presign.Raw)
	}

	req, err := http.NewRequest(http.MethodPut, uploadURL, strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("upload request: %v", err)
	}
	for name, value := range headers {
		if text, ok := value.(string); ok {
			req.Header.Set(name, text)
		}
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d", res.StatusCode)
	}

	attached := post(t, mux, env, route+"/"+taskID+"/attachments", map[string]any{"asset_id": assetID})
	if attached.Status != http.StatusCreated {
		t.Fatalf("attach status = %d: %s", attached.Status, attached.Raw)
	}
	attachmentData, _ := attached.Body["data"].(map[string]any)
	attachmentID, _ := attachmentData["id"].(string)

	assetUUID, err := uuid.Parse(assetID)
	if err != nil {
		t.Fatalf("asset id: %v", err)
	}
	asset, err := env.Queries.GetAsset(context.Background(), repository.GetAssetParams{ID: assetUUID, WorkspaceID: workspaceID})
	if err != nil || asset.ExpiresAt.Valid {
		t.Fatalf("attached asset = %+v, %v; want no expiry", asset, err)
	}

	download := get(t, mux, env, route+"/"+taskID+"/attachments/"+attachmentID+"/download")
	if download.Status != http.StatusFound {
		t.Fatalf("download status = %d, want 302", download.Status)
	}
	if location := download.Headers.Get("Location"); !strings.Contains(location, asset.ObjectKey) {
		t.Fatalf("download location = %q, want the asset key", location)
	}

	if thumb := get(t, mux, env, route+"/"+taskID+"/attachments/"+attachmentID+"/thumbnail"); thumb.Status != http.StatusNotFound {
		t.Fatalf("thumbnail before generation = %d, want 404", thumb.Status)
	}
	thumbKey := "thumbnails/" + workspaceID.String() + "/" + assetID + ".jpg"
	if err := storage.PutS3Object(thumbKey, []byte("jpeg"), "image/jpeg"); err != nil {
		t.Fatalf("put thumbnail: %v", err)
	}
	if err := env.Queries.SetAssetThumbnail(context.Background(), repository.SetAssetThumbnailParams{ThumbnailKey: &thumbKey, ID: assetUUID}); err != nil {
		t.Fatalf("set thumbnail: %v", err)
	}
	thumb := get(t, mux, env, route+"/"+taskID+"/attachments/"+attachmentID+"/thumbnail")
	if thumb.Status != http.StatusFound {
		t.Fatalf("thumbnail status = %d, want 302", thumb.Status)
	}
	if location := thumb.Headers.Get("Location"); !strings.Contains(location, thumbKey) {
		t.Fatalf("thumbnail location = %q, want the thumbnail key", location)
	}

	if deleted := post(t, mux, env, route+"/"+taskID+"/attachments/"+attachmentID+"/delete", nil); deleted.Status != http.StatusOK {
		t.Fatalf("delete attachment status = %d: %s", deleted.Status, deleted.Raw)
	}
	if _, err := env.Queries.GetAsset(context.Background(), repository.GetAssetParams{ID: assetUUID, WorkspaceID: workspaceID}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("asset after delete: %v, want no rows", err)
	}
}

func do(t *testing.T, mux *http.ServeMux, env *harness.Env, method, path string, body any) harness.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+env.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)
	res := recorder.Result()
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return harness.Response{Status: res.StatusCode, Headers: res.Header, Body: parsed, Raw: raw}
}

func get(t *testing.T, mux *http.ServeMux, env *harness.Env, path string) harness.Response {
	t.Helper()
	return do(t, mux, env, http.MethodGet, path, nil)
}

func post(t *testing.T, mux *http.ServeMux, env *harness.Env, path string, body any) harness.Response {
	t.Helper()
	return do(t, mux, env, http.MethodPost, path, body)
}
