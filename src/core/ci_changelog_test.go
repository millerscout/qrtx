package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// S1: ci.yml has a job `changelog` that checks out the repository and runs the
// collector in --check mode. release-tag waits only for the workflow `ci`, so
// the job must stay in it, and it must run on pull requests, so it has no
// `needs` and no `if`.
func TestCIChecksChangelogFragments(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(testroot.Dir(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Needs           any    `yaml:"needs"`
			If              string `yaml:"if"`
			ContinueOnError any    `yaml:"continue-on-error"`
			Steps           []struct {
				Uses            string `yaml:"uses"`
				Run             string `yaml:"run"`
				If              string `yaml:"if"`
				ContinueOnError any    `yaml:"continue-on-error"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	job, ok := wf.Jobs["changelog"]
	if !ok {
		t.Fatal("ci.yml has no job \"changelog\"")
	}
	if job.Needs != nil || job.If != "" {
		t.Errorf("job changelog has needs %v or if %q; it must run on every pull request", job.Needs, job.If)
	}
	if job.ContinueOnError != nil {
		t.Errorf("job changelog has continue-on-error %v; a red check must fail ci", job.ContinueOnError)
	}
	var checkout, check bool
	for _, s := range job.Steps {
		if s.If != "" || s.ContinueOnError != nil {
			t.Errorf("step %q has if %q or continue-on-error %v; it must always run and fail the job", s.Uses+s.Run, s.If, s.ContinueOnError)
		}
		if strings.HasPrefix(s.Uses, "actions/checkout@") {
			checkout = true
		}
		if strings.Contains(s.Run, "scripts/changelog-collect.sh --check") {
			if !checkout {
				t.Error("the check runs before the checkout")
			}
			check = true
		}
	}
	if !checkout || !check {
		t.Errorf("job changelog: checkout=%v, runs the collector with --check=%v", checkout, check)
	}
}
