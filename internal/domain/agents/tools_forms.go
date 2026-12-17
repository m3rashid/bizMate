package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"bizMate/internal/data/repository"
	formdomain "bizMate/internal/domain/forms"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/shared"
	formservice "bizMate/internal/services/forms"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Form tools mirror the HTTP form routes: form CRUD checks FormObjectType, response
// management checks FormResponsesObjectType, and Registry.Invoke intersects the
// actor's permissions with the agent's scopes. Activation stays on forms.publish /
// forms.unpublish so the high-risk approval gate cannot be bypassed by an update.

func normalizeFormTitle(title string) (string, bool) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 50 {
		return "", false
	}
	return title, true
}

func parseUuidArg(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, ErrInvalidInput
	}
	return id, nil
}

func loadForm(ctx context.Context, env ToolEnv, raw string) (repository.Form, error) {
	id, err := parseUuidArg(raw)
	if err != nil {
		return repository.Form{}, err
	}
	return env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
}

// resolveFormResponse scopes the form to the workspace before touching the response,
// exactly like the HTTP response routes.
func resolveFormResponse(ctx context.Context, env ToolEnv, formIDRaw, responseIDRaw string) (repository.FormResponseRefParams, error) {
	formID, err := parseUuidArg(formIDRaw)
	if err != nil {
		return repository.FormResponseRefParams{}, err
	}
	if _, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
		return repository.FormResponseRefParams{}, err
	}
	responseID, err := repository.ResolveFormResponseID(ctx, env.Queries, formID, env.Actor.WorkspaceID, strings.TrimSpace(responseIDRaw))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.FormResponseRefParams{}, fmt.Errorf("%w: unknown response", ErrInvalidInput)
		}
		return repository.FormResponseRefParams{}, err
	}
	return repository.FormResponseRefParams{ResponseID: responseID, FormID: formID, WorkspaceID: env.Actor.WorkspaceID}, nil
}

// invalidFormErrors flattens domain validation into one model-readable message.
func invalidFormErrors(groups [][]model.FormValidationError) error {
	messages := []string{}
	for _, group := range groups {
		for _, validationError := range group {
			message := validationError.Key
			for key, value := range validationError.Params {
				message = strings.ReplaceAll(message, "{{."+key+"}}", fmt.Sprint(value))
			}
			messages = append(messages, message)
		}
	}
	if len(messages) == 0 {
		return ErrInvalidInput
	}
	return fmt.Errorf("%w: %s", ErrInvalidInput, strings.Join(messages, "; "))
}

func validateFormBody(body model.FormBody) error {
	if len(body) == 0 {
		return fmt.Errorf("%w: form_body needs at least one element", ErrInvalidInput)
	}
	if groups := formdomain.ValidateFormBodyMeta(body); len(groups) > 0 {
		return invalidFormErrors(groups)
	}
	return nil
}

