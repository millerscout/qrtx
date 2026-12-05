package cli

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func labelsOf(t *testing.T, ref string) string {
	t.Helper()
	out, errOut, err := run(t, "tracker", "get", ref, "--json")
	if err != nil {
		t.Fatalf("get: %v\n%s", err, errOut)
	}
	var is qrtx.Issue
	if err := json.Unmarshal([]byte(out), &is); err != nil {
		t.Fatal(err)
	}
	sort.Strings(is.Labels)
	return strings.Join(is.Labels, ",")
}

func labelLifecycle(t *testing.T) {
	t.Helper()
	out, errOut, err := run(t, "tracker", "add", "x", "--label", "ui", "--label", "Bug")
	if err != nil {
		t.Fatalf("add: %v\n%s", err, errOut)
	}
	ref := strings.Fields(out)[1]
	if got := labelsOf(t, ref); got != "Bug,ui" {
		t.Fatalf("after add: %s", got)
	}
	for _, args := range [][]string{{"tracker", "label", "add", ref, "bug", "api"}, {"tracker", "label", "remove", ref, "UI"}} {
		if out, errOut, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, out, errOut)
		}
	}
	if got := labelsOf(t, ref); got != "Bug,api" {
		t.Fatalf("after label commands: %s", got)
	}
	if out, errOut, err := run(t, "tracker", "label", "remove", ref, "Bug", "api"); err != nil || labelsOf(t, ref) != "" {
		t.Fatalf("remove all: %v %q\n%s%s", err, labelsOf(t, ref), out, errOut)
	}
}

func TestTrackerLabelFile(t *testing.T) {
	noTerminal(t)
	t.Setenv(qrtx.EnvRepo, t.TempDir())
	labelLifecycle(t)
	if _, _, err := run(t, "tracker", "label", "add", "file:sdd-none"); err == nil || !strings.Contains(err.Error(), "add|remove") {
		t.Fatalf("missing name: %v", err)
	}
}

func TestTrackerLabelKaneo(t *testing.T) {
	kaneoRepo(t, 30)
	labelLifecycle(t)
}

// ignoringTracker returns the stored labels whatever it is sent.
type ignoringTracker struct{ qrtx.IssueTracker }

func (ignoringTracker) GetIssue(id string) (qrtx.Issue, error) {
	return qrtx.Issue{ID: id, Labels: []string{"old"}}, nil
}

func (i ignoringTracker) UpdateIssue(id string, _ qrtx.UpdateIssueInput) (qrtx.Issue, error) {
	return i.GetIssue(id)
}

func TestTrackerLabelIgnored(t *testing.T) {
	tr := &qrtx.Tracker{Backend: "fake", IssueTracker: ignoringTracker{}, Root: t.TempDir()}
	if _, err := qrtx.SetLabels(tr, "1", []string{"new"}, nil); err == nil || !strings.Contains(err.Error(), "ignored labels") {
		t.Fatalf("add: %v", err)
	}
	if _, err := qrtx.SetLabels(tr, "1", nil, []string{"old"}); err == nil || !strings.Contains(err.Error(), "ignored labels") {
		t.Fatalf("remove: %v", err)
	}
}
