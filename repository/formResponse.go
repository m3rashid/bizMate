package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Form responses live in Postgres (they used to be Mongo documents). The sqlc
// row model stays internal: FormResponseView is the shape the API returns, so
// internal columns (single-response keys, answer hash, legacy id) never leak.

type FormResponseNote struct {
	ID          string    `json:"id"`
	Body        string    `json:"body"`
	CreatedByID string    `json:"created_by_id"`
	CreatedAt   time.Time `json:"created_at"`
}

type FormResponseNoteList []FormResponseNote

func (notes FormResponseNoteList) MarshalJSON() ([]byte, error) {
	if notes == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]FormResponseNote(notes))
}

// FormResponseView is the API-facing response document.
type FormResponseView struct {
	ID                   uuid.UUID              `json:"id"`
	LegacyMongoID        *string                `json:"-"`
	FormID               string                 `json:"form_id"`
	Deleted              bool                   `json:"deleted"`
	WorkspaceID          string                 `json:"workspace_id"`
	CreatedAt            time.Time              `json:"created_at"`
	CreatedByID          string                 `json:"created_by_id"`
	DeviceIp             *string                `json:"device_ip"`
	SingleResponseUserID *string                `json:"-"`
	SingleResponseEmail  *string                `json:"-"`
	AnswersHash          string                 `json:"-"`
	DuplicateOf          *string                `json:"duplicate_of,omitempty"`
	Status               string                 `json:"status,omitempty"`
	AssigneeID           *string                `json:"assignee_id,omitempty"`
	Notes                []FormResponseNote     `json:"notes,omitempty"`
	Response             map[string]interface{} `json:"response"`
}

