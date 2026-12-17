package forms

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func createFileFormForTest(t *testing.T, env *testEnv) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	active, anonymous, multiple := true, true, true
	if err := env.Queries.CreateForm(context.Background(), repository.CreateFormParams{
		ID: id, WorkspaceID: env.Workspace.ID, CreatedByID: env.User.ID,
		Title: "File harness form", Description: "file test",
		Active: &active, SendResponseEmail: &active,
		AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
		FormBody: model.FormBody{
			{ID: "file", Name: model.FileUploadInput, Props: map[string]interface{}{"name": "resume", "label": "Resume"}},
		},
	}); err != nil {
		t.Fatalf("seed form: %v", err)
	}
	return id
}

// TestFormFileUploadsUseAssets walks the signed-upload lifecycle: presign, PUT to S3, submit, signed download, delete.
func TestFormFileUploadsUseAssets(t *testing.T) {
	env := requireEnv(t)
	harness.RequireS3(t)

	formID := createFileFormForTest(t, env)
	workspaceID := env.Workspace.ID
	route := "/api/" + workspaceID.String() + "/forms"

	presign := env.Post(t, route+"/"+formID.String()+"/upload-url", map[string]any{
		"name": "resume.txt", "content_type": "text/plain", "size": 5,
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

	submit := env.Post(t, route+"/response/"+formID.String()+"/submit", map[string]any{
		"response": map[string]any{"resume": assetID},
	})
	if submit.Status != http.StatusCreated {
		t.Fatalf("submit status = %d: %s", submit.Status, submit.Raw)
	}
	responseID, _ := submit.Body["data"].(string)

	assetUUID, err := uuid.Parse(assetID)
	if err != nil {
		t.Fatalf("asset id: %v", err)
	}
	asset, err := env.Queries.GetAsset(context.Background(), repository.GetAssetParams{ID: assetUUID, WorkspaceID: workspaceID})
	if err != nil || asset.ExpiresAt.Valid {
		t.Fatalf("attached asset = %+v, %v; want no expiry", asset, err)
	}

	download := env.Get(t, route+"/file/"+assetID)
	if download.Status != http.StatusFound {
		t.Fatalf("download status = %d, want 302", download.Status)
	}
	if location := download.Headers.Get("Location"); !strings.Contains(location, asset.ObjectKey) {
		t.Fatalf("download location = %q, want the asset key", location)
	}

	if thumb := env.Get(t, route+"/file/"+assetID+"/thumbnail"); thumb.Status != http.StatusNotFound {
		t.Fatalf("thumbnail before generation = %d, want 404", thumb.Status)
	}
	thumbKey := "thumbnails/" + workspaceID.String() + "/" + assetID + ".jpg"
	if err := storage.PutS3Object(thumbKey, []byte("jpeg"), "image/jpeg"); err != nil {
		t.Fatalf("put thumbnail: %v", err)
	}
	if err := env.Queries.SetAssetThumbnail(context.Background(), repository.SetAssetThumbnailParams{ThumbnailKey: &thumbKey, ID: assetUUID}); err != nil {
		t.Fatalf("set thumbnail: %v", err)
	}
	thumb := env.Get(t, route+"/file/"+assetID+"/thumbnail")
	if thumb.Status != http.StatusFound {
		t.Fatalf("thumbnail status = %d, want 302", thumb.Status)
	}
	if location := thumb.Headers.Get("Location"); !strings.Contains(location, thumbKey) {
		t.Fatalf("thumbnail location = %q, want the thumbnail key", location)
	}

	if deleted := env.Post(t, route+"/response/"+formID.String()+"/"+responseID+"/delete", nil); deleted.Status != http.StatusOK {
		t.Fatalf("delete response status = %d: %s", deleted.Status, deleted.Raw)
	}
	if after := env.Get(t, route+"/file/"+assetID); after.Status != http.StatusNotFound {
		t.Fatalf("file after delete = %d, want 404", after.Status)
	}
	if _, err := env.Queries.GetAsset(context.Background(), repository.GetAssetParams{ID: assetUUID, WorkspaceID: workspaceID}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("asset after delete: %v, want no rows", err)
	}
}
