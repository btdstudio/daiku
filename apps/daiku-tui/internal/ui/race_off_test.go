//go:build !race

package ui

// raceOn is true when the tests run with -race, which slows them many times.
const raceOn = false
