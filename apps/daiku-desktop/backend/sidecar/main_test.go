package sidecar

import (
	"fmt"
	"os"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/internal/testws"
)

func TestMain(m *testing.M) {
	if err := testws.Setup(); err != nil {
		fmt.Fprintln(os.Stderr, "sidecar tests:", err)
		os.Exit(1)
	}
	code := m.Run()
	testws.Cleanup()
	os.Exit(code)
}
