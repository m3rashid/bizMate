package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// FormView keeps one document per form and viewer: a repeat viewer updates
// last_viewed_at instead of appending rows, so anonymous traffic cannot grow
// the collection without bound. first_viewed_at feeds the loop metric.
type FormView struct {
	ID            primitive.ObjectID `bson:"_id"`
	FormID        string             `bson:"form_id"`
	WorkspaceID   string             `bson:"workspace_id"`
	ViewerKey     string             `bson:"viewer_key"`
	FirstViewedAt time.Time          `bson:"first_viewed_at"`
	LastViewedAt  time.Time          `bson:"last_viewed_at"`
}

func CreateFormView(ctx context.Context, db *mongo.Database, formId, workspaceId uuid.UUID, viewerKey string) error {
	now := time.Now()
	_, err := db.Collection(FORM_VIEWS_COLLECTION_NAME).UpdateOne(ctx,
		bson.D{
			{Key: "form_id", Value: formId.String()},
			{Key: "viewer_key", Value: viewerKey},
		},
		bson.D{
			{Key: "$set", Value: bson.D{
				{Key: "workspace_id", Value: workspaceId.String()},
				{Key: "last_viewed_at", Value: now},
			}},
			{Key: "$setOnInsert", Value: bson.D{
				{Key: "_id", Value: primitive.NewObjectID()},
				{Key: "first_viewed_at", Value: now},
			}},
		},
		options.Update().SetUpsert(true),
	)
	// two first views racing on the unique key: the other one won, nothing to do
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}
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
	return firstEventsByForm(ctx, db, FORM_VIEWS_COLLECTION_NAME, workspaceId, "first_viewed_at", bson.D{})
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
