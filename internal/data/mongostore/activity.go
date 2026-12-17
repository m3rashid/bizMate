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

const LOG_COLLECTION_NAME = "logs"

type LogLevel int

const (
	LogLevelInfo LogLevel = iota
	LogLevelWarning
	LogLevelError
)

type Log struct {
	ID          primitive.ObjectID `json:"id" bson:"_id"`
	Time        time.Time          `json:"time" bson:"time"`
	UserEmail   string             `json:"userEmail" bson:"uEmail"`
	LogLevel    LogLevel           `json:"logLevel" bson:"level"`
	WorkspaceID string             `json:"workspaceId" bson:"wId"`
	ObjectType  string             `json:"objectType" bson:"oType"`
	Code        string             `json:"code" bson:"code"`
	Data        repository.LogData `json:"data" bson:"data"`
}

func InsertLogs(ctx context.Context, db *mongo.Database, logs []interface{}) error {
	if _, err := db.Collection(LOG_COLLECTION_NAME).InsertMany(ctx, logs); err != nil {
		return err
	}
	return nil
}

// ActivityFilters narrow the activity log; zero values mean "no filter".
type ActivityFilters struct {
	UserEmail  string
	ObjectType string
	LogLevel   *LogLevel
	// Code matches one event code, Codes matches any of several
	Code  string
	Codes []string
	// AgentID matches entries whose data.agent_id equals it
	AgentID string
	From    *time.Time
	To      *time.Time
}

func activityFilters(filters ActivityFilters) bson.D {
	filter := bson.D{}
	if filters.UserEmail != "" {
		filter = append(filter, bson.E{Key: "uEmail", Value: filters.UserEmail})
	}
	if filters.ObjectType != "" {
		filter = append(filter, bson.E{Key: "oType", Value: filters.ObjectType})
	}
	if filters.LogLevel != nil {
		filter = append(filter, bson.E{Key: "level", Value: *filters.LogLevel})
	}
	// one exact code wins over the allowed set: a bson document must not carry the same key twice
	if filters.Code != "" {
		filter = append(filter, bson.E{Key: "code", Value: filters.Code})
	} else if len(filters.Codes) > 0 {
		filter = append(filter, bson.E{Key: "code", Value: bson.D{{Key: "$in", Value: filters.Codes}}})
	}
	if filters.AgentID != "" {
		filter = append(filter, bson.E{Key: "data.agent_id", Value: filters.AgentID})
	}
	if filters.From != nil || filters.To != nil {
		timeRange := bson.D{}
		if filters.From != nil {
			timeRange = append(timeRange, bson.E{Key: "$gte", Value: *filters.From})
		}
		if filters.To != nil {
			timeRange = append(timeRange, bson.E{Key: "$lte", Value: *filters.To})
		}
		filter = append(filter, bson.E{Key: "time", Value: timeRange})
	}
	return filter
}

func activityFilter(workspaceID uuid.UUID, filters ActivityFilters) bson.D {
	return append(bson.D{{Key: "wId", Value: workspaceID.String()}}, activityFilters(filters)...)
}

func userActivityFilter(userEmail string, filters ActivityFilters) bson.D {
	return append(bson.D{{Key: "uEmail", Value: userEmail}}, activityFilters(filters)...)
}

// UpdateActivityUserEmail re-keys a user's history after an email change: logs are stored by email, not id.
func UpdateActivityUserEmail(ctx context.Context, db *mongo.Database, oldEmail, newEmail string) error {
	_, err := db.Collection(LOG_COLLECTION_NAME).UpdateMany(ctx,
		bson.D{{Key: "uEmail", Value: oldEmail}},
		bson.D{{Key: "$set", Value: bson.D{{Key: "uEmail", Value: newEmail}}}},
	)
	return err
}

func decodeActivityCursor(ctx context.Context, cursor *mongo.Cursor) ([]Log, error) {
	logs := []Log{}
	for cursor.Next(ctx) {
		var res Log
		if err := cursor.Decode(&res); err != nil {
			return nil, err
		}
		logs = append(logs, res)
	}
	return logs, nil
}

