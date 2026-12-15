package contracts

// ExportField is one exportable column: the JSON key and its display label.
type ExportField struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// ExportTableFields is the column list the export dialog requests before
// exporting a table.
type ExportTableFields struct {
	FileNameWithoutExt string        `json:"fileNameWithoutExt"`
	Fields             []ExportField `json:"fields"`
}

// ExportFormat is the file format of a table export.
type ExportFormat string

const (
	ExportFormatExcel ExportFormat = "xlsx"
	ExportFormatCsv   ExportFormat = "csv"
)

// ExportTableReqBody is the request to export one table.
type ExportTableReqBody struct {
	TableName  string       `json:"tableName" validate:"required"`
	Fields     []string     `json:"fields" validate:"required"`
	Format     ExportFormat `json:"format" validate:"required"`
	FormId     string       `json:"formId"`
	ResponseId string       `json:"responseId"`
}

// ExportTableFieldsReqBody asks which columns a table can export.
type ExportTableFieldsReqBody struct {
	TableName string `json:"tableName" validate:"required"`
	FormId    string `json:"formId"`
}
