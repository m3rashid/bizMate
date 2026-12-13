package repository

import (
	"context"
	"regexp"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type FormResponseNote struct {
	ID          string    `json:"id" bson:"id"`
	Body        string    `json:"body" bson:"body"`
	CreatedByID string    `json:"created_by_id" bson:"created_by_id"`
	CreatedAt   time.Time `json:"created_at" bson:"created_at"`
}

type FormResponse struct {
	ID                   primitive.ObjectID     `json:"id" bson:"_id"`
	FormID               string                 `json:"form_id" bson:"form_id"`
	Deleted              *bool                  `json:"deleted" bson:"deleted"`
	WorkspaceID          string                 `json:"workspace_id" bson:"workspace_id"`
	CreatedAt            time.Time              `json:"created_at" bson:"created_at"`
	CreatedByID          string                 `json:"created_by_id" bson:"created_by_id"`
	DeviceIp             *string                `json:"device_ip" bson:"device_ip"`
	SingleResponseUserID *string                `json:"-" bson:"single_response_user_id,omitempty"`
	SingleResponseEmail  *string                `json:"-" bson:"single_response_email,omitempty"`
	AnswersHash          string                 `json:"-" bson:"answers_hash,omitempty"`
	DuplicateOf          *string                `json:"duplicate_of" bson:"duplicate_of,omitempty"`
	Status               string                 `json:"status" bson:"status,omitempty"`
	AssigneeID           *string                `json:"assignee_id" bson:"assignee_id,omitempty"`
	Notes                []FormResponseNote     `json:"notes" bson:"notes,omitempty"`
	Response             map[string]interface{} `json:"response" bson:"response"`
}

type CreateFormResponseParams struct {
	FormID               uuid.UUID
	WorkspaceID          uuid.UUID
	CreatedByID          uuid.UUID
	DeviceIp             *string
	SingleResponseUserID *string
	SingleResponseEmail  *string
	AnswersHash          string
	DuplicateOf          *string
	Response             map[string]interface{}
}

func CreateFormResponse(
	ctx context.Context,
	db *mongo.Database,
	params CreateFormResponseParams,
) (*mongo.InsertOneResult, error) {
	deleted := false
	res, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).InsertOne(ctx, FormResponse{
		ID:                   primitive.NewObjectID(),
		FormID:               params.FormID.String(),
		Deleted:              &deleted,
		WorkspaceID:          params.WorkspaceID.String(),
		CreatedAt:            time.Now(),
		CreatedByID:          params.CreatedByID.String(),
		DeviceIp:             params.DeviceIp,
		SingleResponseUserID: params.SingleResponseUserID,
		SingleResponseEmail:  params.SingleResponseEmail,
		AnswersHash:          params.AnswersHash,
		DuplicateOf:          params.DuplicateOf,
		Response:             params.Response,
	})
	if err != nil {
		return nil, err
	}

	return res, nil
}

// FormResponseRefParams identifies one response inside a workspace and form:
// every read or write is scoped by all three so a forged id cannot cross tenants.
type FormResponseRefParams struct {
	ResponseID  primitive.ObjectID
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
}

func (params FormResponseRefParams) filter() bson.D {
	return bson.D{
		{Key: "_id", Value: params.ResponseID},
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "deleted", Value: false},
	}
}

func GetFormResponseById(ctx context.Context, db *mongo.Database, params FormResponseRefParams) (FormResponse, error) {
	var formResponse FormResponse
	err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).FindOne(ctx, params.filter()).Decode(&formResponse)
	if err != nil {
		return FormResponse{}, err
	}

	return formResponse, nil
}

// DeleteFormResponse soft-deletes one scoped response and reports whether it
// existed, so the handler can answer 404 instead of pretending success.
func DeleteFormResponse(ctx context.Context, db *mongo.Database, params FormResponseRefParams) (bool, error) {
	res, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).UpdateOne(ctx,
		params.filter(),
		bson.D{{Key: "$set", Value: bson.D{{Key: "deleted", Value: true}}}},
	)
	if err != nil {
		return false, err
	}
	return res.MatchedCount > 0, nil
}

func AddFormResponseNote(ctx context.Context, db *mongo.Database, params FormResponseRefParams, note FormResponseNote) (bool, error) {
	res, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).UpdateOne(ctx,
		params.filter(),
		bson.D{{Key: "$push", Value: bson.D{{Key: "notes", Value: note}}}},
	)
	if err != nil {
		return false, err
	}
	return res.MatchedCount > 0, nil
}

func DeleteFormResponseNote(ctx context.Context, db *mongo.Database, params FormResponseRefParams, noteId string) (bool, error) {
	res, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).UpdateOne(ctx,
		params.filter(),
		bson.D{{Key: "$pull", Value: bson.D{{Key: "notes", Value: bson.D{{Key: "id", Value: noteId}}}}}},
	)
	if err != nil {
		return false, err
	}
	return res.ModifiedCount > 0, nil
}

