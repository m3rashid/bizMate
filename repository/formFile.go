package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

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
	Data        []byte             `json:"-" bson:"data"`
}

type CreateFormFileParams struct {
	WorkspaceID uuid.UUID
	FormID      uuid.UUID
	Name        string
	ContentType string
	Size        int64
	Data        []byte
}

func CreateFormFile(ctx context.Context, db *mongo.Database, params CreateFormFileParams) (primitive.ObjectID, error) {
	id := primitive.NewObjectID()
	_, err := db.Collection(FORM_FILES_COLLECTION_NAME).InsertOne(ctx, FormFile{
		ID:          id,
		WorkspaceID: params.WorkspaceID.String(),
		FormID:      params.FormID.String(),
		Name:        params.Name,
		ContentType: params.ContentType,
		Size:        params.Size,
		CreatedAt:   time.Now(),
		Data:        params.Data,
	})
	if err != nil {
		return primitive.NilObjectID, err
	}
	return id, nil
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

// DeleteFormFilesByFormId removes the uploaded files of a deleted form, so an
// anonymous upload cannot outlive the form that accepted it.
func DeleteFormFilesByFormId(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams) error {
	_, err := db.Collection(FORM_FILES_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
	})
	return err
}

func CountFormFilesByFormId(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams) (int64, error) {
	return db.Collection(FORM_FILES_COLLECTION_NAME).CountDocuments(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
	})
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

// DeleteUnreferencedFormFiles removes a form's uploads that no live response
// references and that are older than the grace period (a responder may still
// be filling the form).
func DeleteUnreferencedFormFiles(
	ctx context.Context,
	db *mongo.Database,
	params GetAllFormResponsesParams,
	referenced map[primitive.ObjectID]bool,
	olderThan time.Time,
) error {
	ids := make([]primitive.ObjectID, 0, len(referenced))
	for id := range referenced {
		ids = append(ids, id)
	}
	_, err := db.Collection(FORM_FILES_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "created_at", Value: bson.D{{Key: "$lt", Value: olderThan}}},
		{Key: "_id", Value: bson.D{{Key: "$nin", Value: ids}}},
	})
	return err
}
