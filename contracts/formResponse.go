package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

// FormResponseNote is one reviewer note on a response.
type FormResponseNote struct {
	ID          string    `json:"id"`
	Body        string    `json:"body"`
	CreatedByID string    `json:"created_by_id"`
	CreatedAt   time.Time `json:"created_at"`
}

// FormResponse is the response document the API returns. Internal columns
// (single-response keys, answer hash, legacy id) never leave the server.
type FormResponse struct {
	ID          uuid.UUID              `json:"id"`
	FormID      string                 `json:"form_id"`
	Deleted     *bool                  `json:"deleted"`
	WorkspaceID string                 `json:"workspace_id"`
	CreatedAt   time.Time              `json:"created_at"`
	CreatedByID string                 `json:"created_by_id"`
	DeviceIp    *string                `json:"device_ip"`
	DuplicateOf *string                `json:"duplicate_of,omitempty"`
	Status      string                 `json:"status,omitempty"`
	AssigneeID  *string                `json:"assignee_id,omitempty"`
	Notes       []FormResponseNote     `json:"notes,omitempty"`
	Response    map[string]interface{} `json:"response"`
}

func FormResponseFromView(view repository.FormResponseView) FormResponse {
	notes := make([]FormResponseNote, 0, len(view.Notes))
	for _, note := range view.Notes {
		notes = append(notes, FormResponseNote{ID: note.ID, Body: note.Body, CreatedByID: note.CreatedByID, CreatedAt: note.CreatedAt})
	}
	return FormResponse{
		ID:          view.ID,
		FormID:      view.FormID,
		Deleted:     view.Deleted,
		WorkspaceID: view.WorkspaceID,
		CreatedAt:   view.CreatedAt,
		CreatedByID: view.CreatedByID,
		DeviceIp:    view.DeviceIp,
		DuplicateOf: view.DuplicateOf,
		Status:      view.Status,
		AssigneeID:  view.AssigneeID,
		Notes:       notes,
		Response:    view.Response,
	}
}

func FormResponsesFromViews(views []repository.FormResponseView) []FormResponse {
	out := make([]FormResponse, 0, len(views))
	for _, view := range views {
		out = append(out, FormResponseFromView(view))
	}
	return out
}

// MyFormResponse is the responder's own earlier answer, reopened for editing.
type MyFormResponse struct {
	ID        uuid.UUID              `json:"id"`
	Response  map[string]interface{} `json:"response"`
	CreatedAt time.Time              `json:"created_at"`
}

// FormResponseReqBody is one submitted answer.
type FormResponseReqBody struct {
	Responses  map[string]interface{} `json:"response" validate:"required"`
	Honeypot   string                 `json:"_hp"`
	DraftToken string                 `json:"draft_token"`
}

// AddFormResponseNoteReqBody adds a reviewer note to a response.
type AddFormResponseNoteReqBody struct {
	Note string `json:"note" validate:"required,min=1,max=2000"`
}

// UpdateFormResponseReqBody changes a response's review status or assignee.
type UpdateFormResponseReqBody struct {
	Status     *string `json:"status" validate:"omitempty,oneof=new reviewed archived"`
	AssigneeID *string `json:"assignee_id"`
}

// SaveDraftReqBody stores a partially filled answer.
type SaveDraftReqBody struct {
	Token    string                 `json:"token"`
	Response map[string]interface{} `json:"response"`
}

// FormFileUploadReqBody reserves an asset for one file answer.
type FormFileUploadReqBody struct {
	Name        string `json:"name" validate:"required,max=255"`
	ContentType string `json:"content_type" validate:"max=150"`
	Size        int64  `json:"size" validate:"required,gt=0"`
}
