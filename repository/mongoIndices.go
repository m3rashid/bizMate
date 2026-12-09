package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func CreateMongoCollectionIndices(ctx context.Context, db *mongo.Database) error {
	_, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "form_id", Value: 1},
				{Key: "workspace_id", Value: 1},
				{Key: "deleted", Value: 1},
				{Key: "created_by_id", Value: 1},
			},
			Options: options.Index().SetName("form_workspace_deleted_user"),
		},
		{
			Keys: bson.D{
				{Key: "form_id", Value: 1},
				{Key: "workspace_id", Value: 1},
				{Key: "single_response_user_id", Value: 1},
			},
			Options: options.Index().
				SetName("one_response_per_user").
				SetUnique(true).
				SetPartialFilterExpression(bson.D{
					{Key: "deleted", Value: false},
					{Key: "single_response_user_id", Value: bson.D{{Key: "$exists", Value: true}}},
				}),
		},
		{
			Keys: bson.D{
				{Key: "form_id", Value: 1},
				{Key: "workspace_id", Value: 1},
				{Key: "single_response_email", Value: 1},
			},
			Options: options.Index().
				SetName("one_response_per_email").
				SetUnique(true).
				SetPartialFilterExpression(bson.D{
					{Key: "deleted", Value: false},
					{Key: "single_response_email", Value: bson.D{{Key: "$exists", Value: true}}},
				}),
		},
		{
			Keys: bson.D{
				{Key: "form_id", Value: 1},
				{Key: "workspace_id", Value: 1},
				{Key: "answers_hash", Value: 1},
			},
			Options: options.Index().SetName("form_answers_hash").SetPartialFilterExpression(bson.D{
				{Key: "answers_hash", Value: bson.D{{Key: "$exists", Value: true}}},
			}),
		},
	})
	if err != nil {
		return err
	}

	// drafts: resumable partial responses, one per form and draft key, expiring
	// so an abandoned draft cannot outlive its usefulness
	_, err = db.Collection(FORM_DRAFTS_COLLECTION_NAME).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "form_id", Value: 1}, {Key: "workspace_id", Value: 1}, {Key: "draft_key", Value: 1}},
			Options: options.Index().SetName("form_draft_unique").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "updated_at", Value: 1}},
			Options: options.Index().SetName("form_draft_ttl").SetExpireAfterSeconds(int32((30 * 24 * time.Hour).Seconds())),
		},
	})
	if err != nil {
		return err
	}

	_, err = db.Collection(FORM_VIEWS_COLLECTION_NAME).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			// one view document per form and viewer: anonymous traffic cannot grow the collection
			Keys:    bson.D{{Key: "form_id", Value: 1}, {Key: "viewer_key", Value: 1}},
			Options: options.Index().SetName("form_viewer_unique").SetUnique(true),
		},
		{
			// retention: shortcut fixed 180-day window, no per-workspace control yet.
			// The lasting first view lives on forms.first_viewed_at, so expiring
			// viewer documents never change the loop metric.
			Keys:    bson.D{{Key: "last_viewed_at", Value: 1}},
			Options: options.Index().SetName("form_view_ttl").SetExpireAfterSeconds(int32((180 * 24 * time.Hour).Seconds())),
		},
	})
	if err != nil {
		return err
	}

	// activity logs grow with every request (anonymous form submits included):
	// Mongo's TTL index deletes rows older than the retention window.
	// shortcut: fixed 90-day retention, no per-workspace control yet
	_, err = db.Collection(LOG_COLLECTION_NAME).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "time", Value: 1}},
			Options: options.Index().SetName("log_ttl").SetExpireAfterSeconds(int32((90 * 24 * time.Hour).Seconds())),
		},
	})
	if err != nil {
		return err
	}

	// unattached uploads expire; attaching to a response or draft clears or
	// extends the expiry, so junk cannot grow storage without bound
	_, err = db.Collection(FORM_FILES_COLLECTION_NAME).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "expires_at", Value: 1}},
			Options: options.Index().SetName("form_file_ttl").SetExpireAfterSeconds(0),
		},
	})
	return err
}
