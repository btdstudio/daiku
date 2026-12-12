package cli

import (
	"fmt"

	"github.com/btdstudio/daiku/internal/core/next"
	"github.com/btdstudio/daiku/internal/core/views"
)

// runNext prints one line per thing waiting on the person, or says nothing is.
func runNext(root string, args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(Stderr, usageLine("next"))
		return 1
	}
	list, warns, err := next.Next(root, Env)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	printWarnings(views.Messages(warns))
	if len(list.Items) == 0 {
		fmt.Fprintln(Stdout, "nothing is waiting on you")
	}
	for _, it := range list.Items {
		switch it.Kind {
		case "approve":
			fmt.Fprintf(Stdout, "%s: %s waiting on you\n", it.Change, it.Phase)
		case "start":
			fmt.Fprintf(Stdout, "%s: start %s\n", it.Change, it.Phase)
		default:
			fmt.Fprintf(Stdout, "%s: start its build\n", it.Ticket)
		}
	}
	return 0
}
