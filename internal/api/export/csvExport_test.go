package export

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bizMate/internal/data/contracts"
)

func TestCsvExportEscapesHeadersAndStreamsRows(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	if err := handleCsvExportRows(contracts.ExportTableReqBody{
		TableName: "form_response_table",
		Fields:    []string{"=header", "answer"},
	}, func(writeRow func(map[string]interface{}) error) error {
		return writeRow(map[string]interface{}{"answer": "=2+2"})
	}, recorder, request, func() {}); err != nil {
		t.Fatal(err)
	}
	response := recorder.Result()
	defer response.Body.Close()
	rows, err := csv.NewReader(response.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0][0] != "'=header" || rows[1][1] != "'=2+2" {
		t.Fatalf("formula cells were not escaped: %#v", rows)
	}
	if strings.ToLower(response.Header.Get("Content-Type")) != "text/csv" {
		t.Fatalf("unexpected content type %q", response.Header.Get("Content-Type"))
	}
}
