package qrtx

import (
	"path/filepath"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// The bundled example must stay a valid manifest as the format evolves.
func TestExampleChangeIsValid(t *testing.T) {
	if err := ValidateChangeManifest(filepath.Join(testroot.Dir(t), "examples", "tic-tac-toe"), "tic-tac-toe"); err != nil {
		t.Fatal(err)
	}
}
