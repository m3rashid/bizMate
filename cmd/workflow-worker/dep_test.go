package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The worker must not depend on the HTTP layer: workflow code never imports apis/*; shared logic lives in services/*.
func TestWorkerHasNoAPIDependency(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, dep := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(dep, "bizMate/internal/api/") {
			t.Errorf("worker depends on %s; move the shared logic to services/", dep)
		}
	}
}
