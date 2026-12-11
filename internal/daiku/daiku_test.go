package daiku

import (
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env/envtest"
)

func TestOpenDoesNoIO(t *testing.T) {
	e, p := envtest.New(t)
	for _, root := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		w := Open(root, e)
		if w.Root() != root {
			t.Errorf("Root = %q", w.Root())
		}
		if !w.Env().Now().Equal(envtest.Now) {
			t.Error("Env().Now")
		}
	}
	if len(p.Calls) != 0 {
		t.Errorf("Open ran commands: %+v", p.Calls)
	}
}
