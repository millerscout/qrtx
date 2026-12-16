package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// S17: the CI keychain job exists, covers Linux, macOS and Windows, switches
// the real-keychain test on, and runs that test alone, not the suite. This
// checks the workflow's shape; that the round trip passes on each OS is shown
// by the job itself on the pull request.
func TestCIKeychainJob(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Strategy struct {
				Matrix struct {
					OS []string `yaml:"os"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
			Env   map[string]string `yaml:"env"`
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	job, ok := wf.Jobs["keychain"]
	if !ok {
		t.Fatal("ci.yml has no keychain job")
	}
	for _, os := range []string{"ubuntu-latest", "macos-latest", "windows-latest"} {
		found := false
		for _, have := range job.Strategy.Matrix.OS {
			found = found || have == os
		}
		if !found {
			t.Errorf("keychain job does not run on %s: %v", os, job.Strategy.Matrix.OS)
		}
	}
	if job.Env["QRTX_REAL_KEYCHAIN"] != "1" {
		t.Errorf("QRTX_REAL_KEYCHAIN = %q", job.Env["QRTX_REAL_KEYCHAIN"])
	}
	runs := 0
	for _, s := range job.Steps {
		if strings.Contains(s.Run, "go test") {
			runs++
			if !strings.Contains(s.Run, "TestRealKeychainRoundTrip") || strings.Contains(s.Run, "./...") {
				t.Errorf("a keychain step must run only the round trip: %q", s.Run)
			}
		}
	}
	if runs < 2 { // one for Linux (under D-Bus), one for the others
		t.Errorf("%d go test steps in the keychain job, want 2", runs)
	}
}
