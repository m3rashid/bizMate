package repository

type JsonFieldType string

const (
	jsonString JsonFieldType = "string"
	jsonBool   JsonFieldType = "boolean"
	jsonDate   JsonFieldType = "date"
)

type DashboardIndexableJsonModel struct {
	Fields    map[string]JsonFieldType `json:"fields"`
	ModelName string                   `json:"modelName"`
}

var UserJsonModel = DashboardIndexableJsonModel{
	ModelName: USERS_MODEL_NAME,
	Fields: map[string]JsonFieldType{
		"id":          jsonString,
		"created_at":  jsonDate,
		"name":        jsonString,
		"email":       jsonString,
		"phone":       jsonString,
		"deactivated": jsonBool,
		"provider":    jsonString,
	},
}

var FormJsonModel = DashboardIndexableJsonModel{
	ModelName: FORMS_MODEL_NAME,
	Fields: map[string]JsonFieldType{
		"id":                        jsonString,
		"created_at":                jsonDate,
		"workspace_id":              jsonString,
		"created_by_id":             jsonString,
		"title":                     jsonString,
		"description":               jsonString,
		"form_body_id":              jsonString,
		"next_text":                 jsonString,
		"previous_text":             jsonString,
		"active":                    jsonBool,
		"send_response_email":       jsonBool,
		"allow_anonymous_responses": jsonBool,
		"allow_multiple_responses":  jsonBool,
	},
}
