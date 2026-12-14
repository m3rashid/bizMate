package migrations

import "testing"

func TestEmbeddedMigrationsArePresent(t *testing.T) {
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no migrations embedded")
	}
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatalf("unexpected directory %q in the migrations FS", entry.Name())
		}
	}
}
