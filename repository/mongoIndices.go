package repository

import (
	"context"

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
	})
	return err
}
