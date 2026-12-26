package ui

import (
	"fmt"
	"slices"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// stateOf prints the model without its read tokens, and without the view its
// tabs are built from. Within one workspace whose files don't change, equal
// states act the same on every later key and reload.
// A new field counts by default, so at worst a test repeats work.
func stateOf(m *Model) string {
	c := *m
	c.seq, c.view = 0, viewrules.View{}
	c.stack = slices.Clone(m.stack)
	for i := range c.stack {
		c.stack[i].tok, c.stack[i].rtok = 0, 0
	}
	return fmt.Sprintf("%+v", c)
}
