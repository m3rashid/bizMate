package mongostore

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// EnsureActivityTTL installs/removes the activity-log TTL; retention is opt-in (TRD 18), so it is dropped when off.
func EnsureActivityTTL(ctx context.Context, db *mongo.Database, enabled bool) error {
	collection := db.Collection(LOG_COLLECTION_NAME)
	if enabled {
		_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "time", Value: 1}},
			Options: options.Index().SetName("log_ttl").SetExpireAfterSeconds(int32((365 * 24 * time.Hour).Seconds())),
		})
		return err
	}
	// a missing index is expected on first run; any other failure must not be swallowed or an old TTL keeps deleting logs
	if _, err := collection.Indexes().DropOne(ctx, "log_ttl"); err != nil {
		var cmdErr mongo.CommandError
		if !errors.As(err, &cmdErr) || cmdErr.Code != 27 { // IndexNotFound
			return err
		}
	}
	return nil
}

func CreateMongoCollectionIndices(ctx context.Context, db *mongo.Database) error {
	// form responses moved to Postgres: this collection keeps only legacy rows until the one-off migration, so no indexes.

	// drafts: resumable partial responses, expiring so an abandoned draft cannot outlive its usefulness
	_, err := db.Collection(FORM_DRAFTS_COLLECTION_NAME).Indexes().CreateMany(ctx, []mongo.IndexModel{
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
			Keys:    bson.D{{Key: "last_viewed_at", Value: 1}},
			Options: options.Index().SetName("form_view_ttl").SetExpireAfterSeconds(int32((180 * 24 * time.Hour).Seconds())),
		},
	})
	if err != nil {
		return err
	}

	// activity logs grow with every request (anonymous form submits included)
	_, err = db.Collection(LOG_COLLECTION_NAME).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "wId", Value: 1}, {Key: "time", Value: -1}},
			Options: options.Index().SetName("log_workspace_time"),
		},
		{
			// the per-user activity feed filters by workspace and email, then time
			Keys:    bson.D{{Key: "wId", Value: 1}, {Key: "uEmail", Value: 1}, {Key: "time", Value: -1}},
			Options: options.Index().SetName("log_workspace_user_time"),
		},
		{
			// per-agent filtering of the activity feed
			Keys:    bson.D{{Key: "data.agent_id", Value: 1}, {Key: "time", Value: -1}},
			Options: options.Index().SetName("log_agent_time"),
		},
	})
	return err
}
