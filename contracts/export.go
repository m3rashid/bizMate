package contracts

type ExportField struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// ExportTableFields is the column list the export dialog requests before exporting a table.
type ExportTableFields struct {
	FileNameWithoutExt string        `json:"fileNameWithoutExt"`
	Fields             []ExportField `json:"fields"`
}

type ExportFormat string

const (
	ExportFormatExcel ExportFormat = "xlsx"
	ExportFormatCsv   ExportFormat = "csv"
)

type ExportTableReqBody struct {
	TableName  string       `json:"tableName" validate:"required"`
	Fields     []string     `json:"fields" validate:"required"`
	Format     ExportFormat `json:"format" validate:"required"`
	FormId     string       `json:"formId"`
	ResponseId string       `json:"responseId"`
}

type ExportTableFieldsReqBody struct {
	TableName string `json:"tableName" validate:"required"`
	FormId    string `json:"formId"`
}
