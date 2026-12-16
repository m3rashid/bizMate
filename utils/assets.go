// Uploaded files: one Postgres row per file and the S3 object it points at.
// Consumers reference the row from their own records.

package utils

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime"
	"strings"
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// UnattachedTTL bounds an upload nobody used yet; DraftTTL keeps files a
	// saved form draft still points at.
	UnattachedTTL = 24 * time.Hour
	DraftTTL      = 30 * 24 * time.Hour
	// MaxFileSize keeps the old 4MB ceiling. Presigned uploads no longer hit
	// Fiber's body limit, so this is now a product limit.
	// shortcut: fixed 4MB, make it per-workspace when storage plans exist.
	MaxFileSize = 4 * 1024 * 1024

	cleanupInterval = time.Hour
	cleanupBatch    = 100
)

var (
	ErrTooLarge = errors.New("file is too large")
	ErrUnknown  = errors.New("unknown file")
)

type CreateParams struct {
	WorkspaceID uuid.UUID
	CreatedByID uuid.UUID // uuid.Nil for an anonymous form upload
	Name        string
	ContentType string
	Size        int64
}

type Upload struct {
	AssetID   uuid.UUID
	UploadURL string
	Headers   map[string]string
}

// ObjectKey is the S3 key of one asset. It is always generated here from
// server-side ids, never accepted from the client.
func ObjectKey(workspaceID, assetID uuid.UUID) string {
	return fmt.Sprintf("workspaces/%s/assets/%s", workspaceID, assetID)
}

