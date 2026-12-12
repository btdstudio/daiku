package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/btdstudio/daiku/internal/jsonout"
	"github.com/btdstudio/daiku/internal/watch"
)

// jsonWatch is `watch --json`: JSON lines until stdin reaches EOF. A start
// error before the first line is one failure envelope.
func jsonWatch(root string, rest []string) int {
	if len(rest) != 0 {
		return usageErr(usageLine("watch"))
	}
	escape := escapeOut
	stop := make(chan struct{})
	in := os.Stdin
	go func() {
		_, _ = io.Copy(io.Discard, in)
		close(stop)
	}()
	wrote := false
	emit := func(ev watch.Event) error {
		var v any = struct {
			Schema int         `json:"schema"`
			Data   watch.Event `json:"data"`
		}{jsonout.Schema, ev}
		if escape {
			v = jsonout.Escaped(v)
		}
		wrote = true
		return writeLine(v)
	}
	if err := watch.Run(root, emit, stop); err != nil {
		if !wrote {
			return fail(err)
		}
		return 1
	}
	return 0
}

// runWatch is `watch` as text: watch is JSON only.
func runWatch(_ string, _ []string) int {
	fmt.Fprintln(Stderr, usageLine("watch"))
	return 1
}
