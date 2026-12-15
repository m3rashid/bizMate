package export

import (
	"bizMate/contracts"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"
)

func TestExcelExportStreamsRows(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(ctx *fiber.Ctx) error {
		return handleExcelExportRows(contracts.ExportTableReqBody{
			TableName: "form_response_table",
			Fields:    []string{"answer"},
		}, func(writeRow func(map[string]interface{}) error) error {
			return writeRow(map[string]interface{}{"answer": "first"})
		}, ctx, func() {})
	})
	response, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != fiber.StatusOK {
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
