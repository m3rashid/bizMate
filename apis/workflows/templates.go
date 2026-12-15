package workflows

import (
	"encoding/json"
	"net/http"
	"strings"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
)

func listTemplates(w http.ResponseWriter, r *http.Request) error {
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(templateContracts(workflow.Templates), i18n.ToLocalStringCtx(r.Context(), "Workflow templates fetched successfully")))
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
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	template, ok := workflow.GetTemplate(r.PathValue("templateId"))
	if !ok {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow template not found"))
	}

	reqBody := contracts.CreateFromTemplateReqBody{}
	_ = json.NewDecoder(r.Body).Decode(&reqBody)
	name := strings.TrimSpace(reqBody.Name)
	if name == "" {
		name = template.Name
	}

	if err := workflow.ValidateWorkflow(template.TriggerType, template.TriggerConfig, template.Conditions, template.Actions); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	conditions := template.Conditions
	if conditions.Match == "" {
		conditions.Match = "all"
	}
	if conditions.Groups == nil {
		conditions.Groups = []repository.WorkflowConditionGroup{}
	}
	triggerConfig := template.TriggerConfig
	if triggerConfig == nil {
		triggerConfig = repository.WorkflowTriggerConfig{}
	}
	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	created, err := repository.New(pgConn).CreateWorkflow(r.Context(), repository.CreateWorkflowParams{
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
		go utils.LogError(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": created.ID.String(), "template_id": template.ID,
	})
	utils.SendJSON(w, http.StatusCreated, utils.SendResponse(contracts.WorkflowFromModel(created), i18n.ToLocalStringCtx(r.Context(), "Workflow created from template")))
	return nil
}
