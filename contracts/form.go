package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Form mirrors the form row returned by the forms endpoints. Rich JSON fields
// (the element tree, routing rules) are opaque here: the web app refines them
// with its own union types.
type Form struct {
	ID                      uuid.UUID                           `json:"id"`
	Deleted                 *bool                               `json:"deleted"`
	CreatedAt               time.Time                           `json:"created_at"`
	WorkspaceID             uuid.UUID                           `json:"workspace_id"`
	CreatedByID             uuid.UUID                           `json:"created_by_id"`
	Title                   string                              `json:"title"`
	Description             string                              `json:"description"`
	FormBody                repository.FormBody                 `json:"form_body"`
	Active                  *bool                               `json:"active"`
	SubmitText              *string                             `json:"submit_text"`
	CancelText              *string                             `json:"cancel_text"`
	SendResponseEmail       *bool                               `json:"send_response_email"`
	AllowAnonymousResponses *bool                               `json:"allow_anonymous_responses"`
	AllowMultipleResponses  *bool                               `json:"allow_multiple_responses"`
	FirstViewedAt           *time.Time                          `json:"first_viewed_at"`
	LogoUrl                 string                              `json:"logo_url"`
	PrimaryColor            string                              `json:"primary_color"`
	ThankYouMessage         string                              `json:"thank_you_message"`
	RedirectUrl             string                              `json:"redirect_url"`
	MaxResponses            int32                               `json:"max_responses"`
	ClosesAt                *time.Time                          `json:"closes_at"`
	OneResponsePerEmail     bool                                `json:"one_response_per_email"`
	AllowResponseUpdate     bool                                `json:"allow_response_update"`
	NotificationRules       repository.FormNotificationRuleList `json:"notification_rules"`
}

func optionalTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	out := value.Time
	return &out
}

func FormFromModel(form repository.Form) Form {
	return Form{
		ID:                      form.ID,
		Deleted:                 form.Deleted,
		CreatedAt:               form.CreatedAt.Time,
		WorkspaceID:             form.WorkspaceID,
		CreatedByID:             form.CreatedByID,
		Title:                   form.Title,
		Description:             form.Description,
		FormBody:                form.FormBody,
		Active:                  form.Active,
		SubmitText:              form.SubmitText,
		CancelText:              form.CancelText,
		SendResponseEmail:       form.SendResponseEmail,
		AllowAnonymousResponses: form.AllowAnonymousResponses,
		AllowMultipleResponses:  form.AllowMultipleResponses,
		FirstViewedAt:           optionalTime(form.FirstViewedAt),
		LogoUrl:                 form.LogoUrl,
		PrimaryColor:            form.PrimaryColor,
		ThankYouMessage:         form.ThankYouMessage,
		RedirectUrl:             form.RedirectUrl,
		MaxResponses:            form.MaxResponses,
		ClosesAt:                optionalTime(form.ClosesAt),
		OneResponsePerEmail:     form.OneResponsePerEmail,
		AllowResponseUpdate:     form.AllowResponseUpdate,
		NotificationRules:       form.NotificationRules,
	}
}

func FormsFromModels(forms []repository.Form) []Form {
	out := make([]Form, 0, len(forms))
	for _, form := range forms {
		out = append(out, FormFromModel(form))
	}
	return out
}

// FormSummary is one row of the forms list: the query leaves out the body and
// routing rules, which only the single-form endpoint returns.
type FormSummary struct {
	ID                      uuid.UUID  `json:"id"`
	CreatedAt               time.Time  `json:"created_at"`
	WorkspaceID             uuid.UUID  `json:"workspace_id"`
	CreatedByID             uuid.UUID  `json:"created_by_id"`
	Title                   string     `json:"title"`
	Active                  *bool      `json:"active"`
	Description             string     `json:"description"`
	SendResponseEmail       *bool      `json:"send_response_email"`
	AllowAnonymousResponses *bool      `json:"allow_anonymous_responses"`
	AllowMultipleResponses  *bool      `json:"allow_multiple_responses"`
	SubmitText              *string    `json:"submit_text"`
	CancelText              *string    `json:"cancel_text"`
	LogoUrl                 string     `json:"logo_url"`
	PrimaryColor            string     `json:"primary_color"`
	ThankYouMessage         string     `json:"thank_you_message"`
	RedirectUrl             string     `json:"redirect_url"`
	MaxResponses            int32      `json:"max_responses"`
	ClosesAt                *time.Time `json:"closes_at"`
	OneResponsePerEmail     bool       `json:"one_response_per_email"`
	AllowResponseUpdate     bool       `json:"allow_response_update"`
}

func FormSummariesFromRows(rows []repository.PaginateFormsRow) []FormSummary {
	out := make([]FormSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, FormSummary{
			ID:                      row.ID,
			CreatedAt:               row.CreatedAt.Time,
			WorkspaceID:             row.WorkspaceID,
			CreatedByID:             row.CreatedByID,
			Title:                   row.Title,
			Active:                  row.Active,
			Description:             row.Description,
			SendResponseEmail:       row.SendResponseEmail,
			AllowAnonymousResponses: row.AllowAnonymousResponses,
			AllowMultipleResponses:  row.AllowMultipleResponses,
			SubmitText:              row.SubmitText,
			CancelText:              row.CancelText,
			LogoUrl:                 row.LogoUrl,
			PrimaryColor:            row.PrimaryColor,
			ThankYouMessage:         row.ThankYouMessage,
			RedirectUrl:             row.RedirectUrl,
			MaxResponses:            row.MaxResponses,
			ClosesAt:                optionalTime(row.ClosesAt),
			OneResponsePerEmail:     row.OneResponsePerEmail,
			AllowResponseUpdate:     row.AllowResponseUpdate,
		})
	}
	return out
}

