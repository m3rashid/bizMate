package workflows

import (
	"encoding/json"
	"net/http"
	"strings"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/shared"
)

func listTemplates(w http.ResponseWriter, r *http.Request) error {
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(templateContracts(workflow.Templates), i18n.ToLocalStringCtx(r.Context(), "Workflow templates fetched successfully")))
	return nil
}

func templateContracts(templates []workflow.Template) []contracts.WorkflowTemplate {
	out := make([]contracts.WorkflowTemplate, 0, len(templates))
	for _, template := range templates {
		out = append(out, contracts.WorkflowTemplate{
			ID:            template.ID,
			Name:          template.Name,
			Description:   template.Description,
			Category:      template.Category,
			TriggerType:   template.TriggerType,
			TriggerConfig: template.TriggerConfig,
			Conditions:    template.Conditions,
			Actions:       template.Actions,
		})
	}
	return out
}

func createFromTemplate(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	template, ok := workflow.GetTemplate(r.PathValue("templateId"))
	if !ok {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow template not found"))
	}

	reqBody := contracts.CreateFromTemplateReqBody{}
	_ = json.NewDecoder(r.Body).Decode(&reqBody)
	name := strings.TrimSpace(reqBody.Name)
	if name == "" {
		name = template.Name
	}

	if err := workflow.ValidateWorkflow(template.TriggerType, template.TriggerConfig, template.Conditions, template.Actions); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	conditions := template.Conditions
	if conditions.Match == "" {
		conditions.Match = "all"
	}
	if conditions.Groups == nil {
		conditions.Groups = []model.WorkflowConditionGroup{}
	}
	triggerConfig := template.TriggerConfig
	if triggerConfig == nil {
		triggerConfig = model.WorkflowTriggerConfig{}
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	created, err := httpx.QueriesFromContext(r.Context()).CreateWorkflow(r.Context(), repository.CreateWorkflowParams{
		ID:            id,
		WorkspaceID:   workspaceId,
		Name:          name,
		Description:   template.Description,
		Enabled:       false,
		TriggerType:   template.TriggerType,
		TriggerConfig: triggerConfig,
		Conditions:    conditions,
		Actions:       template.Actions,
		CreatedByID:   userId,
	})
	if err != nil {
		go jobs.LogError(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": created.ID.String(), "template_id": template.ID,
	})
	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(contracts.WorkflowFromModel(created), i18n.ToLocalStringCtx(r.Context(), "Workflow created from template")))
	return nil
}
