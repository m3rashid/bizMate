package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"

	"bizMate/contracts"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func gstCsvFileName(tableName string, ctx *fiber.Ctx) string {
	return getFileName(tableName, ctx) + ".csv"
}

func handleCsvExport(reqBody contracts.ExportTableReqBody, allData []map[string]interface{}, ctx *fiber.Ctx, releaseGlobal func()) error {
	return handleCsvExportRows(reqBody, func(writeRow func(map[string]interface{}) error) error {
		for _, record := range allData {
			if err := writeRow(record); err != nil {
				return err
			}
		}
		return nil
	}, ctx, releaseGlobal)
}

func handleCsvExportRows(
	reqBody contracts.ExportTableReqBody,
	visitRows func(func(map[string]interface{}) error) error,
	ctx *fiber.Ctx,
	releaseGlobal func(),
) error {
	csvFileName := gstCsvFileName(reqBody.TableName, ctx)
	if csvFileName == "" {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// spool to disk first: a mid-stream DB error would otherwise append the
	// error JSON after a partial attachment and deliver a silently truncated
	// file. Only a complete file is ever sent, with a real Content-Length.
	// shortcut: a crashed process leaks the temp file to the OS cleaner
	spool, err := os.CreateTemp("", "bizmate-export-*.csv")
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer os.Remove(spool.Name())
	defer spool.Close()

	writer := csv.NewWriter(spool)

	headersWritten := false
	writeHeaders := func() error {
		headers := make([]string, len(reqBody.Fields))
		for i, field := range reqBody.Fields {
			headers[i] = utils.SafeCsvCell(field)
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
			data = append(data, utils.SafeCsvCell(fieldData))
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
	if err := writer.Error(); err != nil {
		return err // nothing reached the client yet: clean error, no partial file
	}

	size, err := spool.Seek(0, io.SeekEnd)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	ctx.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", csvFileName))
	ctx.Set("Content-Type", "text/csv")
	ctx.Set("Content-Length", fmt.Sprintf("%d", size))
	// the file is complete: give back the global generation slot before the
	// copy, which a slow client can drag out for the whole write timeout
	releaseGlobal()
	_, err = io.Copy(ctx, spool)
	return err
}
