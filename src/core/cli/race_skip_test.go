package cli

import "testing"

// skipUnderRace skips a test that does heavy single-goroutine work (image
// encoding) and has nothing for the race detector to find; the same test runs
// without -race on every pull request.
func skipUnderRace(t *testing.T) {
	t.Helper()
	if raceEnabled {
		t.Skip("image encoding, no concurrency: runs without -race on every pull request")
	}
}
