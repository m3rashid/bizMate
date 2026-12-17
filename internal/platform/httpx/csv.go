package httpx

import (
	"fmt"
	"strings"
)

// SafeCsvCell neutralizes spreadsheet formulas: Excel evaluates cells starting with =, +, - or @ (even after whitespace).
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