func parseOptionalTime(raw string) (pgtype.Timestamptz, error) {
	if strings.TrimSpace(raw) == "" {
		return pgtype.Timestamptz{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return pgtype.Timestamptz{}, ErrInvalidInput
	}
	return pgtype.Timestamptz{Time: parsed, Valid: true}, nil
}

// updateFormRow writes the form back unchanged except for active; nil keeps the stored value.
func updateFormRow(ctx context.Context, queries *repository.Queries, form repository.Form, active *bool) error {
	return queries.UpdateForm(ctx, repository.UpdateFormParams{
		ID:                      form.ID,
		WorkspaceID:             form.WorkspaceID,
		Title:                   form.Title,
		Description:             form.Description,
		Active:                  active,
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
	})
}

const formBodySchema = `{"type":"array","description":"Form elements. Each element is {id, name, props, children}; input elements need props.name, which is the response key. Element names: input, textareaInput, phoneNumberInput, richTextInput, togglerInput, singleSelectInput, radioInput, multiSelectInput, numberInput, ratingInput, fileUploadInput, hiddenInput, dateInput, heading, paragraph, sectionHeading, divider, pageBreak, image, link, code. Select elements need props.options.","items":{"type":"object","required":["id","name","props"],"properties":{"id":{"type":"string"},"name":{"type":"string"},"props":{"type":"object"},"children":{"type":"array","items":{"type":"object"}}}}}`

type createFormInput struct {
	Title                   string         `json:"title"`
	Description             string         `json:"description"`
	FormBody                model.FormBody `json:"form_body"`
	SendResponseEmail       *bool          `json:"send_response_email"`
	AllowAnonymousResponses *bool          `json:"allow_anonymous_responses"`
	AllowMultipleResponses  *bool          `json:"allow_multiple_responses"`
	SubmitText              string         `json:"submit_text"`
	CancelText              string         `json:"cancel_text"`
	LogoUrl                 string         `json:"logo_url"`
	PrimaryColor            string         `json:"primary_color"`
	ThankYouMessage         string         `json:"thank_you_message"`
	RedirectUrl             string         `json:"redirect_url"`
	MaxResponses            int32          `json:"max_responses"`
	ClosesAt                string         `json:"closes_at"`
	OneResponsePerEmail     bool           `json:"one_response_per_email"`
	AllowResponseUpdate     bool           `json:"allow_response_update"`
}

func createFormTool() Tool {
	return NewQueriesTool("forms.create", func(ctx context.Context, env ToolEnv, in createFormInput) (map[string]string, error) {
		title, ok := normalizeFormTitle(in.Title)
		if !ok || len(in.Description) > 50 || len(in.ThankYouMessage) > 500 || in.MaxResponses < 0 || in.MaxResponses > 1000000 {
			return nil, ErrInvalidInput
		}
		if err := validateFormBody(in.FormBody); err != nil {
			return nil, err
		}
		closesAt, err := parseOptionalTime(in.ClosesAt)
		if err != nil {
			return nil, err
		}

		id := env.ObjectID
		if id == uuid.Nil {
			// act-within-scope and MCP act calls reach the handler without the pre-generated id the approval path provides
			generated, err := shared.GenerateUuidV7()
			if err != nil {
				return nil, err
			}
			id = generated
		}
		inactive := false
		if err := env.Queries.CreateForm(ctx, repository.CreateFormParams{
			ID:                      id,
			WorkspaceID:             env.Actor.WorkspaceID,
			CreatedByID:             env.Actor.UserID,
			Title:                   title,
			Description:             in.Description,
			Active:                  &inactive,
			SendResponseEmail:       in.SendResponseEmail,
			AllowAnonymousResponses: in.AllowAnonymousResponses,
			AllowMultipleResponses:  in.AllowMultipleResponses,
			SubmitText:              optionalString(in.SubmitText),
			CancelText:              optionalString(in.CancelText),
			FormBody:                in.FormBody,
			LogoUrl:                 in.LogoUrl,
			PrimaryColor:            in.PrimaryColor,
			ThankYouMessage:         in.ThankYouMessage,
			RedirectUrl:             in.RedirectUrl,
			MaxResponses:            in.MaxResponses,
			ClosesAt:                closesAt,
			OneResponsePerEmail:     in.OneResponsePerEmail,
			AllowResponseUpdate:     in.AllowResponseUpdate,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[createFormInput, map[string]string]{
		Description: "Create a form with its fields. The form starts inactive; use forms.publish to make it live. The change is proposed and needs approval unless the agent may act within scope.",
		Schema: json.RawMessage(`{"type":"object","required":["title","form_body"],"properties":{
			"title":{"type":"string","description":"1-50 characters"},
			"description":{"type":"string","description":"max 50 characters"},
			"form_body":` + formBodySchema + `,
			"send_response_email":{"type":"boolean"},
			"allow_anonymous_responses":{"type":"boolean"},
			"allow_multiple_responses":{"type":"boolean"},
			"submit_text":{"type":"string"},
			"cancel_text":{"type":"string"},
			"logo_url":{"type":"string"},
			"primary_color":{"type":"string"},
			"thank_you_message":{"type":"string"},
			"redirect_url":{"type":"string"},
			"max_responses":{"type":"integer","minimum":0,"maximum":1000000},
			"closes_at":{"type":"string","description":"RFC3339"},
			"one_response_per_email":{"type":"boolean"},
			"allow_response_update":{"type":"boolean"}
		}}`),
		ObjectType: repository.FormObjectType,
		Level:      repository.PermissionLevelCreate,
		Risk:       RiskLowWrite,
		MCPTier:    MCPTierAct,
		// shortcut: no undo for form writes until the task-only undo machinery is generalized, add it when form undo matters
		Undo:    UndoNone,
		Summary: func(out map[string]string) string { return "Created form " + out["id"] },
	})
}

type updateFormInput struct {
	FormID                  string                          `json:"form_id"`
	Title                   *string                         `json:"title"`
	Description             *string                         `json:"description"`
	SendResponseEmail       *bool                           `json:"send_response_email"`
	AllowAnonymousResponses *bool                           `json:"allow_anonymous_responses"`
	AllowMultipleResponses  *bool                           `json:"allow_multiple_responses"`
	SubmitText              *string                         `json:"submit_text"`
	CancelText              *string                         `json:"cancel_text"`
	LogoUrl                 *string                         `json:"logo_url"`
	PrimaryColor            *string                         `json:"primary_color"`
	ThankYouMessage         *string                         `json:"thank_you_message"`
	RedirectUrl             *string                         `json:"redirect_url"`
	MaxResponses            *int32                          `json:"max_responses"`
	ClosesAt                *time.Time                      `json:"closes_at"`
	ClearClosesAt           bool                            `json:"clear_closes_at"`
	OneResponsePerEmail     *bool                           `json:"one_response_per_email"`
	AllowResponseUpdate     *bool                           `json:"allow_response_update"`
	NotificationRules       *model.FormNotificationRuleList `json:"notification_rules"`
}

func updateFormTool() Tool {
	return NewQueriesTool("forms.update", func(ctx context.Context, env ToolEnv, in updateFormInput) (map[string]string, error) {
		form, err := loadForm(ctx, env, in.FormID)
		if err != nil {
			return nil, err
		}
		if in.Title != nil {
			title, ok := normalizeFormTitle(*in.Title)
			if !ok {
				return nil, ErrInvalidInput
			}
			form.Title = title
		}
		if in.Description != nil {
			if len(*in.Description) > 50 {
				return nil, ErrInvalidInput
			}
			form.Description = *in.Description
		}
		if in.ThankYouMessage != nil {
			if len(*in.ThankYouMessage) > 500 {
				return nil, ErrInvalidInput
			}
			form.ThankYouMessage = *in.ThankYouMessage
		}
		if in.SendResponseEmail != nil {
			form.SendResponseEmail = in.SendResponseEmail
		}
		if in.AllowAnonymousResponses != nil {
			form.AllowAnonymousResponses = in.AllowAnonymousResponses
		}
		if in.AllowMultipleResponses != nil {
			form.AllowMultipleResponses = in.AllowMultipleResponses
		}
		if in.SubmitText != nil {
			form.SubmitText = optionalString(*in.SubmitText)
		}
		if in.CancelText != nil {
			form.CancelText = optionalString(*in.CancelText)
		}
		if in.LogoUrl != nil {
			form.LogoUrl = *in.LogoUrl
		}
		if in.PrimaryColor != nil {
			form.PrimaryColor = *in.PrimaryColor
		}
		if in.RedirectUrl != nil {
			form.RedirectUrl = *in.RedirectUrl
		}
		if in.MaxResponses != nil {
			if *in.MaxResponses < 0 || *in.MaxResponses > 1000000 {
				return nil, ErrInvalidInput
			}
			form.MaxResponses = *in.MaxResponses
		}
		if in.ClosesAt != nil {
			form.ClosesAt = pgtype.Timestamptz{Time: *in.ClosesAt, Valid: true}
		}
		if in.ClearClosesAt {
			form.ClosesAt = pgtype.Timestamptz{}
		}
		if in.OneResponsePerEmail != nil {
			form.OneResponsePerEmail = *in.OneResponsePerEmail
		}
		if in.AllowResponseUpdate != nil {
			form.AllowResponseUpdate = *in.AllowResponseUpdate
		}
		if in.NotificationRules != nil {
			if groups := formdomain.ValidateNotificationRules(*in.NotificationRules, form.FormBody); len(groups) > 0 {
				return nil, invalidFormErrors([][]model.FormValidationError{groups})
			}
			form.NotificationRules = *in.NotificationRules
		}

		if err := updateFormRow(ctx, env.Queries, form, nil); err != nil {
			return nil, err
		}
		return map[string]string{"id": form.ID.String()}, nil
	}, ToolOptions[updateFormInput, map[string]string]{
		Description: "Update a form's settings. Activation is not changed here: use forms.publish or forms.unpublish.",
		Schema: json.RawMessage(`{"type":"object","required":["form_id"],"properties":{
			"form_id":{"type":"string"},
			"title":{"type":"string","description":"1-50 characters"},
			"description":{"type":"string","description":"max 50 characters"},
			"send_response_email":{"type":"boolean"},
			"allow_anonymous_responses":{"type":"boolean"},
			"allow_multiple_responses":{"type":"boolean"},
			"submit_text":{"type":"string"},
			"cancel_text":{"type":"string"},
			"logo_url":{"type":"string"},
			"primary_color":{"type":"string"},
			"thank_you_message":{"type":"string","description":"max 500 characters"},
			"redirect_url":{"type":"string"},
			"max_responses":{"type":"integer","minimum":0,"maximum":1000000},
			"closes_at":{"type":"string","description":"RFC3339"},
			"clear_closes_at":{"type":"boolean"},
			"one_response_per_email":{"type":"boolean"},
			"allow_response_update":{"type":"boolean"},
			"notification_rules":{"type":"array","items":{"type":"object"}}
		}}`),
		ObjectType: repository.FormObjectType,
		Level:      repository.PermissionLevelUpdate,
		Risk:       RiskLowWrite,
		MCPTier:    MCPTierAct,
		Undo:       UndoNone,
		Summary:    func(out map[string]string) string { return "Updated form " + out["id"] },
	})
}

type updateFormBodyInput struct {
	FormID     string         `json:"form_id"`
	FormBody   model.FormBody `json:"form_body"`
	SubmitText *string        `json:"submit_text"`
	CancelText *string        `json:"cancel_text"`
}

func updateFormBodyTool() Tool {
	return NewQueriesTool("forms.update_body", func(ctx context.Context, env ToolEnv, in updateFormBodyInput) (map[string]string, error) {
		form, err := loadForm(ctx, env, in.FormID)
		if err != nil {
			return nil, err
		}
		if err := validateFormBody(in.FormBody); err != nil {
			return nil, err
		}
		if err := env.Queries.UpdateFormBody(ctx, repository.UpdateFormBodyParams{
			ID:          form.ID,
			WorkspaceID: form.WorkspaceID,
			FormBody:    in.FormBody,
			SubmitText:  in.SubmitText,
			CancelText:  in.CancelText,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": form.ID.String()}, nil
	}, ToolOptions[updateFormBodyInput, map[string]string]{
		Description: "Replace a form's fields (its element tree), optionally with new button labels.",
		Schema: json.RawMessage(`{"type":"object","required":["form_id","form_body"],"properties":{
			"form_id":{"type":"string"},
			"form_body":` + formBodySchema + `,
			"submit_text":{"type":"string"},
			"cancel_text":{"type":"string"}
		}}`),
		ObjectType: repository.FormObjectType,
		Level:      repository.PermissionLevelUpdate,
		Risk:       RiskLowWrite,
		MCPTier:    MCPTierAct,
		Undo:       UndoNone,
		Summary:    func(out map[string]string) string { return "Updated fields of form " + out["id"] },
	})
}

func unpublishFormTool() Tool {
	return NewQueriesTool("forms.unpublish", func(ctx context.Context, env ToolEnv, in publishFormInput) (map[string]string, error) {
		form, err := loadForm(ctx, env, in.FormID)
		if err != nil {
			return nil, err
		}
		inactive := false
		if err := updateFormRow(ctx, env.Queries, form, &inactive); err != nil {
			return nil, err
		}
		return map[string]string{"id": form.ID.String()}, nil
	}, ToolOptions[publishFormInput, map[string]string]{
		Description: "Unpublish (deactivate) a form so it stops accepting responses.",
		Schema:      json.RawMessage(`{"type":"object","required":["form_id"],"properties":{"form_id":{"type":"string"}}}`),
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Unpublished form " + out["id"] },
	})
}

type getFormResponseInput struct {
	FormID     string `json:"form_id"`
	ResponseID string `json:"response_id"`
}

func getFormResponseTool() Tool {
	return NewReadTool("forms.responses.get", "Get one response by id, including its notes and review status.",
		json.RawMessage(`{"type":"object","required":["form_id","response_id"],"properties":{"form_id":{"type":"string"},"response_id":{"type":"string"}}}`),
		repository.FormResponsesObjectType,
		func(response repository.FormResponseView) string { return "Response " + response.ID.String() },
		func(ctx context.Context, env ToolEnv, in getFormResponseInput) (repository.FormResponseView, error) {
			ref, err := resolveFormResponse(ctx, env, in.FormID, in.ResponseID)
			if err != nil {
				return repository.FormResponseView{}, err
			}
			return repository.GetFormResponseById(ctx, env.Queries, ref)
		})
}

type countFormResponsesInput struct {
	FormID string `json:"form_id"`
}

func countFormResponsesTool() Tool {
	return NewReadTool("forms.responses.count", "Count the responses submitted to a form.",
		json.RawMessage(`{"type":"object","required":["form_id"],"properties":{"form_id":{"type":"string"}}}`),
		repository.FormResponsesObjectType,
		func(count int64) string { return fmt.Sprintf("Form has %d responses.", count) },
		func(ctx context.Context, env ToolEnv, in countFormResponsesInput) (int64, error) {
			formID, err := parseUuidArg(in.FormID)
			if err != nil {
				return 0, err
			}
			if _, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
				return 0, err
			}
			return repository.GetFormResponsesCount(ctx, env.Queries, repository.GetFormResponsesCountParams{
				FormID: formID, WorkspaceID: env.Actor.WorkspaceID,
			})
		})
}

type updateFormResponseInput struct {
	FormID     string  `json:"form_id"`
	ResponseID string  `json:"response_id"`
	Status     *string `json:"status"`
	AssigneeID *string `json:"assignee_id"`
}

func updateFormResponseTool() Tool {
	return NewQueriesTool("forms.responses.update", func(ctx context.Context, env ToolEnv, in updateFormResponseInput) (map[string]string, error) {
		ref, err := resolveFormResponse(ctx, env, in.FormID, in.ResponseID)
		if err != nil {
			return nil, err
		}
		if in.Status == nil && in.AssigneeID == nil {
			return nil, fmt.Errorf("%w: nothing to update", ErrInvalidInput)
		}
		if in.Status != nil && *in.Status != "new" && *in.Status != "reviewed" && *in.Status != "archived" {
			return nil, fmt.Errorf("%w: status must be new, reviewed or archived", ErrInvalidInput)
		}
		if in.AssigneeID != nil && *in.AssigneeID != "" {
			assigneeID, err := parseUuidArg(*in.AssigneeID)
			if err != nil {
				return nil, err
			}
			member, err := env.Queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
				UserID: assigneeID, WorkspaceID: ref.WorkspaceID,
			})
			if err != nil {
				return nil, err
			}
			if !member {
				return nil, fmt.Errorf("%w: assignee is not a member of this workspace", ErrInvalidInput)
			}
		}
		updated, err := repository.UpdateFormResponseMetadata(ctx, env.Queries, ref, repository.UpdateFormResponseMetadataParams{
			Status:     in.Status,
			AssigneeID: in.AssigneeID,
		})
		if err != nil {
			return nil, err
		}
		if !updated {
			return nil, fmt.Errorf("%w: unknown response", ErrInvalidInput)
		}
		return map[string]string{"id": ref.ResponseID.String()}, nil
	}, ToolOptions[updateFormResponseInput, map[string]string]{
		Description: "Set a response's review status or assignee. An empty assignee_id unassigns it.",
		Schema: json.RawMessage(`{"type":"object","required":["form_id","response_id"],"properties":{
			"form_id":{"type":"string"},
			"response_id":{"type":"string"},
			"status":{"type":"string","enum":["new","reviewed","archived"]},
			"assignee_id":{"type":"string"}
		}}`),
		ObjectType: repository.FormResponsesObjectType,
		Level:      repository.PermissionLevelUpdate,
		Risk:       RiskLowWrite,
		MCPTier:    MCPTierAct,
		Undo:       UndoNone,
		Summary:    func(out map[string]string) string { return "Updated response " + out["id"] },
	})
}

func deleteFormResponseTool() Tool {
	return NewQueriesTool("forms.responses.delete", func(ctx context.Context, env ToolEnv, in getFormResponseInput) (map[string]string, error) {
		ref, err := resolveFormResponse(ctx, env, in.FormID, in.ResponseID)
		if err != nil {
			return nil, err
		}
		deleted, err := repository.DeleteFormResponse(ctx, env.Queries, ref)
		if err != nil {
			return nil, err
		}
		if !deleted {
			return nil, fmt.Errorf("%w: unknown response", ErrInvalidInput)
		}
		return map[string]string{"id": ref.ResponseID.String()}, nil
	}, ToolOptions[getFormResponseInput, map[string]string]{
		Description: "Delete one form response. Requires approval.",
		Schema:      json.RawMessage(`{"type":"object","required":["form_id","response_id"],"properties":{"form_id":{"type":"string"},"response_id":{"type":"string"}}}`),
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelDelete,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Deleted response " + out["id"] },
	})
}

type formResponseNoteInput struct {
	FormID     string `json:"form_id"`
	ResponseID string `json:"response_id"`
	Note       string `json:"note"`
}

func addFormResponseNoteTool() Tool {
	return NewQueriesTool("forms.responses.notes.add", func(ctx context.Context, env ToolEnv, in formResponseNoteInput) (map[string]string, error) {
		ref, err := resolveFormResponse(ctx, env, in.FormID, in.ResponseID)
		if err != nil {
			return nil, err
		}
		note := strings.TrimSpace(in.Note)
		if note == "" || len(note) > 2000 {
			return nil, ErrInvalidInput
		}
		noteID, err := shared.GenerateUuidV7()
		if err != nil {
			return nil, err
		}
		added, err := repository.AddFormResponseNote(ctx, env.Queries, ref, repository.FormResponseNote{
			ID:          noteID.String(),
			Body:        note,
			CreatedByID: env.Actor.UserID.String(),
			CreatedAt:   time.Now(),
		})
		if err != nil {
			return nil, err
		}
		if !added {
			return nil, fmt.Errorf("%w: unknown response", ErrInvalidInput)
		}
		return map[string]string{"id": noteID.String()}, nil
	}, ToolOptions[formResponseNoteInput, map[string]string]{
		Description: "Add a reviewer note to a form response.",
		Schema:      json.RawMessage(`{"type":"object","required":["form_id","response_id","note"],"properties":{"form_id":{"type":"string"},"response_id":{"type":"string"},"note":{"type":"string","description":"1-2000 characters"}}}`),
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Added note " + out["id"] },
	})
}

type deleteFormResponseNoteInput struct {
	FormID     string `json:"form_id"`
	ResponseID string `json:"response_id"`
	NoteID     string `json:"note_id"`
}

func deleteFormResponseNoteTool() Tool {
	return NewQueriesTool("forms.responses.notes.remove", func(ctx context.Context, env ToolEnv, in deleteFormResponseNoteInput) (map[string]string, error) {
		ref, err := resolveFormResponse(ctx, env, in.FormID, in.ResponseID)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(in.NoteID) == "" {
			return nil, ErrInvalidInput
		}
		removed, err := repository.DeleteFormResponseNote(ctx, env.Queries, ref, in.NoteID)
		if err != nil {
			return nil, err
		}
		if !removed {
			return nil, fmt.Errorf("%w: unknown note", ErrInvalidInput)
		}
		return map[string]string{"id": in.NoteID}, nil
	}, ToolOptions[deleteFormResponseNoteInput, map[string]string]{
		Description: "Remove a reviewer note from a form response.",
		Schema:      json.RawMessage(`{"type":"object","required":["form_id","response_id","note_id"],"properties":{"form_id":{"type":"string"},"response_id":{"type":"string"},"note_id":{"type":"string"}}}`),
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Removed note " + out["id"] },
	})
}

func deleteFormTool() Tool {
	return NewQueriesTool("forms.delete", func(ctx context.Context, env ToolEnv, in publishFormInput) (map[string]string, error) {
		formID, err := parseUuidArg(in.FormID)
		if err != nil {
			return nil, err
		}
		if _, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
			return nil, err
		}
		// same cascade as the HTTP delete: responses, their assets, drafts and view records
		if err := formservice.DeleteForm(ctx, env.Queries, env.Actor.WorkspaceID, formID, repository.DeleteFormResponsesByFormId); err != nil {
			return nil, err
		}
		return map[string]string{"id": formID.String()}, nil
	}, ToolOptions[publishFormInput, map[string]string]{
		Description: "Delete a form with its responses, drafts and analytics records. Requires approval.",
		Schema:      json.RawMessage(`{"type":"object","required":["form_id"],"properties":{"form_id":{"type":"string"}}}`),
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelDelete,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Deleted form " + out["id"] },
	})
}

// FormReadTools are the form reads beyond the original list/get/list-responses set.
func FormReadTools() []Tool {
	return []Tool{
		getFormResponseTool(),
		countFormResponsesTool(),
	}
}

// FormWriteTools are the form and response writes a human has in the app; every one
// goes through the same permission check and approval policy as other act tools.
func FormWriteTools() []Tool {
	return []Tool{
		createFormTool(),
		updateFormTool(),
		updateFormBodyTool(),
		unpublishFormTool(),
		deleteFormTool(),
		updateFormResponseTool(),
		deleteFormResponseTool(),
		addFormResponseNoteTool(),
		deleteFormResponseNoteTool(),
	}
}
