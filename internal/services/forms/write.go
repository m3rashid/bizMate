package forms

import (
	"context"
	"errors"

	"bizMate/internal/data/repository"
	formdomain "bizMate/internal/domain/forms"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/permissions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Write errors are transport-neutral: each edge maps them to its own status, message or tool error.
var (
	ErrFormNotFound     = errors.New("form not found")
	ErrInvalidFormTitle = errors.New("invalid form title")
	ErrInvalidFormField = errors.New("invalid form field")
)

// FormBodyError carries structured body problems so an edge can localize them or flatten them into a tool error.
type FormBodyError struct {
	Groups [][]model.FormValidationError
}

func (e *FormBodyError) Error() string { return "invalid form body" }

// NotificationRulesError carries the rule problems, already resolved against the form body.
type NotificationRulesError struct {
	Errors []model.FormValidationError
}

func (e *NotificationRulesError) Error() string { return "invalid notification rules" }

// CreateInput is the transport-neutral create payload; the actor supplies workspace and author.
type CreateInput struct {
	ID                      uuid.UUID
	Title                   string
	Description             string
	Active                  *bool
	SendResponseEmail       *bool
	AllowAnonymousResponses *bool
	AllowMultipleResponses  *bool
	SubmitText              *string
	CancelText              *string
	FormBody                model.FormBody
	LogoUrl                 string
	PrimaryColor            string
	ThankYouMessage         string
	RedirectUrl             string
	MaxResponses            int32
	ClosesAt                pgtype.Timestamptz
	OneResponsePerEmail     bool
	AllowResponseUpdate     bool
}

// validateSettings is the one place for the bounds every write shares.
func validateSettings(description, thankYouMessage string, maxResponses int32) error {
	if len(description) > formdomain.MaxFormDescriptionLength ||
		len(thankYouMessage) > formdomain.MaxFormThankYouMessageLength ||
		maxResponses < 0 || maxResponses > formdomain.MaxFormResponses {
		return ErrInvalidFormField
	}
	return nil
}

func validateBody(body model.FormBody) error {
	if len(body) == 0 {
		return &FormBodyError{}
	}
	if groups := formdomain.ValidateFormBodyMeta(body); len(groups) > 0 {
		return &FormBodyError{Groups: groups}
	}
	return nil
}

// CreateForm validates and persists a form, returning its id.
func CreateForm(ctx context.Context, queries *repository.Queries, actor permissions.Actor, input CreateInput) (uuid.UUID, error) {
	title, ok := formdomain.NormalizeFormTitle(input.Title)
	if !ok {
		return uuid.Nil, ErrInvalidFormTitle
	}
	if err := validateSettings(input.Description, input.ThankYouMessage, input.MaxResponses); err != nil {
		return uuid.Nil, err
	}
	if err := validateBody(input.FormBody); err != nil {
		return uuid.Nil, err
	}

	id := input.ID
	if id == uuid.Nil {
		generated, err := shared.GenerateUuidV7()
		if err != nil {
			return uuid.Nil, err
		}
		id = generated
	}
	if err := queries.CreateForm(ctx, repository.CreateFormParams{
		ID:                      id,
		WorkspaceID:             actor.WorkspaceID,
		CreatedByID:             actor.UserID,
		Title:                   title,
		Description:             input.Description,
		Active:                  input.Active,
		SendResponseEmail:       input.SendResponseEmail,
		AllowAnonymousResponses: input.AllowAnonymousResponses,
		AllowMultipleResponses:  input.AllowMultipleResponses,
		SubmitText:              input.SubmitText,
		CancelText:              input.CancelText,
		FormBody:                input.FormBody,
		LogoUrl:                 input.LogoUrl,
		PrimaryColor:            input.PrimaryColor,
		ThankYouMessage:         input.ThankYouMessage,
		RedirectUrl:             input.RedirectUrl,
		MaxResponses:            input.MaxResponses,
		ClosesAt:                input.ClosesAt,
		OneResponsePerEmail:     input.OneResponsePerEmail,
		AllowResponseUpdate:     input.AllowResponseUpdate,
	}); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// UpdateInput is a patch: nil keeps the stored value, except ClosesAt where a pointer to an
// invalid timestamp clears it (HTTP sends an empty close date, the agent has an explicit clear).
type UpdateInput struct {
	ID                      uuid.UUID
	Title                   *string
	Description             *string
	Active                  *bool
	SendResponseEmail       *bool
	AllowAnonymousResponses *bool
	AllowMultipleResponses  *bool
	SubmitText              *string
	CancelText              *string
	FormBody                *model.FormBody
	LogoUrl                 *string
	PrimaryColor            *string
	ThankYouMessage         *string
	RedirectUrl             *string
	MaxResponses            *int32
	ClosesAt                *pgtype.Timestamptz
	OneResponsePerEmail     *bool
	AllowResponseUpdate     *bool
	NotificationRules       *model.FormNotificationRuleList
}

// UpdateForm applies a patch to settings and, when given, the element tree, then returns the stored row.
func UpdateForm(ctx context.Context, queries *repository.Queries, actor permissions.Actor, input UpdateInput) (repository.Form, error) {
	form, err := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: input.ID, WorkspaceID: actor.WorkspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Form{}, ErrFormNotFound
	}
	if err != nil {
		return repository.Form{}, err
	}

	if input.Title != nil {
		title, ok := formdomain.NormalizeFormTitle(*input.Title)
		if !ok {
			return repository.Form{}, ErrInvalidFormTitle
		}
		form.Title = title
	}
	if input.Description != nil {
		form.Description = *input.Description
	}
	if input.ThankYouMessage != nil {
		form.ThankYouMessage = *input.ThankYouMessage
	}
	if input.MaxResponses != nil {
		form.MaxResponses = *input.MaxResponses
	}
	if err := validateSettings(form.Description, form.ThankYouMessage, form.MaxResponses); err != nil {
		return repository.Form{}, err
	}
	if input.FormBody != nil {
		if err := validateBody(*input.FormBody); err != nil {
			return repository.Form{}, err
		}
		form.FormBody = *input.FormBody
	}

	if input.Active != nil {
		form.Active = input.Active
	}
	if input.SendResponseEmail != nil {
		form.SendResponseEmail = input.SendResponseEmail
	}
	if input.AllowAnonymousResponses != nil {
		form.AllowAnonymousResponses = input.AllowAnonymousResponses
	}
	if input.AllowMultipleResponses != nil {
		form.AllowMultipleResponses = input.AllowMultipleResponses
	}
	if input.SubmitText != nil {
		form.SubmitText = input.SubmitText
	}
	if input.CancelText != nil {
		form.CancelText = input.CancelText
	}
	if input.LogoUrl != nil {
		form.LogoUrl = *input.LogoUrl
	}
	if input.PrimaryColor != nil {
		form.PrimaryColor = *input.PrimaryColor
	}
	if input.RedirectUrl != nil {
		form.RedirectUrl = *input.RedirectUrl
	}
	if input.ClosesAt != nil {
		form.ClosesAt = *input.ClosesAt
	}
	if input.OneResponsePerEmail != nil {
		form.OneResponsePerEmail = *input.OneResponsePerEmail
	}
	if input.AllowResponseUpdate != nil {
		form.AllowResponseUpdate = *input.AllowResponseUpdate
	}
	if input.NotificationRules != nil {
		form.NotificationRules = *input.NotificationRules
	}
	if problems := formdomain.ValidateNotificationRules(form.NotificationRules, form.FormBody); len(problems) > 0 {
		return repository.Form{}, &NotificationRulesError{Errors: problems}
	}

	if err := queries.WithinTx(ctx, func(tx *repository.Queries) error {
		if err := tx.UpdateForm(ctx, repository.UpdateFormParams{
			ID:                      form.ID,
			WorkspaceID:             form.WorkspaceID,
			Title:                   form.Title,
			Description:             form.Description,
			Active:                  form.Active,
			SendResponseEmail:       form.SendResponseEmail,
			AllowAnonymousResponses: form.AllowAnonymousResponses,
			AllowMultipleResponses:  form.AllowMultipleResponses,
			SubmitText:              form.SubmitText,
			CancelText:              form.CancelText,
			LogoUrl:                 form.LogoUrl,
			PrimaryColor:            form.PrimaryColor,
			ThankYouMessage:         form.ThankYouMessage,
			RedirectUrl:             form.RedirectUrl,
			MaxResponses:            form.MaxResponses,
			ClosesAt:                form.ClosesAt,
			OneResponsePerEmail:     form.OneResponsePerEmail,
			AllowResponseUpdate:     form.AllowResponseUpdate,
			NotificationRules:       form.NotificationRules,
		}); err != nil {
			return err
		}
		if input.FormBody == nil {
			return nil
		}
		return tx.UpdateFormBody(ctx, repository.UpdateFormBodyParams{
			ID:          form.ID,
			WorkspaceID: form.WorkspaceID,
			FormBody:    form.FormBody,
			SubmitText:  form.SubmitText,
			CancelText:  form.CancelText,
		})
	}); err != nil {
		return repository.Form{}, err
	}

	return queries.GetFormById(ctx, repository.GetFormByIdParams{ID: form.ID, WorkspaceID: actor.WorkspaceID})
}

// UpdateFormBody replaces the element tree after validating it against the form rules.
func UpdateFormBody(ctx context.Context, queries *repository.Queries, actor permissions.Actor, formID uuid.UUID, body model.FormBody, submitText, cancelText *string) error {
	form, err := queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: actor.WorkspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrFormNotFound
	}
	if err != nil {
		return err
	}
	if err := validateBody(body); err != nil {
		return err
	}
	return queries.UpdateFormBody(ctx, repository.UpdateFormBodyParams{
		ID:          form.ID,
		WorkspaceID: form.WorkspaceID,
		FormBody:    body,
		SubmitText:  submitText,
		CancelText:  cancelText,
	})
}