type PaginateWorkspaceActivityParams struct {
	Limit       int64
	Offset      int64
	WorkspaceID uuid.UUID
	Filters     ActivityFilters
}

func PaginateWorkspaceActivity(
	ctx context.Context,
	db *mongo.Database,
	params PaginateWorkspaceActivityParams,
) ([]Log, error) {
	cursor, err := db.Collection(LOG_COLLECTION_NAME).Find(
		ctx,
		activityFilter(params.WorkspaceID, params.Filters),
		&options.FindOptions{
			Limit: &params.Limit,
			Skip:  &params.Offset,
			Sort:  &bson.D{{Key: "time", Value: -1}},
		},
	)
	if err != nil {
		return nil, err
	}
	return decodeActivityCursor(ctx, cursor)
}

func GetWorkspaceActivityCount(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID, filters ActivityFilters) (int64, error) {
	count, err := db.Collection(LOG_COLLECTION_NAME).CountDocuments(ctx, activityFilter(workspaceID, filters))
	if err != nil {
		return 0, err
	}
	return count, nil
}

// ExportWorkspaceActivity returns every matching log (up to limit), not a page.
func ExportWorkspaceActivity(
	ctx context.Context,
	db *mongo.Database,
	workspaceID uuid.UUID,
	filters ActivityFilters,
	limit int64,
) ([]Log, error) {
	cursor, err := db.Collection(LOG_COLLECTION_NAME).Find(
		ctx,
		activityFilter(workspaceID, filters),
		&options.FindOptions{
			Limit: &limit,
			Sort:  &bson.D{{Key: "time", Value: -1}},
		},
	)
	if err != nil {
		return nil, err
	}
	return decodeActivityCursor(ctx, cursor)
}

type PaginateSingleUserActivityParams struct {
	Limit       int64
	Offset      int64
	WorkspaceID uuid.UUID
	UserEmail   string
}

func PaginateSingleUserActivity(
	ctx context.Context,
	db *mongo.Database,
	params PaginateSingleUserActivityParams,
) ([]Log, error) {
	cursor, err := db.Collection(LOG_COLLECTION_NAME).Find(
		ctx,
		bson.D{
			{Key: "wId", Value: params.WorkspaceID.String()},
			{Key: "uEmail", Value: params.UserEmail},
		},
		&options.FindOptions{
			Limit: &params.Limit,
			Skip:  &params.Offset,
			Sort:  &bson.D{{Key: "time", Value: -1}},
		},
	)
	if err != nil {
		return nil, err
	}
	return decodeActivityCursor(ctx, cursor)
}

type PaginateUserActivityParams struct {
	Limit     int64
	Offset    int64
	UserEmail string
	Filters   ActivityFilters
}

// PaginateUserActivity reads one user's log across every workspace for the personal security feed.
func PaginateUserActivity(ctx context.Context, db *mongo.Database, params PaginateUserActivityParams) ([]Log, error) {
	cursor, err := db.Collection(LOG_COLLECTION_NAME).Find(
		ctx,
		userActivityFilter(params.UserEmail, params.Filters),
		&options.FindOptions{
			Limit: &params.Limit,
			Skip:  &params.Offset,
			Sort:  &bson.D{{Key: "time", Value: -1}},
		},
	)
	if err != nil {
		return nil, err
	}
	return decodeActivityCursor(ctx, cursor)
}

func GetUserActivityCount(ctx context.Context, db *mongo.Database, userEmail string, filters ActivityFilters) (int64, error) {
	count, err := db.Collection(LOG_COLLECTION_NAME).CountDocuments(ctx, userActivityFilter(userEmail, filters))
	if err != nil {
		return 0, err
	}
	return count, nil
}

func GetSingleUserActivityCount(ctx context.Context, db *mongo.Database, workspaceID uuid.UUID, userEmail string) (int64, error) {
	count, err := db.Collection(LOG_COLLECTION_NAME).CountDocuments(
		ctx,
		bson.D{
			{Key: "wId", Value: workspaceID.String()},
			{Key: "uEmail", Value: userEmail},
		},
	)
	if err != nil {
		return 0, err
	}
	return count, nil
}
