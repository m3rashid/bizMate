package export

import (
	"bizMate/contracts"
	"encoding/csv"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestCsvExportEscapesHeadersAndStreamsRows(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(ctx *fiber.Ctx) error {
		return handleCsvExportRows(contracts.ExportTableReqBody{
			TableName: "form_response_table",
			Fields:    []string{"=header", "answer"},
		}, func(writeRow func(map[string]interface{}) error) error {
			return writeRow(map[string]interface{}{"answer": "=2+2"})
		}, ctx, func() {})
	})
	response, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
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
