package permissions

import (
	"os"
	"testing"

	"bizMate/infra/test/harness"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}
