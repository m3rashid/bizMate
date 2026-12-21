package agents

import (
	"context"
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
	responseID, err := shared.StringToUuid(strings.TrimSpace(responseIDRaw))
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

// mapFormWriteError keeps the tool surface stable while the service reports typed problems.
func mapFormWriteError(err error) error {
	var bodyErr *formservice.FormBodyError
	var rulesErr *formservice.NotificationRulesError
	switch {
	case errors.Is(err, formservice.ErrFormNotFound),
		errors.Is(err, formservice.ErrInvalidFormTitle),
		errors.Is(err, formservice.ErrInvalidFormField):
		return ErrInvalidInput
	case errors.As(err, &bodyErr):
		return invalidFormErrors(bodyErr.Groups)
	case errors.As(err, &rulesErr):
		return invalidFormErrors([][]model.FormValidationError{rulesErr.Errors})
	}
	return err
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

type createFormInput struct {
	Title                   string         `json:"title" desc:"5-50 characters"`
	Description             string         `json:"description" desc:"max 50 characters" optional:"true"`
	FormBody                model.FormBody `json:"form_body" required:"true"`
	SendResponseEmail       *bool          `json:"send_response_email"`
	AllowAnonymousResponses *bool          `json:"allow_anonymous_responses"`
	AllowMultipleResponses  *bool          `json:"allow_multiple_responses"`
	SubmitText              string         `json:"submit_text" optional:"true"`
	CancelText              string         `json:"cancel_text" optional:"true"`
	LogoUrl                 string         `json:"logo_url" optional:"true"`
	PrimaryColor            string         `json:"primary_color" optional:"true"`
	ThankYouMessage         string         `json:"thank_you_message" optional:"true"`
	RedirectUrl             string         `json:"redirect_url" optional:"true"`
	MaxResponses            int32          `json:"max_responses" min:"0" max:"1000000" optional:"true"`
	ClosesAt                string         `json:"closes_at" desc:"RFC3339" optional:"true"`
	OneResponsePerEmail     bool           `json:"one_response_per_email" optional:"true"`
	AllowResponseUpdate     bool           `json:"allow_response_update" optional:"true"`
}

func createFormTool() Tool {
	return NewQueriesTool("forms.create", func(ctx context.Context, env ToolEnv, in createFormInput) (map[string]string, error) {
		closesAt, err := parseOptionalTime(in.ClosesAt)
		if err != nil {
			return nil, err
		}

		inactive := false
		id, err := formservice.CreateForm(ctx, env.Queries, env.Actor, formservice.CreateInput{
			ID:                      env.ObjectID,
			Title:                   in.Title,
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
		})
		if err != nil {
			return nil, mapFormWriteError(err)
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[createFormInput, map[string]string]{
		Description: "Create a form with its fields. The form starts inactive; use forms.publish to make it live. The change is proposed and needs approval unless the agent may act within scope.",
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelCreate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		// shortcut: no undo for form writes until the task-only undo machinery is generalized, add it when form undo matters
		Undo:    UndoNone,
		Summary: func(out map[string]string) string { return "Created form " + out["id"] },
		Link:    func(_ createFormInput, out map[string]string) string { return "/forms/" + out["id"] + "/designer" },
	})
}

type updateFormInput struct {
	FormID                  string                          `json:"form_id"`
	Title                   *string                         `json:"title" desc:"5-50 characters"`
	Description             *string                         `json:"description" desc:"max 50 characters"`
	SendResponseEmail       *bool                           `json:"send_response_email"`
	AllowAnonymousResponses *bool                           `json:"allow_anonymous_responses"`
	AllowMultipleResponses  *bool                           `json:"allow_multiple_responses"`
	SubmitText              *string                         `json:"submit_text"`
	CancelText              *string                         `json:"cancel_text"`
	LogoUrl                 *string                         `json:"logo_url"`
	PrimaryColor            *string                         `json:"primary_color"`
	ThankYouMessage         *string                         `json:"thank_you_message" desc:"max 500 characters"`
	RedirectUrl             *string                         `json:"redirect_url"`
	MaxResponses            *int32                          `json:"max_responses" min:"0" max:"1000000"`
	ClosesAt                *time.Time                      `json:"closes_at" desc:"RFC3339"`
	ClearClosesAt           bool                            `json:"clear_closes_at" optional:"true"`
	OneResponsePerEmail     *bool                           `json:"one_response_per_email"`
	AllowResponseUpdate     *bool                           `json:"allow_response_update"`
	NotificationRules       *model.FormNotificationRuleList `json:"notification_rules"`
}

func updateFormTool() Tool {
	return NewQueriesTool("forms.update", func(ctx context.Context, env ToolEnv, in updateFormInput) (map[string]string, error) {
		formID, err := parseUuidArg(in.FormID)
		if err != nil {
			return nil, err
		}
		input := formservice.UpdateInput{
			ID:                      formID,
			Title:                   in.Title,
			Description:             in.Description,
			SendResponseEmail:       in.SendResponseEmail,
			AllowAnonymousResponses: in.AllowAnonymousResponses,
			AllowMultipleResponses:  in.AllowMultipleResponses,
			LogoUrl:                 in.LogoUrl,
			PrimaryColor:            in.PrimaryColor,
			ThankYouMessage:         in.ThankYouMessage,
			RedirectUrl:             in.RedirectUrl,
			MaxResponses:            in.MaxResponses,
			OneResponsePerEmail:     in.OneResponsePerEmail,
			AllowResponseUpdate:     in.AllowResponseUpdate,
			NotificationRules:       in.NotificationRules,
		}
		if in.SubmitText != nil {
			input.SubmitText = optionalString(*in.SubmitText)
		}
		if in.CancelText != nil {
			input.CancelText = optionalString(*in.CancelText)
		}
		if in.ClosesAt != nil {
			input.ClosesAt = &pgtype.Timestamptz{Time: *in.ClosesAt, Valid: true}
		} else if in.ClearClosesAt {
			input.ClosesAt = &pgtype.Timestamptz{}
		}
		if _, err := formservice.UpdateForm(ctx, env.Queries, env.Actor, input); err != nil {
			return nil, mapFormWriteError(err)
		}
		return map[string]string{"id": formID.String()}, nil
	}, ToolOptions[updateFormInput, map[string]string]{
		Description: "Update a form's settings. Activation is not changed here: use forms.publish or forms.unpublish.",
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Updated form " + out["id"] },
		Link:        func(_ updateFormInput, out map[string]string) string { return "/forms/" + out["id"] + "/designer" },
	})
}

type updateFormBodyInput struct {
	FormID     string         `json:"form_id"`
	FormBody   model.FormBody `json:"form_body" required:"true"`
	SubmitText *string        `json:"submit_text"`
	CancelText *string        `json:"cancel_text"`
}

func updateFormBodyTool() Tool {
	return NewQueriesTool("forms.update_body", func(ctx context.Context, env ToolEnv, in updateFormBodyInput) (map[string]string, error) {
		formID, err := parseUuidArg(in.FormID)
		if err != nil {
			return nil, err
		}
		if err := formservice.UpdateFormBody(ctx, env.Queries, env.Actor, formID, in.FormBody, in.SubmitText, in.CancelText); err != nil {
			return nil, mapFormWriteError(err)
		}
		return map[string]string{"id": formID.String()}, nil
	}, ToolOptions[updateFormBodyInput, map[string]string]{
		Description: "Replace a form's fields (its element tree), optionally with new button labels.",
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Updated fields of form " + out["id"] },
		Link:        func(_ updateFormBodyInput, out map[string]string) string { return "/forms/" + out["id"] + "/designer" },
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
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Unpublished form " + out["id"] },
		Link:        func(_ publishFormInput, out map[string]string) string { return "/forms/" + out["id"] + "/designer" },
	})
}

type getFormResponseInput struct {
	FormID     string `json:"form_id"`
	ResponseID string `json:"response_id"`
}

func getFormResponseTool() Tool {
	return NewReadTool("forms.responses.get", "Get one response by id, including its notes and review status.",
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
	Status     *string `json:"status" enum:"new|reviewed|archived"`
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
		if in.Status != nil {
			normalized, ok := formdomain.NormalizeResponseStatus(*in.Status)
			if !ok {
				return nil, fmt.Errorf("%w: status must be new, reviewed or archived", ErrInvalidInput)
			}
			in.Status = &normalized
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
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Updated response " + out["id"] },
		Link: func(in updateFormResponseInput, _ map[string]string) string {
			return "/forms/" + in.FormID + "/responses"
		},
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
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelDelete,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Deleted response " + out["id"] },
		Link:        func(in getFormResponseInput, _ map[string]string) string { return "/forms/" + in.FormID + "/responses" },
	})
}

type formResponseNoteInput struct {
	FormID     string `json:"form_id"`
	ResponseID string `json:"response_id"`
	Note       string `json:"note" desc:"1-2000 characters"`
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
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Added note " + out["id"] },
		Link: func(in formResponseNoteInput, _ map[string]string) string {
			return "/forms/" + in.FormID + "/responses"
		},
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
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Removed note " + out["id"] },
		Link: func(in deleteFormResponseNoteInput, _ map[string]string) string {
			return "/forms/" + in.FormID + "/responses"
		},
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
