package views

import (
	"fmt"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/state"
)

// ChangeRepo is the first repo of the named change, or "" when it has none. A
// name that isn't a change is UnknownChange. It reads only.
func ChangeRepo(root, name string) (string, error) {
	changes, err := state.ReadChanges(root)
	if err != nil {
		return "", err
	}
	c := changes[name]
	if c == nil {
		return "", errs.New("UnknownChange", fmt.Sprintf("daiku: unknown change %q", name))
	}
	if len(c.Repos) == 0 {
		return "", nil
	}
	return c.Repos[0], nil
}

// RepoPath is a repo's local path, with ~ expanded. An unknown repo and a repo
// with no path are both RepoNoPath. It doesn't check the path exists.
func RepoPath(root string, e env.Env, name string) (string, error) {
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return "", err
	}
	p, err := reg.Resolve(name, e.Dirs)
	if k, _ := errs.KindOf(err); k == "UnknownRepo" {
		return "", errs.New("RepoNoPath", fmt.Sprintf("daiku: repo %q has no local path; run `daiku repo path %s <path>`", name, name))
	}
	return p, err
}