// CreateFormReqBody is the shared form settings payload.
type CreateFormReqBody struct {
	Title                   string     `json:"title" validate:"required,min=5,max=50"`
	Description             string     `json:"description" validate:"max=50"`
	Active                  *bool      `json:"active"`
	SendResponseEmail       *bool      `json:"send_response_email"`
	AllowAnonymousResponses *bool      `json:"allow_anonymous_responses"`
	SubmitText              string     `json:"submit_text" validate:"min=5,max=50"`
	CancelText              string     `json:"cancel_text" validate:"min=5,max=50"`
	AllowMultipleResponses  *bool      `json:"allow_multiple_responses"`
	LogoUrl                 string     `json:"logo_url" validate:"omitempty,url,max=500"`
	PrimaryColor            string     `json:"primary_color" validate:"max=20"`
	ThankYouMessage         string     `json:"thank_you_message" validate:"max=500"`
	RedirectUrl             string     `json:"redirect_url" validate:"omitempty,url,max=500"`
	MaxResponses            int32      `json:"max_responses" validate:"gte=0,lte=1000000"`
	ClosesAt                *time.Time `json:"closes_at"`
	OneResponsePerEmail     bool       `json:"one_response_per_email"`
	AllowResponseUpdate     bool       `json:"allow_response_update"`
}

// CreateFormWithBodyReqBody is the create request; a new form must start with
// at least one element. The create fields are repeated flat because tygo does
// not flatten embedded structs.
type CreateFormWithBodyReqBody struct {
	Title                   string              `json:"title" validate:"required,min=5,max=50"`
	Description             string              `json:"description" validate:"max=50"`
	Active                  *bool               `json:"active"`
	SendResponseEmail       *bool               `json:"send_response_email"`
	AllowAnonymousResponses *bool               `json:"allow_anonymous_responses"`
	SubmitText              string              `json:"submit_text" validate:"min=5,max=50"`
	CancelText              string              `json:"cancel_text" validate:"min=5,max=50"`
	AllowMultipleResponses  *bool               `json:"allow_multiple_responses"`
	LogoUrl                 string              `json:"logo_url" validate:"omitempty,url,max=500"`
	PrimaryColor            string              `json:"primary_color" validate:"max=20"`
	ThankYouMessage         string              `json:"thank_you_message" validate:"max=500"`
	RedirectUrl             string              `json:"redirect_url" validate:"omitempty,url,max=500"`
	MaxResponses            int32               `json:"max_responses" validate:"gte=0,lte=1000000"`
	ClosesAt                *time.Time          `json:"closes_at"`
	OneResponsePerEmail     bool                `json:"one_response_per_email"`
	AllowResponseUpdate     bool                `json:"allow_response_update"`
	FormBody                repository.FormBody `json:"form_body" validate:"required,min=1"`
}

// UpdateFormReqBody is the update request. The create fields are repeated flat
// because tygo does not flatten embedded structs.
type UpdateFormReqBody struct {
	Title                   string                              `json:"title" validate:"required,min=5,max=50"`
	Description             string                              `json:"description" validate:"max=50"`
	Active                  *bool                               `json:"active"`
	SendResponseEmail       *bool                               `json:"send_response_email"`
	AllowAnonymousResponses *bool                               `json:"allow_anonymous_responses"`
	SubmitText              string                              `json:"submit_text" validate:"min=5,max=50"`
	CancelText              string                              `json:"cancel_text" validate:"min=5,max=50"`
	AllowMultipleResponses  *bool                               `json:"allow_multiple_responses"`
	LogoUrl                 string                              `json:"logo_url" validate:"omitempty,url,max=500"`
	PrimaryColor            string                              `json:"primary_color" validate:"max=20"`
	ThankYouMessage         string                              `json:"thank_you_message" validate:"max=500"`
	RedirectUrl             string                              `json:"redirect_url" validate:"omitempty,url,max=500"`
	MaxResponses            int32                               `json:"max_responses" validate:"gte=0,lte=1000000"`
	ClosesAt                *time.Time                          `json:"closes_at"`
	OneResponsePerEmail     bool                                `json:"one_response_per_email"`
	AllowResponseUpdate     bool                                `json:"allow_response_update"`
	ID                      uuid.UUID                           `json:"id" validate:"required"`
	NotificationRules       repository.FormNotificationRuleList `json:"notification_rules"`
}

// FormBodyReqBody replaces a form's element tree and button labels.
type FormBodyReqBody struct {
	FormBody   repository.FormBody `json:"form_body" validate:"required"`
	SubmitText *string             `json:"submit_text" validate:"omitempty,max=50"`
	CancelText *string             `json:"cancel_text" validate:"omitempty,max=50"`
}
