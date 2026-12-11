// Package outcome holds what an operation reports besides its result.
package outcome

// Warning is a message for the person, not a failure.
type Warning struct{ Message string }

func (w Warning) String() string { return w.Message }
