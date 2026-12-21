//go:build !measure

package app

// Measuring is false outside a measure build.
const Measuring = false

// MeasureRoot returns nil: a measure build names the workspace, and this build
// never does.
func (d *Desktop) MeasureRoot() *string { return nil }

// StartMeasure does nothing outside a measure build.
func StartMeasure(*Desktop) {}
