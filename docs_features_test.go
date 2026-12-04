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
	"- S3 (Q2) MODIFIES old/S1 WHEN it changes THEN it is not exported\n\n## Tasks\n"

func TestFeatureBuildGolden(t *testing.T) {
	root := t.TempDir()
	featureChange(t, root, "sdd/changes/demo", featureManifest)
	text, n, unparsed, err := BuildFeature(root, "demo")
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if len(unparsed) != 1 || !strings.HasPrefix(unparsed[0], "- S3 ") {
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
	if !strings.Contains(out.String(), "not exported") || !strings.Contains(out.String(), "S3") {
		t.Errorf("S3 not named: %s", out.String())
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
