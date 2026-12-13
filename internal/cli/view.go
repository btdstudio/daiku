package cli

import "fmt"

// runView is `view` as text: view is JSON only.
func runView(_ string, _ []string) int {
	fmt.Fprintln(Stderr, usageLine("view"))
	return 1
}
