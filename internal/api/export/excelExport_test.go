package export

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/internal/data/contracts"

	"github.com/xuri/excelize/v2"
)

func TestExcelExportStreamsRows(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	if err := handleExcelExportRows(contracts.ExportTableReqBody{
		TableName: "form_response_table",
		Fields:    []string{"answer"},
	}, func(writeRow func(map[string]interface{}) error) error {
		return writeRow(map[string]interface{}{"answer": "first"})
	}, recorder, request, func() {}); err != nil {
		t.Fatal(err)
	}
	response := recorder.Result()
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("got status %d", response.StatusCode)
	}
	file, err := excelize.OpenReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if value, err := file.GetCellValue("Sheet1", "A2"); err != nil || value != "first" {
		t.Fatalf("streamed cell = %q, %v", value, err)
	}
}
