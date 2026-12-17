package export

import (
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/google/uuid"
)

type exportableTable struct {
	name       string
	objectType repository.ObjectType
	schema     map[string]repository.JsonFieldType
	fetch      func(r *http.Request, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID) ([]map[string]interface{}, error)
	stream     func(r *http.Request, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID, writeRow func(map[string]interface{}) error) error
	fields     func(r *http.Request, reqBody contracts.ExportTableFieldsReqBody, workspaceId uuid.UUID) ([]contracts.ExportField, error)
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return nil, httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formUid, WorkspaceID: workspaceId})
	if err != nil {
		return nil, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "form not found"))
	}

	fields := []contracts.ExportField{}
	for _, name := range exportMetadataFields {
		fields = append(fields, contracts.ExportField{Name: name, Label: i18n.ToLocalStringCtx(r.Context(), shared.CamelCaseToSentenceCase(name))})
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
