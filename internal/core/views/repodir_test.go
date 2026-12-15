package views

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
)

func repoDirWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", `{"vcs":"none"}`)
	put(t, root, "plan/specs/1-a/.keep", "")
	put(t, root, "STATE.json", `{"schema":1,"changes":{`+
		`"1-a":{"loop":"plan","phase":"intake","status":"draft","gates":{},"sources":[],"repos":["a","b"]},`+
		`"2-none":{"loop":"plan","phase":"intake","status":"draft","gates":{},"sources":[]},`+
		`"S-0001":{"loop":"build","phase":"ticket","status":"draft","gates":{},"sources":[],"repos":["daiku"]}}}`)
	put(t, root, "REPOS.json", `{"repos":{"daiku":{"remote":"r","defaultBranch":"main"},"a":{"remote":"r","defaultBranch":"main"},"nopath":{"remote":"r","defaultBranch":"main"},"home":{"remote":"r","defaultBranch":"main"}}}`)
	put(t, root, ".daiku/paths.json", `{"daiku":"/x/daiku","a":"/x/a","home":"~/code/home"}`)
	return root
}

func treeHash(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// Folder times and sizes aren't stable on Windows; files carry the check.
			fmt.Fprintf(h, "%s/\n", p)
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s|%v|%d\n", p, info.ModTime().UnixNano(), info.Size())
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		h.Write(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestChangeRepo(t *testing.T) {
	root := repoDirWorkspace(t)
	for _, c := range []struct{ name, want string }{
		{"S-0001", "daiku"}, {"1-a", "a"}, {"2-none", ""},
	} {
		got, err := ChangeRepo(root, c.name)
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, got, err, c.want)
		}
	}
	_, err := ChangeRepo(root, "9-nope")
	if k, _ := errs.KindOf(err); k != "UnknownChange" {
		t.Errorf("kind = %q (%v)", k, err)
	}
}

func TestRepoPath(t *testing.T) {
	root := repoDirWorkspace(t)
	e := env.Env{Dirs: env.Dirs{Home: filepath.Join(t.TempDir(), "h")}}
	got, err := RepoPath(root, e, "a")
	if err != nil || got != "/x/a" {
		t.Errorf("registered: %q %v", got, err)
	}
	got, err = RepoPath(root, e, "home")
	if want := filepath.Join(e.Dirs.Home, "code", "home"); err != nil || got != want {
		t.Errorf("home: %q %v, want %q", got, err, want)
	}
	for _, name := range []string{"nopath", "unknown"} {
		_, err = RepoPath(root, e, name)
		if k, _ := errs.KindOf(err); k != "RepoNoPath" {
			t.Errorf("%s: kind = %q (%v)", name, k, err)
		}
	}
}

func TestRepoLookupsWriteNothing(t *testing.T) {
	root := repoDirWorkspace(t)
	before := treeHash(t, root)
	_, _ = ChangeRepo(root, "1-a")
	_, _ = ChangeRepo(root, "9-nope")
	_, _ = RepoPath(root, env.Env{}, "a")
	_, _ = RepoPath(root, env.Env{}, "unknown")
	if after := treeHash(t, root); after != before {
		t.Error("workspace changed")
	}
}