type CreateFormResponseParams struct {
	ID                   uuid.UUID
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

type FormResponseRefParams struct {
	ResponseID  uuid.UUID
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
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

type PaginateFormResponsesParams struct {
	Limit  int64
	Offset int64
	Filter FormResponsesFilter
}

type GetAllFormResponsesParams struct {
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
}

type GetFormResponsesCountParams struct {
	FormID      uuid.UUID
	WorkspaceID uuid.UUID
}

type UpdateFormResponseMetadataParams struct {
	Status     *string
	AssigneeID *string
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func uuidStringPtr(id pgtype.UUID) *string {
	if !id.Valid {
		return nil
	}
	value := uuid.UUID(id.Bytes).String()
	return &value
}

func pgUUIDFromStringPtr(id *string) pgtype.UUID {
	if id == nil || *id == "" {
		return pgtype.UUID{}
	}
	parsed, err := uuid.Parse(*id)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: parsed, Valid: true}
}

func pgTime(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func formResponseViewFromRow(row FormResponse) FormResponseView {
	return FormResponseView{
		ID:                   row.ID,
		LegacyMongoID:        row.LegacyMongoID,
		FormID:               row.FormID.String(),
		Deleted:              row.Deleted,
		WorkspaceID:          row.WorkspaceID.String(),
		CreatedAt:            row.CreatedAt.Time,
		CreatedByID:          row.CreatedByID.String(),
		DeviceIp:             row.DeviceIp,
		SingleResponseUserID: uuidStringPtr(row.SingleResponseUserID),
		SingleResponseEmail:  row.SingleResponseEmail,
		AnswersHash:          derefString(row.AnswersHash),
		DuplicateOf:          uuidStringPtr(row.DuplicateOf),
		Status:               row.Status,
		AssigneeID:           uuidStringPtr(row.AssigneeID),
		Notes:                row.Notes,
		Response:             row.Answers,
	}
}

func CreateFormResponse(ctx context.Context, queries *Queries, params CreateFormResponseParams) (FormResponseView, error) {
	row, err := queries.InsertFormResponse(ctx, InsertFormResponseParams{
		ID:                   params.ID,
		FormID:               params.FormID,
		WorkspaceID:          params.WorkspaceID,
		CreatedByID:          params.CreatedByID,
		DeviceIp:             params.DeviceIp,
		SingleResponseUserID: pgUUIDFromStringPtr(params.SingleResponseUserID),
		SingleResponseEmail:  params.SingleResponseEmail,
		Answers:              params.Response,
		AnswersHash:          optionalString(params.AnswersHash),
		DuplicateOf:          pgUUIDFromStringPtr(params.DuplicateOf),
		Status:               "new",
		Notes:                FormResponseNoteList{},
	})
	if err != nil {
		return FormResponseView{}, err
	}
	return formResponseViewFromRow(row), nil
}

func GetFormResponseById(ctx context.Context, queries *Queries, ref FormResponseRefParams) (FormResponseView, error) {
	row, err := queries.GetFormResponseRowById(ctx, GetFormResponseRowByIdParams{
		ID: ref.ResponseID, FormID: ref.FormID, WorkspaceID: ref.WorkspaceID,
	})
	if err != nil {
		return FormResponseView{}, err
	}
	return formResponseViewFromRow(row), nil
}

// ResolveFormResponseID accepts a uuid or a legacy Mongo id, so old response
// links keep working after the storage move.
func ResolveFormResponseID(ctx context.Context, queries *Queries, formID, workspaceID uuid.UUID, raw string) (uuid.UUID, error) {
	if id, err := uuid.Parse(raw); err == nil {
		return id, nil
	}
	row, err := queries.GetFormResponseRowByLegacyId(ctx, GetFormResponseRowByLegacyIdParams{
		LegacyMongoID: &raw, FormID: formID, WorkspaceID: workspaceID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return row.ID, nil
}

func DeleteFormResponse(ctx context.Context, queries *Queries, ref FormResponseRefParams) (bool, error) {
	rows, err := queries.SoftDeleteFormResponse(ctx, SoftDeleteFormResponseParams{
		ID: ref.ResponseID, FormID: ref.FormID, WorkspaceID: ref.WorkspaceID,
	})
	return rows > 0, err
}

func AddFormResponseNote(ctx context.Context, queries *Queries, ref FormResponseRefParams, note FormResponseNote) (bool, error) {
	noteJSON, err := json.Marshal(note)
	if err != nil {
		return false, err
	}
	rows, err := queries.AppendFormResponseNote(ctx, AppendFormResponseNoteParams{
		Note: noteJSON, ID: ref.ResponseID, FormID: ref.FormID, WorkspaceID: ref.WorkspaceID,
	})
	return rows > 0, err
}

func DeleteFormResponseNote(ctx context.Context, queries *Queries, ref FormResponseRefParams, noteID string) (bool, error) {
	_, err := queries.RemoveFormResponseNote(ctx, RemoveFormResponseNoteParams{
		NoteID: noteID, ID: ref.ResponseID, FormID: ref.FormID, WorkspaceID: ref.WorkspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func UpdateFormResponseMetadata(ctx context.Context, queries *Queries, ref FormResponseRefParams, params UpdateFormResponseMetadataParams) (bool, error) {
	clearAssignee := params.AssigneeID != nil && *params.AssigneeID == ""
	var assignee pgtype.UUID
	if params.AssigneeID != nil && *params.AssigneeID != "" {
		assignee = pgUUIDFromStringPtr(params.AssigneeID)
		if !assignee.Valid {
			return false, errors.New("invalid assignee id")
		}
	}

	rows, err := queries.SetFormResponseMetadata(ctx, SetFormResponseMetadataParams{
		Status:        params.Status,
		ClearAssignee: clearAssignee,
		AssigneeID:    assignee,
		ID:            ref.ResponseID,
		FormID:        ref.FormID,
		WorkspaceID:   ref.WorkspaceID,
	})
	return rows > 0, err
}

// formResponseFilterArgs flattens the API filter into the values both the page
// and the count query take.
type formResponseFilterArgs struct {
	formID         uuid.UUID
	workspaceID    uuid.UUID
	createdFrom    pgtype.Timestamptz
	createdTo      pgtype.Timestamptz
	status         *string
	onlyUnassigned bool
	assigneeID     pgtype.UUID
	search         *string
	searchFields   []string
}

func newFormResponseFilterArgs(filter FormResponsesFilter) formResponseFilterArgs {
	args := formResponseFilterArgs{
		formID:       filter.FormID,
		workspaceID:  filter.WorkspaceID,
		createdFrom:  pgTime(filter.From),
		createdTo:    pgTime(filter.To),
		status:       filter.Status,
		searchFields: filter.SearchFields,
	}
	if filter.Search != "" {
		search := filter.Search
		args.search = &search
	}
	if filter.AssigneeID != nil {
		if *filter.AssigneeID == "" {
			args.onlyUnassigned = true
		} else {
			args.assigneeID = pgUUIDFromStringPtr(filter.AssigneeID)
		}
	}
	return args
}

func PaginateFormResponses(ctx context.Context, queries *Queries, params PaginateFormResponsesParams) ([]FormResponseView, error) {
	args := newFormResponseFilterArgs(params.Filter)
	rows, err := queries.ListFormResponsesPage(ctx, ListFormResponsesPageParams{
		FormID:         args.formID,
		WorkspaceID:    args.workspaceID,
		CreatedFrom:    args.createdFrom,
		CreatedTo:      args.createdTo,
		Status:         args.status,
		OnlyUnassigned: args.onlyUnassigned,
		AssigneeID:     args.assigneeID,
		Search:         args.search,
		SearchFields:   args.searchFields,
		Limit:          int32(params.Limit),
		Offset:         int32(params.Offset),
	})
	if err != nil {
		return nil, err
	}
	responses := make([]FormResponseView, 0, len(rows))
	for _, row := range rows {
		responses = append(responses, formResponseViewFromRow(row))
	}
	return responses, nil
}

func CountFormResponses(ctx context.Context, queries *Queries, filter FormResponsesFilter) (int64, error) {
	args := newFormResponseFilterArgs(filter)
	return queries.CountFormResponsesByFilter(ctx, CountFormResponsesByFilterParams{
		FormID:         args.formID,
		WorkspaceID:    args.workspaceID,
		CreatedFrom:    args.createdFrom,
		CreatedTo:      args.createdTo,
		Status:         args.status,
		OnlyUnassigned: args.onlyUnassigned,
		AssigneeID:     args.assigneeID,
		Search:         args.search,
		SearchFields:   args.searchFields,
	})
}

func GetFormResponsesCount(ctx context.Context, queries *Queries, params GetFormResponsesCountParams) (int64, error) {
	return queries.CountFormResponsesByForm(ctx, CountFormResponsesByFormParams{
		FormID: params.FormID, WorkspaceID: params.WorkspaceID,
	})
}

func GetUserFormResponsesCount(ctx context.Context, queries *Queries, params GetAllFormResponsesParams, userID uuid.UUID) (int64, error) {
	return queries.CountFormResponsesByUser(ctx, CountFormResponsesByUserParams{
		FormID: params.FormID, WorkspaceID: params.WorkspaceID, CreatedByID: userID,
	})
}

const formResponsePageSize = 500

func GetAllFormResponses(ctx context.Context, queries *Queries, params GetAllFormResponsesParams) ([]FormResponseView, error) {
	responses := []FormResponseView{}
	if err := ForEachFormResponse(ctx, queries, params, func(response FormResponseView) error {
		responses = append(responses, response)
		return nil
	}); err != nil {
		return nil, err
	}
	return responses, nil
}

// GetFormResponsesByDay groups a form's responses per calendar day in the
// given timezone, so the analytics chart matches the days users see.
func GetFormResponsesByDay(ctx context.Context, queries *Queries, params GetAllFormResponsesParams, timezone string) (map[string]int, error) {
	if timezone == "" {
		timezone = "UTC"
	}
	rows, err := queries.GroupFormResponsesByDay(ctx, GroupFormResponsesByDayParams{
		Timezone: timezone, FormID: params.FormID, WorkspaceID: params.WorkspaceID,
	})
	if err != nil {
		return nil, err
	}
	byDay := map[string]int{}
	for _, row := range rows {
		byDay[row.Day] = int(row.Count)
	}
	return byDay, nil
}

// ForEachFormResponse visits a form's responses one keyset page at a time, so
// an export never holds the whole form in memory.
func ForEachFormResponse(ctx context.Context, queries *Queries, params GetAllFormResponsesParams, visit func(FormResponseView) error) error {
	// a valid zero time keeps the first page unbounded: a NULL would make the
	// row comparison unknown and return nothing
	afterCreatedAt := pgtype.Timestamptz{Time: time.Time{}, Valid: true}
	afterID := uuid.Nil
	for {
		rows, err := queries.ListAllFormResponses(ctx, ListAllFormResponsesParams{
			FormID:         params.FormID,
			WorkspaceID:    params.WorkspaceID,
			AfterCreatedAt: afterCreatedAt,
			AfterID:        afterID,
			PageLimit:      formResponsePageSize,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := visit(formResponseViewFromRow(row)); err != nil {
				return err
			}
		}
		if len(rows) < formResponsePageSize {
			return nil
		}
		last := rows[len(rows)-1]
		afterCreatedAt = last.CreatedAt
		afterID = last.ID
	}
}

func DeleteFormResponsesByFormId(ctx context.Context, queries *Queries, params GetAllFormResponsesParams) error {
	return queries.PurgeFormResponsesByForm(ctx, PurgeFormResponsesByFormParams{
		FormID: params.FormID, WorkspaceID: params.WorkspaceID,
	})
}

func FindFormResponseByAnswersHash(ctx context.Context, queries *Queries, params GetAllFormResponsesParams, hash string) (FormResponseView, error) {
	row, err := queries.FindFormResponseRowByAnswersHash(ctx, FindFormResponseRowByAnswersHashParams{
		FormID: params.FormID, WorkspaceID: params.WorkspaceID, AnswersHash: &hash,
	})
	if err != nil {
		return FormResponseView{}, err
	}
	return formResponseViewFromRow(row), nil
}

func FindLatestUserFormResponse(ctx context.Context, queries *Queries, params GetAllFormResponsesParams, userID uuid.UUID) (FormResponseView, error) {
	row, err := queries.FindLatestFormResponseRowForUser(ctx, FindLatestFormResponseRowForUserParams{
		FormID: params.FormID, WorkspaceID: params.WorkspaceID, CreatedByID: userID,
	})
	if err != nil {
		return FormResponseView{}, err
	}
	return formResponseViewFromRow(row), nil
}

func UpdateFormResponseAnswers(ctx context.Context, queries *Queries, ref FormResponseRefParams, response map[string]interface{}, answersHash string, singleResponseEmail *string) (bool, error) {
	rows, err := queries.SetFormResponseAnswers(ctx, SetFormResponseAnswersParams{
		Answers:             response,
		AnswersHash:         &answersHash,
		SingleResponseEmail: singleResponseEmail,
		ID:                  ref.ResponseID,
		FormID:              ref.FormID,
		WorkspaceID:         ref.WorkspaceID,
	})
	return rows > 0, err
}
