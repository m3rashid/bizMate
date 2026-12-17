package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"

	"bizMate/internal/data/contracts"
	"bizMate/internal/platform/httpx"
)

func gstCsvFileName(tableName string, r *http.Request) string {
	return getFileName(tableName, r) + ".csv"
}

func handleCsvExport(reqBody contracts.ExportTableReqBody, allData []map[string]interface{}, w http.ResponseWriter, r *http.Request, releaseGlobal func()) error {
	return handleCsvExportRows(reqBody, func(writeRow func(map[string]interface{}) error) error {
		for _, record := range allData {
			if err := writeRow(record); err != nil {
				return err
			}
		}
		return nil
	}, w, r, releaseGlobal)
}

func handleCsvExportRows(
	reqBody contracts.ExportTableReqBody,
	visitRows func(func(map[string]interface{}) error) error,
	w http.ResponseWriter,
	r *http.Request,
	releaseGlobal func(),
) error {
	csvFileName := gstCsvFileName(reqBody.TableName, r)
	if csvFileName == "" {
		return httpx.NewError(http.StatusInternalServerError)
	}

	// spool to disk: a mid-stream DB error must not truncate the attachment; shortcut: a crash leaks the temp file.
	spool, err := os.CreateTemp("", "bizmate-export-*.csv")
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer os.Remove(spool.Name())
	defer spool.Close()

	writer := csv.NewWriter(spool)

	headersWritten := false
	writeHeaders := func() error {
		headers := make([]string, len(reqBody.Fields))
		for i, field := range reqBody.Fields {
			headers[i] = httpx.SafeCsvCell(field)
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
			data = append(data, httpx.SafeCsvCell(fieldData))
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
		return httpx.NewError(http.StatusInternalServerError)
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", csvFileName))
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", size))
	// the file is complete: give back the global slot before the copy, which a slow client can drag out
	releaseGlobal()
	_, err = io.Copy(w, spool)
	return err
}