// UpdateFormResponseMetadata sets the triage fields; an empty assignee clears it.
type UpdateFormResponseMetadataParams struct {
	Status     *string
	AssigneeID *string
}

func UpdateFormResponseMetadata(ctx context.Context, db *mongo.Database, params FormResponseRefParams, metadata UpdateFormResponseMetadataParams) (bool, error) {
	set := bson.D{}
	unset := bson.D{}
	if metadata.Status != nil {
		set = append(set, bson.E{Key: "status", Value: *metadata.Status})
	}
	if metadata.AssigneeID != nil {
		if *metadata.AssigneeID == "" {
			unset = append(unset, bson.E{Key: "assignee_id", Value: ""})
		} else {
			set = append(set, bson.E{Key: "assignee_id", Value: *metadata.AssigneeID})
		}
	}

	update := bson.D{}
	if len(set) > 0 {
		update = append(update, bson.E{Key: "$set", Value: set})
	}
	if len(unset) > 0 {
		update = append(update, bson.E{Key: "$unset", Value: unset})
	}
	if len(update) == 0 {
		return true, nil
	}

	res, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).UpdateOne(ctx, params.filter(), update)
	if err != nil {
		return false, err
	}
	return res.MatchedCount > 0, nil
}

type FormResponsesFilter struct {
	FormID       uuid.UUID
	WorkspaceID  uuid.UUID
	Search       string
	SearchFields []string
	From         *time.Time
	To           *time.Time
	Status       *string
	AssigneeID   *string
}

func (filter FormResponsesFilter) bsonFilter() bson.D {
	conditions := bson.D{
		{Key: "form_id", Value: filter.FormID.String()},
		{Key: "workspace_id", Value: filter.WorkspaceID.String()},
		{Key: "deleted", Value: false},
	}

	if filter.From != nil || filter.To != nil {
		createdAt := bson.D{}
		if filter.From != nil {
			createdAt = append(createdAt, bson.E{Key: "$gte", Value: *filter.From})
		}
		if filter.To != nil {
			createdAt = append(createdAt, bson.E{Key: "$lte", Value: *filter.To})
		}
		conditions = append(conditions, bson.E{Key: "created_at", Value: createdAt})
	}

	if filter.Search != "" && len(filter.SearchFields) > 0 {
		searches := bson.A{}
		for _, field := range filter.SearchFields {
			searches = append(searches, bson.D{{Key: "response." + field, Value: bson.D{
				{Key: "$regex", Value: regexp.QuoteMeta(filter.Search)},
				{Key: "$options", Value: "i"},
			}}})
		}
		conditions = append(conditions, bson.E{Key: "$or", Value: searches})
	}

	if filter.Status != nil {
		// "new" also matches documents saved before the status field existed
		if *filter.Status == "new" {
			conditions = append(conditions, bson.E{Key: "status", Value: bson.D{{Key: "$in", Value: bson.A{"new", nil}}}})
		} else {
			conditions = append(conditions, bson.E{Key: "status", Value: *filter.Status})
		}
	}

	if filter.AssigneeID != nil {
		if *filter.AssigneeID == "" {
			conditions = append(conditions, bson.E{Key: "assignee_id", Value: nil})
		} else {
			conditions = append(conditions, bson.E{Key: "assignee_id", Value: *filter.AssigneeID})
		}
	}

	return conditions
}

type PaginateFormResponsesParams struct {
	Limit  int64
	Offset int64
	Filter FormResponsesFilter
}

func PaginateFormResponses(
	ctx context.Context,
	db *mongo.Database,
	params PaginateFormResponsesParams,
) ([]FormResponse, error) {
	cursor, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).Find(ctx,
		params.Filter.bsonFilter(),
		&options.FindOptions{
			Limit: &params.Limit,
			Skip:  &params.Offset,
			Sort:  bson.D{{Key: "created_at", Value: -1}},
		})
	if err != nil {
		return nil, err
	}

	formResponses := []FormResponse{}
	for cursor.Next(ctx) {
		var res FormResponse
		if err := cursor.Decode(&res); err != nil {
			return nil, err
		}
		formResponses = append(formResponses, res)
	}

	return formResponses, nil
}

func CountFormResponses(ctx context.Context, db *mongo.Database, filter FormResponsesFilter) (int64, error) {
	return db.Collection(FORM_RESPONSES_COLLECTION_NAME).CountDocuments(ctx, filter.bsonFilter())
}

type GetFormResponsesCountParams struct {
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
}

func GetFormResponsesCount(ctx context.Context, db *mongo.Database, params GetFormResponsesCountParams) (int64, error) {
	count, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).CountDocuments(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "deleted", Value: false},
	})
	if err != nil {
		return 0, err
	}

	return count, nil
}

