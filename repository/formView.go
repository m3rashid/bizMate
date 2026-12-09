package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type FormView struct {
	ID          primitive.ObjectID `bson:"_id"`
	FormID      string             `bson:"form_id"`
	WorkspaceID string             `bson:"workspace_id"`
	ViewedAt    time.Time          `bson:"viewed_at"`
}

func CreateFormView(ctx context.Context, db *mongo.Database, formId, workspaceId uuid.UUID) error {
	_, err := db.Collection(FORM_VIEWS_COLLECTION_NAME).InsertOne(ctx, FormView{
		ID:          primitive.NewObjectID(),
		FormID:      formId.String(),
		WorkspaceID: workspaceId.String(),
		ViewedAt:    time.Now(),
	})
	return err
}

type FirstFormEvent struct {
	FormID  string    `bson:"_id"`
	FirstAt time.Time `bson:"first_at"`
}

// firstEventsByForm returns the first timestamp per form for one workspace.
func firstEventsByForm(
	ctx context.Context,
	db *mongo.Database,
	collection string,
	workspaceId uuid.UUID,
	timeField string,
	extraMatch bson.D,
) ([]FirstFormEvent, error) {
	match := bson.D{{Key: "workspace_id", Value: workspaceId.String()}}
	match = append(match, extraMatch...)

	cursor, err := db.Collection(collection).Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$form_id"},
			{Key: "first_at", Value: bson.D{{Key: "$min", Value: "$" + timeField}}},
		}}},
	})
	if err != nil {
		return nil, err
	}

	events := []FirstFormEvent{}
	if err := cursor.All(ctx, &events); err != nil {
		return nil, err
	}
	return events, nil
}

func GetFormFirstViews(ctx context.Context, db *mongo.Database, workspaceId uuid.UUID) ([]FirstFormEvent, error) {
	return firstEventsByForm(ctx, db, FORM_VIEWS_COLLECTION_NAME, workspaceId, "viewed_at", bson.D{})
}

func GetFormFirstResponses(ctx context.Context, db *mongo.Database, workspaceId uuid.UUID) ([]FirstFormEvent, error) {
	return firstEventsByForm(ctx, db, FORM_RESPONSES_COLLECTION_NAME, workspaceId, "created_at",
		bson.D{{Key: "deleted", Value: false}},
	)
}

type FormResponseTriageStats struct {
	Total   int64
	Triaged int64
}

// GetFormResponseTriageStats counts responses and how many were acted on:
// status moved off new, an assignee, or an internal note.
func GetFormResponseTriageStats(ctx context.Context, db *mongo.Database, workspaceId uuid.UUID) (FormResponseTriageStats, error) {
	scope := bson.D{
		{Key: "workspace_id", Value: workspaceId.String()},
		{Key: "deleted", Value: false},
	}

	total, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).CountDocuments(ctx, scope)
	if err != nil {
		return FormResponseTriageStats{}, err
	}

	triaged, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).CountDocuments(ctx, append(scope, bson.E{
		Key: "$or", Value: bson.A{
			bson.D{{Key: "status", Value: bson.D{{Key: "$exists", Value: true}, {Key: "$nin", Value: bson.A{"new", ""}}}}},
			bson.D{{Key: "assignee_id", Value: bson.D{{Key: "$exists", Value: true}, {Key: "$ne", Value: nil}}}},
			bson.D{{Key: "notes.0", Value: bson.D{{Key: "$exists", Value: true}}}},
		},
	}))
	if err != nil {
		return FormResponseTriageStats{}, err
	}

	return FormResponseTriageStats{Total: total, Triaged: triaged}, nil
}
