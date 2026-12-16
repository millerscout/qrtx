package qrtx

import "testing"

// skipUnderRace skips a test that does heavy single-goroutine work (image
// encoding, sqlite churn, a long copy loop) and has nothing for the race
// detector to find. The race job runs on pushes to main and a race build runs
// these 5 to 20 times slower, which pushed the package past the ten minute
// test limit; the same tests run without -race on every pull request. Do not
// use it on a test that starts goroutines or shares state between them.
func skipUnderRace(t *testing.T) {
	t.Helper()
	if raceEnabled {
		t.Skip("image encoding, no concurrency: runs without -race on every pull request")
	}
}