type GetAllFormResponsesParams struct {
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
}

// GetUserFormResponsesCount counts one user's responses to a form,
// used to enforce forms that do not allow multiple responses.
func GetUserFormResponsesCount(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams, userId uuid.UUID) (int64, error) {
	count, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).CountDocuments(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "created_by_id", Value: userId.String()},
		{Key: "deleted", Value: false},
	})
	if err != nil {
		return 0, err
	}

	return count, nil
}

func GetAllFormResponses(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams) ([]FormResponse, error) {
	formResponses := []FormResponse{}
	cursor, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).Find(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "deleted", Value: false},
	})
	if err != nil {
		return nil, err
	}

	for cursor.Next(ctx) {
		var formResponse FormResponse
		if err := cursor.Decode(&formResponse); err != nil {
			return nil, err
		}
		formResponses = append(formResponses, formResponse)
	}

	return formResponses, nil
}

// GetFormResponsesByDay groups a form's responses per calendar day in the given
// timezone, so the analytics chart matches the days users see in their own clock.
func GetFormResponsesByDay(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams, timezone string) (map[string]int, error) {
	location := "UTC"
	if timezone != "" {
		location = timezone
	}

	cursor, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.D{
			{Key: "form_id", Value: params.FormID.String()},
			{Key: "workspace_id", Value: params.WorkspaceID.String()},
			{Key: "deleted", Value: false},
		}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: bson.D{{Key: "$dateToString", Value: bson.D{
				{Key: "format", Value: "%Y-%m-%d"},
				{Key: "date", Value: "$created_at"},
				{Key: "timezone", Value: location},
			}}}},
			{Key: "count", Value: bson.D{{Key: "$sum", Value: 1}}},
		}}},
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	byDay := map[string]int{}
	for cursor.Next(ctx) {
		var row struct {
			Date  string `bson:"_id"`
			Count int    `bson:"count"`
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		byDay[row.Date] = row.Count
	}
	return byDay, cursor.Err()
}

func ForEachFormResponse(
	ctx context.Context,
	db *mongo.Database,
	params GetAllFormResponsesParams,
	visit func(FormResponse) error,
) error {
	cursor, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).Find(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "deleted", Value: false},
	})
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)

	for cursor.Next(ctx) {
		var response FormResponse
		if err := cursor.Decode(&response); err != nil {
			return err
		}
		if err := visit(response); err != nil {
			return err
		}
	}
	return cursor.Err()
}

// DeleteFormResponsesByFormId permanently removes every response of a form.
// Called when a form is deleted: responses (mostly anonymous) must not outlive
// their form — there is no other purge path.
func DeleteFormResponsesByFormId(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams) error {
	_, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).DeleteMany(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
	})
	return err
}

// FindFormResponseByAnswersHash finds an earlier response of the same form
// with identical answers, so the inbox can flag duplicates.
func FindFormResponseByAnswersHash(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams, hash string) (FormResponse, error) {
	var response FormResponse
	err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).FindOne(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "deleted", Value: false},
		{Key: "answers_hash", Value: hash},
	}).Decode(&response)
	if err != nil {
		return FormResponse{}, err
	}
	return response, nil
}

// FindLatestUserFormResponse returns the user's most recent response, used
// when the form lets a responder edit their answer.
func FindLatestUserFormResponse(ctx context.Context, db *mongo.Database, params GetAllFormResponsesParams, userId uuid.UUID) (FormResponse, error) {
	var response FormResponse
	err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).FindOne(ctx, bson.D{
		{Key: "form_id", Value: params.FormID.String()},
		{Key: "workspace_id", Value: params.WorkspaceID.String()},
		{Key: "deleted", Value: false},
		{Key: "created_by_id", Value: userId.String()},
	}, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&response)
	if err != nil {
		return FormResponse{}, err
	}
	return response, nil
}

// UpdateFormResponseAnswers replaces the answers of an existing response.
// singleResponseEmail, when set, keeps the per-email uniqueness honest after
// an edit (a stale value would let two responses share one email).
func UpdateFormResponseAnswers(
	ctx context.Context,
	db *mongo.Database,
	ref FormResponseRefParams,
	response map[string]interface{},
	answersHash string,
	singleResponseEmail *string,
) (bool, error) {
	set := bson.D{
		{Key: "response", Value: response},
		{Key: "answers_hash", Value: answersHash},
		{Key: "updated_at", Value: time.Now()},
	}
	if singleResponseEmail != nil {
		set = append(set, bson.E{Key: "single_response_email", Value: *singleResponseEmail})
	}

	res, err := db.Collection(FORM_RESPONSES_COLLECTION_NAME).UpdateOne(ctx, ref.filter(), bson.D{{Key: "$set", Value: set}})
	if err != nil {
		return false, err
	}
	return res.MatchedCount > 0, nil
}
