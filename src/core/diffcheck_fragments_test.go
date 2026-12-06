package qrtx

import "testing"

// S12: a changelog fragment needs no task, a README.md elsewhere still does.
func TestDiffExcludedFragments(t *testing.T) {
	for f, want := range map[string]bool{
		"changelog.d/x.md":         true,
		"changelog.d/README.md":    true,
		"docs/README.md":           false,
		"src/changelog.d/x.md":     false,
		"changelog.dx/x.md":        false,
		"CHANGELOG.md":             true,
		"docs/changelog.d.md":      false,
		"src/core/diffcheck.go":    false,
		"sdd/changes/a/change.md":  true,
		"changelog.d/sub/more.txt": true,
	} {
		if got := diffExcluded(f); got != want {
			t.Errorf("diffExcluded(%q) = %v, want %v", f, got, want)
		}
	}
}