// CreateUpload reserves an asset row and signs a direct S3 upload for it.
func CreateUpload(ctx context.Context, q *repository.Queries, params CreateParams) (Upload, error) {
	if params.Size <= 0 || params.Size > MaxFileSize {
		return Upload{}, ErrTooLarge
	}

	id, err := uuid.NewV7()
	if err != nil {
		return Upload{}, err
	}
	expiresAt := time.Now().Add(UnattachedTTL)
	asset, err := q.CreateAsset(ctx, repository.CreateAssetParams{
		ID:          id,
		WorkspaceID: params.WorkspaceID,
		CreatedByID: uuidValue(params.CreatedByID),
		ObjectKey:   ObjectKey(params.WorkspaceID, id),
		Name:        normalizeFileName(params.Name),
		ContentType: normalizeContentType(params.ContentType),
		Size:        params.Size,
		ExpiresAt:   pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return Upload{}, err
	}

	uploadURL, headers, err := PresignPutObject(asset.ObjectKey, asset.ContentType, asset.Size)
	if err != nil {
		_ = q.DeleteAsset(ctx, repository.DeleteAssetParams{ID: asset.ID, WorkspaceID: asset.WorkspaceID})
		return Upload{}, err
	}

	flatHeaders := map[string]string{}
	for key, values := range headers {
		if len(values) > 0 {
			flatHeaders[key] = values[0]
		}
	}
	return Upload{AssetID: asset.ID, UploadURL: uploadURL, Headers: flatHeaders}, nil
}

// ValidateForAttach resolves an asset a consumer wants to reference. The
// object must exist in S3 with the size recorded at signing time, so a
// client that skipped or tampered with the upload cannot attach a phantom file.
func ValidateForAttach(ctx context.Context, q *repository.Queries, assetID, workspaceID uuid.UUID) (repository.Asset, error) {
	asset, err := q.GetAsset(ctx, repository.GetAssetParams{ID: assetID, WorkspaceID: workspaceID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Asset{}, ErrUnknown
		}
		return repository.Asset{}, err
	}

	size, _, err := HeadS3Object(asset.ObjectKey)
	if err != nil || size != asset.Size {
		return repository.Asset{}, ErrUnknown
	}
	return asset, nil
}

// Attach pins a used asset: it no longer expires.
func Attach(ctx context.Context, q *repository.Queries, asset repository.Asset) error {
	return q.AttachAsset(ctx, repository.AttachAssetParams{ID: asset.ID, WorkspaceID: asset.WorkspaceID})
}

func AttachMany(ctx context.Context, q *repository.Queries, ids []uuid.UUID, workspaceID uuid.UUID) error {
	var firstErr error
	for _, id := range ids {
		if err := q.AttachAsset(ctx, repository.AttachAssetParams{ID: id, WorkspaceID: workspaceID}); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// ExtendForDraft keeps files referenced by a saved draft alive for the draft
// window instead of the short unattached one.
func ExtendForDraft(ctx context.Context, q *repository.Queries, ids []uuid.UUID, workspaceID uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return q.ExtendAssetsExpiry(ctx, repository.ExtendAssetsExpiryParams{
		ExpiresAt:   pgtype.Timestamptz{Time: time.Now().Add(DraftTTL), Valid: true},
		WorkspaceID: workspaceID,
		Ids:         ids,
	})
}

// Delete removes the row first and the objects best effort: a failed S3
// delete only leaves orphans, while the reverse order would leave a row
// pointing at nothing.
func Delete(ctx context.Context, q *repository.Queries, asset repository.Asset) error {
	if err := q.DeleteAsset(ctx, repository.DeleteAssetParams{ID: asset.ID, WorkspaceID: asset.WorkspaceID}); err != nil {
		return err
	}
	deleteObjects(asset)
	return nil
}

// deleteObjects removes the stored bytes and the thumbnail, best effort.
func deleteObjects(asset repository.Asset) {
	if err := DeleteS3Object(asset.ObjectKey); err != nil {
		log.Printf("assets: could not delete S3 object %s: %v", asset.ObjectKey, err)
	}
	if asset.ThumbnailKey == nil || *asset.ThumbnailKey == "" {
		return
	}
	if err := DeleteS3Object(*asset.ThumbnailKey); err != nil {
		log.Printf("assets: could not delete thumbnail %s: %v", *asset.ThumbnailKey, err)
	}
}

func DeleteMany(ctx context.Context, q *repository.Queries, list []repository.Asset) {
	for _, asset := range list {
		if err := Delete(ctx, q, asset); err != nil {
			log.Printf("assets: could not delete asset %s: %v", asset.ID, err)
		}
	}
}

func SignedGetURL(asset repository.Asset) (string, error) {
	return PresignGetObject(asset.ObjectKey, asset.Name, asset.ContentType)
}

// StartCleanupWorker deletes expired, never-attached uploads from Postgres
// and S3. Mongo's TTL did this for the old file collections.
func StartCleanupWorker() {
	go func() {
		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()
		for range ticker.C {
			cleanupExpired()
		}
	}()
}

func cleanupExpired() {
	pgConn, err := GetPostgresDB()
	if err != nil {
		log.Printf("assets cleanup: postgres: %v", err)
		return
	}
	queries := repository.New(pgConn)
	for {
		expired, err := queries.ListExpiredAssets(context.Background(), cleanupBatch)
		if err != nil {
			log.Printf("assets cleanup: list: %v", err)
			return
		}
		deleted := 0
		for _, asset := range expired {
			removed, err := queries.DeleteExpiredAsset(context.Background(), asset.ID)
			if err != nil {
				continue
			}
			deleted++
			deleteObjects(removed)
		}
		// a batch where every delete failed would re-list the same rows forever
		if deleted == 0 || len(expired) < cleanupBatch {
			return
		}
	}
}

func uuidValue(id uuid.UUID) pgtype.UUID {
	if id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func normalizeFileName(name string) string {
	name = SafeFileName(name)
	runes := []rune(name)
	if len(runes) > 255 {
		name = string(runes[:255])
	}
	return name
}

func normalizeContentType(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "application/octet-stream"
	}
	mediaType, _, err := mime.ParseMediaType(raw)
	if err != nil || len(mediaType) > 150 {
		return "application/octet-stream"
	}
	return mediaType
}
