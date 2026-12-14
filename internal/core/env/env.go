// Package env holds what varies between runs and clients, passed in by the
// caller. Core never reads the process environment, the clock or spawns a
// process itself. A client supplies the real parts.
package env

import "time"

// Env is everything core needs from outside itself.
type Env struct {
	Now     func() time.Time
	Process Process
	Dirs    Dirs
}

// Dirs are the user's folders, resolved by the client. Empty when unknown.
type Dirs struct{ Home, Config string }

// Cmd is a program to run.
type Cmd struct {
	Program string
	Args    []string
	// Dir is the folder to run in; empty is the caller's current folder.
	Dir string
	// Env is added to the inherited environment, as KEY=value.
	Env []string
}

// Output is what a finished program printed, and how it exited.
type Output struct {
	// Code is the exit code, or -1 when a signal killed the program.
	Code           int
	Stdout, Stderr []byte
}

// Process runs external programs (git, gh).
type Process interface {
	// Output runs c to completion and returns what it printed.
	Output(c Cmd) (Output, error)
	// RunAttached runs c on the user's terminal and returns its exit code.
	RunAttached(c Cmd) (int, error)
	// Exec hands the terminal to c. On Unix it replaces this process and
	// returns only on failure. On Windows it runs c attached, waits, and
	// returns its exit code, 1 for an abnormal end. The error is for a
	// program that can't start.
	Exec(c Cmd) (int, error)
}
