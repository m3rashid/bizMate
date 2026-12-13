package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// FormFileDraftTTL keeps a legacy Mongo file referenced by a saved draft
// alive. New uploads are assets, whose expiry lives on the assets table.
const FormFileDraftTTL = 30 * 24 * time.Hour

// FormFile is an uploaded file answer. The bytes live beside the response so
// the response document stays small and listings never load the payload.
type FormFile struct {
	ID          primitive.ObjectID `json:"id" bson:"_id"`
	WorkspaceID string             `json:"workspace_id" bson:"workspace_id"`
	FormID      string             `json:"form_id" bson:"form_id"`
	Name        string             `json:"name" bson:"name"`
	ContentType string             `json:"content_type" bson:"content_type"`
	Size        int64              `json:"size" bson:"size"`
	CreatedAt   time.Time          `json:"created_at" bson:"created_at"`
	ExpiresAt   *time.Time         `json:"-" bson:"expires_at,omitempty"`
	ResponseID  *string            `json:"-" bson:"response_id,omitempty"`
	Data        []byte             `json:"-" bson:"data"`
}

func GetFormFile(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID, id primitive.ObjectID) (FormFile, error) {
	var file FormFile
	err := db.Collection(FORM_FILES_COLLECTION_NAME).FindOne(ctx, bson.D{
		{Key: "_id", Value: id},
		{Key: "workspace_id", Value: workspaceID.String()},
	}).Decode(&file)
	if err != nil {
		return FormFile{}, err
	}
	return file, nil
}

// ExtendFormFilesExpiry keeps files referenced by a saved draft alive for the
// draft window instead of the short unattached one.
func ExtendFormFilesExpiry(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID, ids []primitive.ObjectID, expiresAt time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := db.Collection(FORM_FILES_COLLECTION_NAME).UpdateMany(ctx, bson.D{
		{Key: "workspace_id", Value: workspaceID.String()},
		{Key: "_id", Value: bson.D{{Key: "$in", Value: ids}}},
		// a file already saved with a response must never expire
		{Key: "response_id", Value: bson.D{{Key: "$exists", Value: false}}},
	}, bson.D{{Key: "$set", Value: bson.D{{Key: "expires_at", Value: expiresAt}}}})
	return err
}

// DeleteFormFilesByFormId removes the uploaded files of a deleted form, so an
// anonymous upload cannot outlive the form that accepted it.
func DeleteFormFilesByFormId(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams) error {
	_, err := db.Collection(FORM_FILES_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
	})
	return err
}

// DeleteFormFilesByIds removes files that belonged to one deleted response.
func DeleteFormFilesByIds(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID, ids []primitive.ObjectID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := db.Collection(FORM_FILES_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "workspace_id", Value: workspaceID.String()},
		{Key: "_id", Value: bson.D{{Key: "$in", Value: ids}}},
	})
	return err
}
