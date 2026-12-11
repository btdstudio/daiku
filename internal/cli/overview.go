package cli

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/btdstudio/daiku/internal/state"

	coreworkspace "github.com/btdstudio/daiku/internal/core/workspace"
)

// runOverview writes or checks plan/specs/<change>/README.md. Exit codes: 0 written
// or current; 1 an error, or --check found it stale; 2 --check couldn't check.
func runOverview(root string, args []string) int {
	var change string
	var check, stdout bool
	for _, a := range args {
		switch {
		case a == "--check":
			check = true
		case a == "--stdout":
			stdout = true
		case strings.HasPrefix(a, "-") || change != "":
			fmt.Fprintln(Stderr, usageLine("overview"))
			return 1
		default:
			change = a
		}
	}
	if check && stdout {
		fmt.Fprintln(Stderr, usageLine("overview"))
		return 1
	}
	failed := 1
	if check {
		failed = 2
	}
	merged, existing, rel, err := buildOverview(root, change)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return failed
	}
	switch {
	case stdout:
		Stdout.Write(merged)
		return 0
	case check:
		if existing != nil && bytes.Equal(existing, merged) {
			fmt.Fprintf(Stdout, "%s is up to date\n", rel)
			return 0
		}
		fmt.Fprintf(Stdout, "%s is out of date — run daiku overview\n", rel)
		return 1
	}
	if existing != nil && bytes.Equal(existing, merged) {
		fmt.Fprintf(Stdout, "%s is up to date\n", rel)
		return 0
	}
	if err := coreworkspace.WriteFile(root, filepath.Join(root, filepath.FromSlash(rel)), merged, 0o644); err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	fmt.Fprintf(Stdout, "wrote %s\n", rel)
	return 0
}

// buildOverview renders a change's README. existing is the file on disk, or
// nil when there's none; rel is its root-relative path.
func buildOverview(root, change string) (merged, existing []byte, rel string, err error) {
	if change == "" {
		st, err := state.LoadState(root)
		if err != nil {
			return nil, nil, "", err
		}
		if st.Name == "" {
			return nil, nil, "", errors.New("daiku: no active change — name one, or run `daiku switch <change>` first")
		}
		if err := requirePlan(st, "overview"); err != nil {
			return nil, nil, "", err
		}
		change = st.Name
	}
	if rec, err := recorded(root, change); err != nil {
		return nil, nil, "", err
	} else if err := requirePlan(rec, "overview"); err != nil {
		return nil, nil, "", err
	}
	known, err := state.PlanChanges(root)
	if err != nil {
		return nil, nil, "", err
	}
	found := false
	for _, k := range known {
		found = found || k.Name == change
	}
	if !found {
		return nil, nil, "", fmt.Errorf("daiku: no change named %q", change)
	}
	merged, existing, rel, err = state.Overview(root, change)
	if err != nil {
		return nil, nil, rel, state.OverviewError(rel, err)
	}
	return merged, existing, rel, nil
}
