package repos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
)

func wantKind(t *testing.T, err error, want string) {
	t.Helper()
	if k, ok := errs.KindOf(err); !ok || k != want {
		t.Errorf("kind = %q, %v (err %v), want %q", k, ok, err, want)
	}
}

func TestRegistryFileKinds(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "REPOS.json"), []byte(`{nope`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root, "daiku")
	wantKind(t, err, "StateParse")
	if err := os.WriteFile(filepath.Join(root, "REPOS.json"), []byte(`{"repos":{"../outside":{"remote":"x"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, "daiku")
	wantKind(t, err, "InvalidRepoName")
	os.Remove(filepath.Join(root, "REPOS.json"))
	if err := os.Mkdir(filepath.Join(root, "REPOS.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = Load(root, "daiku")
	wantKind(t, err, "CannotRead")
}

func TestRegistryOperationKinds(t *testing.T) {
	root := t.TempDir()
	r, err := Load(root, "daiku")
	if err != nil {
		t.Fatal(err)
	}
	wantKind(t, r.Add("Bad Name", "git@h:x/y.git", ""), "InvalidRepoName")
	if err := r.Add("a", "git@h:x/y.git", ""); err != nil {
		t.Fatal(err)
	}
	wantKind(t, r.Add("a", "git@h:x/y.git", ""), "RepoExists")
	wantKind(t, r.Add("b", "", ""), "RemoteRequired")
	wantKind(t, r.Add("b", "ext::sh -c x", ""), "RemoteHelper")
	wantKind(t, r.Add("b", "https://u:p@h/x.git", ""), "RemoteCredentials")
	wantKind(t, r.Add("b", "-oops", ""), "InvalidRemote")
	_, err = r.Resolve("zz", env.Dirs{})
	wantKind(t, err, "UnknownRepo")
	_, err = r.Resolve("a", env.Dirs{})
	wantKind(t, err, "RepoNoPath")
	_, err = expand("~/x", env.Dirs{})
	wantKind(t, err, "NoHome")
	r.Paths["a"] = filepath.Join(root, "missing")
	_, err = r.EnvFlags([]string{"a"}, env.Dirs{})
	wantKind(t, err, "RepoMissingOnDisk")
}
