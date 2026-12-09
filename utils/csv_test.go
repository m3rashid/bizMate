package utils

import "testing"

func TestSafeCsvCellNeutralizesSpreadsheetFormulas(t *testing.T) {
	for _, value := range []string{"=1+1", "+SUM(A1:A2)", "-cmd", "@SUM(A1)", " \t=1+1"} {
		if got := SafeCsvCell(value); got != "'"+value {
			t.Errorf("SafeCsvCell(%q) = %q, want apostrophe-prefixed value", value, got)
		}
	}
	if got := SafeCsvCell("-10"); got != "'-10" {
		t.Fatalf("string formula marker should be escaped, got %q", got)
	}
	if got := SafeCsvCell(10); got != "10" {
		t.Fatalf("numeric cells should remain numeric text, got %q", got)
	}
}
