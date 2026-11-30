package export

import (
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
)

func safeCsvCell(value interface{}) string {
	text := fmt.Sprint(value)
	if _, ok := value.(string); !ok {
		return text
	}
	trimmed := strings.TrimLeft(text, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + text
	}
	return text
}

func gstCsvFileName(tableName string, ctx *fiber.Ctx) string {
	return getFileName(tableName, ctx) + ".csv"
}

func handleCsvExport(reqBody exportTableReqBodyType, allData []map[string]interface{}, ctx *fiber.Ctx) error {
	return handleCsvExportRows(reqBody, func(writeRow func(map[string]interface{}) error) error {
		for _, record := range allData {
			if err := writeRow(record); err != nil {
				return err
			}
		}
		return nil
	}, ctx)
}

func handleCsvExportRows(
	reqBody exportTableReqBodyType,
	visitRows func(func(map[string]interface{}) error) error,
	ctx *fiber.Ctx,
) error {
	csvFileName := gstCsvFileName(reqBody.TableName, ctx)
	if csvFileName == "" {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	ctx.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", csvFileName))
	ctx.Set("Content-Type", "text/csv")
	writer := csv.NewWriter(ctx)

	headersWritten := false
	writeHeaders := func() error {
		headers := make([]string, len(reqBody.Fields))
		for i, field := range reqBody.Fields {
			headers[i] = safeCsvCell(field)
		}
		headersWritten = true
		return writer.Write(headers)
	}

	if err := visitRows(func(record map[string]interface{}) error {
		if !headersWritten {
			if err := writeHeaders(); err != nil {
				return err
			}
		}
		data := []string{}
		for _, field := range reqBody.Fields {
			fieldData, ok := record[field]
			if !ok {
				fieldData = "-"
			}
			data = append(data, safeCsvCell(fieldData))
		}

		return writer.Write(data)
	}); err != nil {
		return err
	}
	if !headersWritten {
		if err := writeHeaders(); err != nil {
			return err
		}
	}

	writer.Flush()
	return writer.Error()
}
