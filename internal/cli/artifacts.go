package cli

import (
	"fmt"
	"strings"

	"github.com/btdstudio/daiku/internal/core/artifacts"
	"github.com/btdstudio/daiku/internal/core/views"
)

// runArtifacts prints one `phase  path` line per file in list order, then one
// `other  <path>` line per other file.
func runArtifacts(root string, args []string) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(Stderr, usageLine("artifacts"))
		return 1
	}
	list, warns, err := artifacts.List(root, Env, args[0])
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	printWarnings(views.Messages(warns))
	for _, a := range list.Artifacts {
		fmt.Fprintf(Stdout, "%s  %s\n", a.Phase, a.Path)
	}
	for _, p := range list.Other {
		fmt.Fprintf(Stdout, "other  %s\n", p)
	}
	return 0
}
