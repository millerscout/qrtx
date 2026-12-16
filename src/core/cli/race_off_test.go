//go:build !race

package cli

// raceEnabled is true when the test binary is built with -race.
const raceEnabled = false
