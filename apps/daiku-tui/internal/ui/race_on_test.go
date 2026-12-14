//go:build race

package ui

import "time"

// raceOn is true when the tests run with -race, which slows them many times.
const raceOn = true

// Under -race a large render passes the 2 s deadline, which would turn
// ordinary tests into the plain view.
func init() { renderDeadline = time.Minute }
