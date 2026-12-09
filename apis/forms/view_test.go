package forms

import "testing"

func TestFormViewerKeyDeduplicatesWithoutStoringTheIP(t *testing.T) {
	key := formViewerKey("secret", "203.0.113.7", "Mozilla/5.0")
	if key == "" || len(key) != 64 {
		t.Fatalf("viewer key = %q, want a hex sha256", key)
	}
	if key != formViewerKey("secret", "203.0.113.7", "Mozilla/5.0") {
		t.Fatal("the same viewer must map to the same key")
	}
	if key == formViewerKey("secret", "203.0.113.8", "Mozilla/5.0") {
		t.Fatal("different IPs must not share a key")
	}
	if key == formViewerKey("secret", "203.0.113.7", "curl/8") {
		t.Fatal("different user agents must not share a key")
	}
	if key == formViewerKey("other-secret", "203.0.113.7", "Mozilla/5.0") {
		t.Fatal("the key must depend on the server secret")
	}
}
