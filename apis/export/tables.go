package export

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type exportableTable struct {
	name       string
	objectType repository.ObjectType
	schema     map[string]repository.JsonFieldType
	fetch      func(ctx *fiber.Ctx, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID) ([]map[string]interface{}, error)
	stream     func(ctx *fiber.Ctx, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID, writeRow func(map[string]interface{}) error) error
	fields     func(ctx *fiber.Ctx, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error)
}

var exportableTables = map[string]exportableTable{
	"form_response_table": {
		name:       repository.FORM_RESPONSES_COLLECTION_NAME,
		objectType: repository.FormResponsesObjectType,
		stream:     streamFormResponseRows,
		fields:     formResponseFields,
	},
	"user_table": {
		name:       repository.USERS_MODEL_NAME,
		objectType: repository.UserObjectType,
		schema:     repository.UserJsonModel.Fields,
		fetch:      fetchUserRows,
		fields:     jsonModelFields(repository.UserJsonModel.Fields),
	},
	"forms_table": {
		name:       repository.FORMS_MODEL_NAME,
		objectType: repository.FormObjectType,
		schema:     repository.FormJsonModel.Fields,
		fetch:      fetchFormRows,
		fields:     jsonModelFields(repository.FormJsonModel.Fields),
	},
}

// jsonModelFields lists a table's exportable columns from its json model schema.
func jsonModelFields(schema map[string]repository.JsonFieldType) func(ctx *fiber.Ctx, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error) {
	return func(ctx *fiber.Ctx, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error) {
		fields := []contracts.ExportField{}
		for key := range schema {
			fields = append(fields, contracts.ExportField{Name: key, Label: i18n.ToLocalString(ctx, utils.CamelCaseToSentenceCase(key))})
		}
		return fields, nil
	}
}

// formResponseFields lists the metadata columns plus one column per form question.
func formResponseFields(ctx *fiber.Ctx, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error) {
	formUid, err := utils.StringToUuid(reqBody.FormId)
	if err != nil || formUid == uuid.Nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "formId is required for this export"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	form, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: formUid, WorkspaceID: workspaceId})
	if err != nil {
		return nil, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "form not found"))
	}

	fields := []contracts.ExportField{}
	for _, name := range exportMetadataFields {
		fields = append(fields, contracts.ExportField{Name: name, Label: i18n.ToLocalString(ctx, utils.CamelCaseToSentenceCase(name))})
	}

	seen := map[string]bool{}
	var walk func(elements repository.FormBody)
	walk = func(elements repository.FormBody) {
		for _, element := range elements {
			name, hasName := element.Props["name"].(string)
			label, hasLabel := element.Props["label"].(string)
			if hasName && hasLabel && name != "" && !seen[name] {
				seen[name] = true
				fields = append(fields, contracts.ExportField{Name: name, Label: label})
			}
			if len(element.Children) > 0 {
				walk(element.Children)
			}
		}
	}
	walk(form.FormBody)
	return fields, nil
}
