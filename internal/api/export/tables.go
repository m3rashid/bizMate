package export

import (
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
)

type exportableTable struct {
	objectType repository.ObjectType
	fetch      func(r *http.Request, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID) ([]map[string]interface{}, error)
	stream     func(r *http.Request, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID, writeRow func(map[string]interface{}) error) error
	fields     func(r *http.Request, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error)
}

var exportableTables = map[string]exportableTable{
	"form_response_table": {
		objectType: repository.FormResponsesObjectType,
		stream:     streamFormResponseRows,
		fields:     formResponseFields,
	},
	"user_table": {
		objectType: repository.UserObjectType,
		fetch:      fetchUserRows,
		fields:     jsonModelFields(repository.UserJsonModel.Fields),
	},
	"forms_table": {
		objectType: repository.FormObjectType,
		fetch:      fetchFormRows,
		fields:     jsonModelFields(repository.FormJsonModel.Fields),
	},
}

// jsonModelFields lists a table's exportable columns from its json model schema.
func jsonModelFields(schema map[string]repository.JsonFieldType) func(r *http.Request, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error) {
	return func(r *http.Request, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error) {
		fields := []contracts.ExportField{}
		for key := range schema {
			fields = append(fields, contracts.ExportField{Name: key, Label: i18n.ToLocalStringCtx(r.Context(), shared.CamelCaseToSentenceCase(key))})
		}
		return fields, nil
	}
}

// formResponseFields lists the metadata columns plus one column per form question.
func formResponseFields(r *http.Request, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error) {
	formUid, err := shared.StringToUuid(reqBody.FormId)
	if err != nil || formUid == uuid.Nil {
		return nil, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "formId is required for this export"))
	}

	queries := httpx.QueriesFromContext(r.Context())

	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formUid, WorkspaceID: workspaceId})
	if err != nil {
		return nil, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "form not found"))
	}

	fields := []contracts.ExportField{}
	for _, name := range exportMetadataFields {
		fields = append(fields, contracts.ExportField{Name: name, Label: i18n.ToLocalStringCtx(r.Context(), shared.CamelCaseToSentenceCase(name))})
	}

	seen := map[string]bool{}
	var walk func(elements model.FormBody)
	walk = func(elements model.FormBody) {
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
