package model

import "testing"

func TestNormalizeProjectStatusAndName(t *testing.T) {
	if status, ok := NormalizeProjectStatus(""); !ok || status != "active" {
		t.Fatalf("empty status = %q, %v; want active", status, ok)
	}
	if _, ok := NormalizeProjectStatus("running"); ok {
		t.Fatal("unknown status must be rejected")
	}
	if name, ok := NormalizeProjectName("  Website  "); !ok || name != "Website" {
		t.Fatalf("name = %q, %v", name, ok)
	}
	if _, ok := NormalizeProjectName("   "); ok {
		t.Fatal("blank name must be rejected")
	}
}
