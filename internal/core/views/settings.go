package views

import (
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/version"
	"github.com/btdstudio/daiku/internal/settings"
	"github.com/btdstudio/daiku/internal/state"
)

// Loaded is the effective settings and the layers they came from. Global and
// project hold their files' contents unchanged.
type Loaded struct {
	Global    map[string]any    `json:"global"`
	Project   map[string]any    `json:"project"`
	Effective settings.Settings `json:"effective"`
	VCS       string            `json:"vcs"`
}

// Settings loads the settings for the workspace at root.
func Settings(root string, _ env.Env) (Loaded, []outcome.Warning, error) {
	l, err := settings.LoadSettings(root)
	if err != nil {
		return Loaded{}, nil, err
	}
	return Loaded{Global: l.Global, Project: l.Project, Effective: l.Effective, VCS: l.VCS}, nil, nil
}

// Version is the running binary's version.
type Version struct {
	Version string `json:"version"`
}

// BuildVersion reports the binary's version.
func BuildVersion() Version { return Version{Version: version.String()} }

// EnvFlags is the harness flags for the active change's repos.
type EnvFlags struct {
	Flags string `json:"flags"`
}

// EnvFlagsFor is the flags for the named repos in the registry at root.
func EnvFlagsFor(root string, e env.Env, names []string) (EnvFlags, error) {
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return EnvFlags{}, err
	}
	flags, err := reg.EnvFlags(names, e.Dirs)
	if err != nil {
		return EnvFlags{}, err
	}
	return EnvFlags{Flags: flags}, nil
}

// EnvView is the flags for the active change's repos. With no active change it
// is a NoActiveChange error.
func EnvView(root string, e env.Env) (EnvFlags, []outcome.Warning, error) {
	st, err := state.LoadState(root)
	if err != nil {
		return EnvFlags{}, nil, err
	}
	if st.Name == "" {
		return EnvFlags{}, nil, errs.New("NoActiveChange", "daiku: no active change — run `daiku switch <change>` first")
	}
	// A plan change's repos, or a build's one repo (spec R21).
	f, err := EnvFlagsFor(root, e, st.Repos)
	return f, nil, err
}
