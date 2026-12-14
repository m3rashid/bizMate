package mcp

import "testing"

func TestSessionTokenRoundTrip(t *testing.T) {
	token := SignSession("secret", Capabilities{Elicitation: true})
	capabilities, ok := ParseSession("secret", token)
	if !ok || !capabilities.Elicitation {
		t.Fatalf("round trip = %+v, %v", capabilities, ok)
	}

	if _, ok := ParseSession("other", token); ok {
		t.Fatal("a token signed with another secret was accepted")
	}
	if _, ok := ParseSession("secret", token+"x"); ok {
		t.Fatal("a tampered token was accepted")
	}
	if _, ok := ParseSession("", token); ok {
		t.Fatal("an empty secret was accepted")
	}
}
