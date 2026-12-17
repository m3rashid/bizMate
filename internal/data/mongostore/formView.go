package mongostore

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const FORM_VIEWS_COLLECTION_NAME = "form_views"

// FormView keeps one document per form and viewer; repeat views update it so traffic cannot grow the collection.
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

// DeleteFormViewsByFormId removes the view documents of a deleted form; the TTL alone would keep them for 180 days.
func DeleteFormViewsByFormId(ctx context.Context, db *mongo.Database, formID uuid.UUID) error {
	_, err := db.Collection(FORM_VIEWS_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "form_id", Value: formID.String()},
	})
	return err
}

// DeleteFormViewsByWorkspace removes the view documents of a deleted workspace.
func DeleteFormViewsByWorkspace(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID) error {
	_, err := db.Collection(FORM_VIEWS_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "workspace_id", Value: workspaceID.String()},
	})
	return err
}

// GetFormViewStats aggregates in Mongo so unique views by source and device stay bounded however many documents exist.
func GetFormViewStats(ctx context.Context, db *mongo.Database, formId, workspaceId uuid.UUID) (int64, map[string]int, map[string]int, error) {
	type bucket struct {
		ID string `bson:"_id"`
		N  int    `bson:"n"`
	}
	var result struct {
		Total []struct {
			N int64 `bson:"n"`
		} `bson:"total"`
		Sources []bucket `bson:"sources"`
		Devices []bucket `bson:"devices"`
	}
	cursor, err := db.Collection(FORM_VIEWS_COLLECTION_NAME).Aggregate(ctx, bson.A{
		bson.D{{Key: "$match", Value: bson.D{
			{Key: "form_id", Value: formId.String()},
			{Key: "workspace_id", Value: workspaceId.String()},
		}}},
		bson.D{{Key: "$facet", Value: bson.D{
			{Key: "total", Value: bson.A{bson.D{{Key: "$count", Value: "n"}}}},
			{Key: "sources", Value: bson.A{bson.D{{Key: "$group", Value: bson.D{{Key: "_id", Value: "$source"}, {Key: "n", Value: bson.D{{Key: "$sum", Value: 1}}}}}}}},
			{Key: "devices", Value: bson.A{bson.D{{Key: "$group", Value: bson.D{{Key: "_id", Value: "$device"}, {Key: "n", Value: bson.D{{Key: "$sum", Value: 1}}}}}}}},
		}}},
	})
	if err != nil {
		return 0, nil, nil, err
	}
	defer cursor.Close(ctx)
	if !cursor.Next(ctx) {
		if err := cursor.Err(); err != nil {
			return 0, nil, nil, err
		}
		return 0, map[string]int{}, map[string]int{}, nil
	}
	if err := cursor.Decode(&result); err != nil {
		return 0, nil, nil, err
	}

	var total int64
	if len(result.Total) > 0 {
		total = result.Total[0].N
	}
	sources := map[string]int{}
	for _, source := range result.Sources {
		name := source.ID
		if name == "" {
			name = "direct"
		}
		sources[name] += source.N
	}
	devices := map[string]int{}
	for _, device := range result.Devices {
		name := device.ID
		if name == "" {
			name = "unknown"
		}
		devices[name] += device.N
	}
	return total, sources, devices, nil
}
