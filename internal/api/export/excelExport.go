package export

import (
	"bytes"
	"fmt"
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/platform/httpx"

	"github.com/xuri/excelize/v2"
)

func getExcelFileName(tableName string, r *http.Request) string {
	return getFileName(tableName, r) + ".xlsx"
}

var cells = []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z"}

func getCell(n int) string {
	if n < 26 {
		return cells[n]
	}

	folds := n % 26
	return getCell(n/26-1) + cells[folds]
}

func handleExcelExport(reqBody contracts.ExportTableReqBody, allData []map[string]interface{}, w http.ResponseWriter, r *http.Request, releaseGlobal func()) error {
	excelFileName := getExcelFileName(reqBody.TableName, r)
	if excelFileName == "" {
		return httpx.NewError(http.StatusInternalServerError)
	}

	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			fmt.Println(err)
		}
	}()

	const sheet1 = "Sheet1"
	index, err := f.NewSheet(sheet1)
	if err != nil {
		return err
	}
	f.SetActiveSheet(index)

	for i, field := range reqBody.Fields {
		f.SetCellValue(sheet1, fmt.Sprintf("%s%d", getCell(i), 1), field)
	}

	for i, record := range allData {
		for j, field := range reqBody.Fields {
			fieldData, ok := record[field]
			if !ok {
				fieldData = "-"
			}
			f.SetCellValue(sheet1, fmt.Sprintf("%s%d", getCell(j), i+2), fieldData)
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return err
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", excelFileName))
	w.Header().Set("File-Name", excelFileName)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))
	// the workbook is complete: free the global generation slot before writing it to a possibly slow client
	releaseGlobal()
	if _, err := buf.WriteTo(w); err != nil {
		return err
	}

	return nil
}

func handleExcelExportRows(
	reqBody contracts.ExportTableReqBody,
	visitRows func(func(map[string]interface{}) error) error,
	w http.ResponseWriter,
	r *http.Request,
	releaseGlobal func(),
) error {
	excelFileName := getExcelFileName(reqBody.TableName, r)
	if excelFileName == "" {
		return httpx.NewError(http.StatusInternalServerError)
	}

	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			fmt.Println(err)
		}
	}()

	const sheet = "Sheet1"
	index, err := f.NewSheet(sheet)
	if err != nil {
		return err
	}
	f.SetActiveSheet(index)
	stream, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}

	headers := make([]interface{}, len(reqBody.Fields))
	for i, field := range reqBody.Fields {
		headers[i] = field
	}
	if err := stream.SetRow("A1", headers); err != nil {
		return err
	}

	rowNumber := 2
	if err := visitRows(func(record map[string]interface{}) error {
		row := make([]interface{}, len(reqBody.Fields))
		for i, field := range reqBody.Fields {
			value, ok := record[field]
			if !ok {
				value = "-"
			}
			row[i] = value
		}
		if err := stream.SetRow(fmt.Sprintf("A%d", rowNumber), row); err != nil {
			return err
		}
		rowNumber++
		return nil
	}); err != nil {
		return err
	}
	if err := stream.Flush(); err != nil {
		return err
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", excelFileName))
	w.Header().Set("File-Name", excelFileName)
	// rows are generated: free the global generation slot before f.Write streams the workbook to a possibly slow client
	releaseGlobal()
	return f.Write(w)
}
