package export

import (
	"encoding/csv"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestSafeCsvCellNeutralizesSpreadsheetFormulas(t *testing.T) {
	for _, value := range []string{"=1+1", "+SUM(A1:A2)", "-cmd", "@SUM(A1)", " \t=1+1"} {
		if got := safeCsvCell(value); got != "'"+value {
			t.Errorf("safeCsvCell(%q) = %q, want apostrophe-prefixed value", value, got)
		}
	}
	if got := safeCsvCell("-10"); got != "'-10" {
		t.Fatalf("string formula marker should be escaped, got %q", got)
	}
	if got := safeCsvCell(10); got != "10" {
		t.Fatalf("numeric cells should remain numeric text, got %q", got)
	}
}

func TestCsvExportEscapesHeadersAndStreamsRows(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(ctx *fiber.Ctx) error {
		return handleCsvExportRows(exportTableReqBodyType{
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
