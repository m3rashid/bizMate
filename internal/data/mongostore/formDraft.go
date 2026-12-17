package mongostore

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	// repository types still shared with the Postgres layer; split when they diverge.
	"bizMate/internal/data/repository"
)

const FORM_DRAFTS_COLLECTION_NAME = "form_drafts"

// FormDraft keeps a partially filled response across interruptions; one document per form and draft key (user/token).
type FormDraft struct {
	ID          primitive.ObjectID     `json:"id" bson:"_id"`
	FormID      string                 `json:"form_id" bson:"form_id"`
	WorkspaceID string                 `json:"workspace_id" bson:"workspace_id"`
	DraftKey    string                 `json:"draft_key" bson:"draft_key"`
	Response    map[string]interface{} `json:"response" bson:"response"`
	UpdatedAt   time.Time              `json:"updated_at" bson:"updated_at"`
}

type FormDraftParams struct {
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
	DraftKey    string
}

func (params FormDraftParams) filter() bson.D {
	return bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "draft_key", Value: params.DraftKey},
	}
}

func GetFormDraft(ctx context.Context, db *mongo.Database, params FormDraftParams) (FormDraft, error) {
	var draft FormDraft
	err := db.Collection(FORM_DRAFTS_COLLECTION_NAME).FindOne(ctx, params.filter()).Decode(&draft)
	if err != nil {
		return FormDraft{}, err
	}
	return draft, nil
}

func UpsertFormDraft(ctx context.Context, db *mongo.Database, params FormDraftParams, response map[string]interface{}) error {
	_, err := db.Collection(FORM_DRAFTS_COLLECTION_NAME).UpdateOne(ctx, params.filter(), bson.D{
		{Key: "$set", Value: bson.D{
			{Key: "response", Value: response},
			{Key: "updated_at", Value: time.Now()},
		}},
		{Key: "$setOnInsert", Value: bson.D{
			{Key: "_id", Value: primitive.NewObjectID()},
		}},
	}, options.Update().SetUpsert(true))
	return err
}

func DeleteFormDraft(ctx context.Context, db *mongo.Database, params FormDraftParams) error {
	_, err := db.Collection(FORM_DRAFTS_COLLECTION_NAME).DeleteOne(ctx, params.filter())
	return err
}

func DeleteFormDraftsByFormId(ctx context.Context, db *mongo.Database, params repository.GetAllFormResponsesParams) error {
	_, err := db.Collection(FORM_DRAFTS_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
	})
	return err
}

// DeleteFormDraftsByWorkspace drops every draft of a deleted workspace instead of waiting for the TTL.
func DeleteFormDraftsByWorkspace(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID) error {
	_, err := db.Collection(FORM_DRAFTS_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "workspace_id", Value: workspaceID.String()},
	})
	return err
}
