// Package daiku holds the Workspace, the entry point for core operations.
package daiku

import "github.com/btdstudio/daiku/internal/core/env"

// Workspace is a daiku workspace folder and the Env its operations run in.
type Workspace struct {
	root string
	env  env.Env
}

// Open returns the workspace at root. It does no I/O.
func Open(root string, e env.Env) *Workspace { return &Workspace{root: root, env: e} }

// Root returns the workspace folder.
func (w *Workspace) Root() string { return w.root }

// Env returns the workspace's Env.
func (w *Workspace) Env() env.Env { return w.env }
