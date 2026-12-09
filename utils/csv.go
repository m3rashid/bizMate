package utils

import (
	"fmt"
	"strings"
)

// SafeCsvCell neutralizes spreadsheet formulas: Excel and LibreOffice evaluate
// cells starting with =, +, - or @ (also after leading whitespace).
func SafeCsvCell(value interface{}) string {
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
