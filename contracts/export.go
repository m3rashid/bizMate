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
