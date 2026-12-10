package repository

import (
	"context"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// TaskFile is one attachment payload. The metadata row lives in Postgres, the
// bytes here, so listing tasks never loads file content.
type TaskFile struct {
	ID          primitive.ObjectID `json:"id" bson:"_id"`
	WorkspaceID string             `json:"workspace_id" bson:"workspace_id"`
	TaskID      string             `json:"task_id" bson:"task_id"`
	Data        []byte             `json:"-" bson:"data"`
}

func CreateTaskFile(ctx context.Context, db *mongo.Database, workspaceID, taskID uuid.UUID, data []byte) (primitive.ObjectID, error) {
	id := primitive.NewObjectID()
	_, err := db.Collection(TASK_FILES_COLLECTION_NAME).InsertOne(ctx, TaskFile{
		ID:          id,
		WorkspaceID: workspaceID.String(),
		TaskID:      taskID.String(),
		Data:        data,
	})
	if err != nil {
		return primitive.NilObjectID, err
	}
	return id, nil
}

// GetTaskFile refuses files stored in another workspace or for another task.
func GetTaskFile(ctx context.Context, db *mongo.Database, workspaceID, taskID uuid.UUID, id primitive.ObjectID) (TaskFile, error) {
	var file TaskFile
	err := db.Collection(TASK_FILES_COLLECTION_NAME).FindOne(ctx, bson.D{
		{Key: "_id", Value: id},
		{Key: "workspace_id", Value: workspaceID.String()},
		{Key: "task_id", Value: taskID.String()},
	}).Decode(&file)
	if err != nil {
		return TaskFile{}, err
	}
	return file, nil
}

func DeleteTaskFile(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID, id primitive.ObjectID) error {
	_, err := db.Collection(TASK_FILES_COLLECTION_NAME).DeleteOne(ctx, bson.D{
		{Key: "_id", Value: id},
		{Key: "workspace_id", Value: workspaceID.String()},
	})
	return err
}

func DeleteTaskFilesByTaskID(ctx context.Context, db *mongo.Database, workspaceID, taskID uuid.UUID) error {
	_, err := db.Collection(TASK_FILES_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "workspace_id", Value: workspaceID.String()},
		{Key: "task_id", Value: taskID.String()},
	})
	return err
}
