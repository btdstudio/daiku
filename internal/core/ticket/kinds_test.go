package ticket

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func TestOrderCycleKind(t *testing.T) {
	a := &Ticket{ID: "S-0001", DependsOn: []string{"S-0002"}}
	b := &Ticket{ID: "S-0002", DependsOn: []string{"S-0001"}}
	_, err := Order([]*Ticket{a, b})
	if k, ok := errs.KindOf(err); !ok || k != "TicketOrder" {
		t.Errorf("kind = %q, %v", k, ok)
	}
	if err.Error() != "dependency cycle among S-0001, S-0002" {
		t.Errorf("text = %q", err)
	}
}

func TestLoadDirIoKind(t *testing.T) {
	dir := t.TempDir()
	// A directory named like a ticket file can't be read as one.
	if err := os.Mkdir(filepath.Join(dir, "x.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDir(dir); err != nil {
		t.Fatalf("a directory is skipped: %v", err)
	}
	if runtime.GOOS == "windows" {
		// Windows reports a file read as a folder as not found, which LoadDir
		// treats as no tickets.
		return
	}
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := LoadDir(file)
	if k, ok := errs.KindOf(err); !ok || k != "Io" {
		t.Errorf("kind = %q, %v (%v)", k, ok, err)
	}
}
