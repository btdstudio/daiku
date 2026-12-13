//go:build !race

package shown

// raceOn is true when the tests run with -race, which slows them many times.
const raceOn = false
