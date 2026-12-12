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
// the collection without bound.
type FormView struct {
	ID            primitive.ObjectID `bson:"_id"`
	FormID        string             `bson:"form_id"`
	WorkspaceID   string             `bson:"workspace_id"`
	ViewerKey     string             `bson:"viewer_key"`
	Source        string             `bson:"source"`
	Device        string             `bson:"device"`
	FirstViewedAt time.Time          `bson:"first_viewed_at"`
	LastViewedAt  time.Time          `bson:"last_viewed_at"`
}

type CreateFormViewParams struct {
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
	ViewerKey   string
	Source      string
	Device      string
}

func CreateFormView(ctx context.Context, db *mongo.Database, params CreateFormViewParams) error {
	now := time.Now()
	_, err := db.Collection(FORM_VIEWS_COLLECTION_NAME).UpdateOne(ctx,
		bson.D{
			{Key: "form_id", Value: params.FormID.String()},
			{Key: "viewer_key", Value: params.ViewerKey},
		},
		bson.D{
			{Key: "$set", Value: bson.D{
				{Key: "workspace_id", Value: params.WorkspaceID.String()},
				{Key: "last_viewed_at", Value: now},
			}},
			{Key: "$setOnInsert", Value: bson.D{
				{Key: "_id", Value: primitive.NewObjectID()},
				{Key: "source", Value: params.Source},
				{Key: "device", Value: params.Device},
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

// GetFormViewStats returns the unique views of a form with where they came
// from and on what kind of device.
func GetFormViewStats(ctx context.Context, db *mongo.Database, formId, workspaceId uuid.UUID) (int64, map[string]int, map[string]int, error) {
	cursor, err := db.Collection(FORM_VIEWS_COLLECTION_NAME).Find(ctx, bson.D{
		{Key: "form_id", Value: formId.String()},
		{Key: "workspace_id", Value: workspaceId.String()},
	})
	if err != nil {
		return 0, nil, nil, err
	}
	defer cursor.Close(ctx)

	sources := map[string]int{}
	devices := map[string]int{}
	var total int64
	for cursor.Next(ctx) {
		var view FormView
		if err := cursor.Decode(&view); err != nil {
			return 0, nil, nil, err
		}
		total++
		source := view.Source
		if source == "" {
			source = "direct"
		}
		sources[source]++
		device := view.Device
		if device == "" {
			device = "unknown"
		}
		devices[device]++
	}
	return total, sources, devices, cursor.Err()
}
