package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func featureChange(t *testing.T, root, dir, manifest string) {
	t.Helper()
	d := filepath.Join(root, dir)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

const featureManifest = "```change\nname: demo\n```\n\n## Scenarios\n\n" +
	"- S1 (Q1) WHEN the user runs `x` THEN two packages show\n" +
	"- S2 (Q1, Q2) WHEN nothing maps THEN a two step flow\n" +
	"- S3 (Q2) MODIFIES old/S1 WHEN it changes THEN it is exported\n" +
	"- S4 WHEN it has no requirement THEN it is not exported\n" +
	"- S5 (Q2) WHEN it has no outcome\n\n## Tasks\n"

func TestFeatureBuildGolden(t *testing.T) {
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/demo", featureManifest)
	text, n, unparsed, err := BuildFeature(root, "demo")
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if len(unparsed) != 2 || !strings.HasPrefix(unparsed[0], "- S4 ") || !strings.HasPrefix(unparsed[1], "- S5 ") {
		t.Fatalf("unparsed = %q", unparsed)
	}
	golden := filepath.Join("testdata", "docs", "features", "sample.feature")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		os.WriteFile(golden, []byte(text), 0o644)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if text != string(want) {
		t.Fatalf("feature text differs from %s:\n%s", golden, text)
	}
}

func TestFeatureWriteRerunAndRefuse(t *testing.T) {
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/demo", featureManifest)
	path := filepath.Join(root, "features", "demo.feature")
	var out bytes.Buffer
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "not exported") || !strings.Contains(out.String(), "S4") || !strings.Contains(out.String(), "S5") {
		t.Errorf("S4 and S5 not named: %s", out.String())
	}
	first, _ := os.ReadFile(path)
	out.Reset()
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil || !strings.Contains(out.String(), "unchanged") {
		t.Fatalf("rerun: %v %s", err, out.String())
	}
	if again, _ := os.ReadFile(path); !bytes.Equal(first, again) {
		t.Error("bytes changed on rerun")
	}
	// a hand-written file is never overwritten
	hand := "Feature: mine\n"
	os.WriteFile(path, []byte(hand), 0o644)
	err := WriteFeatures(root, []string{"demo"}, false, &out)
	if err == nil || !strings.Contains(err.Error(), "features/demo.feature") {
		t.Fatalf("want refusal naming the file, got %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != hand {
		t.Error("hand-written file was changed")
	}
}

func TestFeatureNoScenariosAndArchive(t *testing.T) {
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/empty", "```change\nname: empty\n```\n\n## Scenarios\n\n- None\n")
	featureChange(t, root, "sdd/changes/archive/2026-01-02-gherkin-export", featureManifest)
	var out bytes.Buffer
	if err := WriteFeatures(root, []string{"empty"}, false, &out); err != nil || !strings.Contains(out.String(), "no scenarios") {
		t.Fatalf("empty: %v %s", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(root, "features")); !os.IsNotExist(err) {
		t.Error("features/ created for a change with no scenarios")
	}
	// archived change is exported
	if err := WriteFeatures(root, []string{"gherkin-export"}, false, &out); err != nil {
		t.Fatalf("archived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "features", "gherkin-export.feature")); err != nil {
		t.Error("archived change not exported")
	}
	// a slug that is only the tail of an archived name is not that change
	err := WriteFeatures(root, []string{"export"}, false, &out)
	if err == nil || !strings.Contains(err.Error(), `no change named "export"`) {
		t.Fatalf("export: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "features", "export.feature")); !os.IsNotExist(err) {
		t.Error("export.feature written from the wrong change")
	}
}

func TestFeatureCheck(t *testing.T) {
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/demo", featureManifest)
	featureChange(t, root, "sdd/changes/empty", "```change\nname: empty\n```\n\n## Scenarios\n\n- None\n")
	var out bytes.Buffer
	err := WriteFeatures(root, []string{"demo", "empty"}, true, &out)
	if err == nil || !strings.Contains(err.Error(), "features/demo.feature: missing") || strings.Contains(err.Error(), "empty") {
		t.Fatalf("missing: %v", err)
	}
	if _, serr := os.Stat(filepath.Join(root, "features")); !os.IsNotExist(serr) {
		t.Fatal("--check wrote a file")
	}
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil {
		t.Fatal(err)
	}
	if err := WriteFeatures(root, []string{"demo", "empty"}, true, &out); err != nil {
		t.Fatalf("in sync: %v", err)
	}
	path := filepath.Join(root, "features", "demo.feature")
	b, _ := os.ReadFile(path)
	stale := strings.Replace(string(b), "two packages show", "something else", 1)
	os.WriteFile(path, []byte(stale), 0o644)
	err = WriteFeatures(root, []string{"demo"}, true, &out)
	if err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("differs: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != stale {
		t.Error("--check changed the file")
	}
}

// treeBytes reads every file under dir, keyed by its relative path, so a test
// can show that a command changed nothing.
func treeBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[rel] = string(b)
		return rerr
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// scenarioTags returns the tag line printed above "Scenario: <id>".
func scenarioTags(text, id string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "Scenario: "+id && i > 0 {
			return strings.TrimSpace(lines[i-1])
		}
	}
	return ""
}

// S1, S2, S3, S4, S5, S11, S12, S14: what evidence adds to the tags.
func TestFeatureEvidenceTags(t *testing.T) {
	t.Setenv(EnvRunValidate, "1")
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/demo", featureManifest)
	text, _, _, err := BuildFeature(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if scenarioTags(text, "S1") != "@S1 @Q1" || scenarioTags(text, "S2") != "@S2 @Q1 @Q2" {
		t.Fatalf("no evidence must leave the tags as they were:\n%s", text)
	}
	if _, err := RecordEvidence(root, "demo", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordEvidence(root, "demo", "S2", "false", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	before := treeBytes(t, filepath.Join(root, "sdd", "changes", "demo"))
	text, _, _, err = BuildFeature(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if got := scenarioTags(text, "S1"); got != "@S1 @Q1 @evidence-pass" {
		t.Errorf("S1 tags = %q", got)
	}
	if got := scenarioTags(text, "S2"); got != "@S2 @Q1 @Q2 @evidence-fail" {
		t.Errorf("S2 tags = %q", got)
	}
	var out bytes.Buffer
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil {
		t.Fatal(err)
	}
	after := treeBytes(t, filepath.Join(root, "sdd", "changes", "demo"))
	if len(before) != len(after) {
		t.Fatalf("files under the change: %d before, %d after", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed", k)
		}
	}

	// the scenario text changes after the recording
	p := filepath.Join(root, "sdd", "changes", "demo", "change.sdd.md")
	raw, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(raw), "two packages show", "three packages show", 1)), 0o644)
	text, _, _, _ = BuildFeature(root, "demo")
	if got := scenarioTags(text, "S1"); got != "@S1 @Q1 @evidence-pass @evidence-stale" {
		t.Errorf("stale S1 tags = %q", got)
	}
	if got := scenarioTags(text, "S2"); strings.Contains(got, "stale") {
		t.Errorf("S2 did not change: %q", got)
	}

	// one unreadable file marks only its scenario, and the export goes on
	if err := os.WriteFile(filepath.Join(root, "sdd", "changes", "demo", "evidence", "S2.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil {
		t.Fatalf("an unreadable file stopped the export: %v", err)
	}
	if !strings.Contains(out.String(), "demo/S2 is unreadable") {
		t.Errorf("the unreadable file is not named: %s", out.String())
	}
	written, _ := os.ReadFile(filepath.Join(root, "features", "demo.feature"))
	if got := scenarioTags(string(written), "S2"); got != "@S2 @Q1 @Q2 @evidence-unreadable" {
		t.Errorf("S2 tags = %q", got)
	}
	if got := scenarioTags(string(written), "S1"); !strings.Contains(got, "@evidence-pass") {
		t.Errorf("S1 lost its tag: %q", got)
	}

	// archived: evidence is read from the archived folder
	arch := filepath.Join(root, "sdd", "changes", "archive", "2026-01-02-demo")
	if err := os.MkdirAll(filepath.Dir(arch), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "sdd", "changes", "demo"), arch); err != nil {
		t.Fatal(err)
	}
	text, _, _, err = BuildFeature(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if got := scenarioTags(text, "S1"); !strings.Contains(got, "@evidence-pass") {
		t.Errorf("archived S1 tags = %q", got)
	}
}

// S14: a change name the evidence reader refuses still exports.
func TestFeatureEvidenceBadName(t *testing.T) {
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/Demo_X", featureManifest)
	var out bytes.Buffer
	if err := WriteFeatures(root, []string{"Demo_X"}, false, &out); err != nil {
		t.Fatalf("export failed: %v", err)
	}
	if strings.Count(out.String(), "evidence of Demo_X not read") != 1 {
		t.Errorf("want one note, got: %s", out.String())
	}
	b, err := os.ReadFile(filepath.Join(root, "features", "Demo_X.feature"))
	if err != nil || scenarioTags(string(b), "S1") != "@S1 @Q1" {
		t.Fatalf("file: %v\n%s", err, b)
	}
}

// S6, S10: recording after an export makes --check fail until the export runs
// again; a change with no evidence folder says nothing about evidence.
func TestFeatureEvidenceCheck(t *testing.T) {
	t.Setenv(EnvRunValidate, "1")
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/demo", featureManifest)
	var out bytes.Buffer
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "evidence") {
		t.Errorf("no evidence folder, yet the output mentions it: %s", out.String())
	}
	if _, err := RecordEvidence(root, "demo", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	err := WriteFeatures(root, []string{"demo"}, true, &out)
	if err == nil || !strings.Contains(err.Error(), "differs from the scenarios") {
		t.Fatalf("check after recording: %v", err)
	}
	out.Reset()
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil || !strings.Contains(out.String(), "written") {
		t.Fatalf("export: %v %s", err, out.String())
	}
	if err := WriteFeatures(root, []string{"demo"}, true, &out); err != nil {
		t.Fatalf("check after export: %v", err)
	}
	out.Reset()
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil || !strings.Contains(out.String(), "unchanged") {
		t.Fatalf("second export: %v %s", err, out.String())
	}
}

func TestFeatureCriticCases(t *testing.T) {
	root := t.TempDir()
	m := "```change\nname: demo\n```\n\n## Scenarios\n\n" +
		"- S1 (Q1) WHEN a THEN b\n" +
		"- S1 (Q1) WHEN again THEN dup\n" +
		"- s7 (Q1) WHEN lower THEN x\n" +
		"* S8 (Q1) WHEN star THEN y\n\n## Tasks\n"
	featureChange(t, root, "sdd/changes/demo", m)
	text, n, unparsed, err := BuildFeature(root, "demo")
	if err != nil || n != 1 || strings.Count(text, "Scenario:") != 1 {
		t.Fatalf("n=%d err=%v\n%s", n, err, text)
	}
	if len(unparsed) != 3 {
		t.Fatalf("unparsed = %q", unparsed)
	}
	var out bytes.Buffer
	if err := WriteFeatures(root, []string{"odd slug"}, false, &out); err == nil {
		t.Error("an invalid slug was accepted")
	}
	// a generated file converted to CRLF is still ours, and --check says it differs
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "features", "demo.feature")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.ReplaceAll(string(b), "\n", "\r\n")), 0o644)
	err = WriteFeatures(root, []string{"demo"}, true, &out)
	if err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("crlf check: %v", err)
	}
	if err := WriteFeatures(root, []string{"demo"}, false, &out); err != nil {
		t.Fatalf("crlf rewrite: %v", err)
	}
}
