package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const scenarioLinesManifest = "```change\nname: ev\nstatus: planning\npackages: []\n```\n\n## Scenarios\n\n" +
	"- S1 (Q1) WHEN a THEN b\n" +
	"- S2 (Q1) MODIFIES a/S4 and a/S6 WHEN c THEN d\n" +
	"- S3 (Q1) manual: WHEN e THEN f\n\n## Tasks\n"

func writeScenarioManifest(t *testing.T, root, manifest string) {
	t.Helper()
	if err := os.WriteFile(changeFilePath(root, "ev"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScenarioLinesRecordAttachList(t *testing.T) {
	root := evidenceRepo(t, scenarioLinesManifest)
	shot := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(shot, testImage(t, "png"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"S2", "S3"} {
		if _, err := RecordEvidence(root, "ev", id, "true", "", os.Stderr, os.Stderr); err != nil {
			t.Fatalf("record %s: %v", id, err)
		}
		if _, err := AttachEvidence(root, "ev", id, shot, ""); err != nil {
			t.Fatalf("attach %s: %v", id, err)
		}
	}
	sts, err := ListEvidence(root, "ev")
	if err != nil || len(sts) != 3 {
		t.Fatalf("list: %+v %v", sts, err)
	}
	for _, st := range sts[1:] {
		if st.Result != "pass" || st.Stale || len(st.Attachments) != 1 {
			t.Errorf("%s: %+v", st.Scenario, st)
		}
	}
}

func TestScenarioLinesCommas(t *testing.T) {
	for _, c := range []struct{ line, when, then string }{
		{"- S1 (Q1) WHEN, a THEN b", "a", "b"},
		{"- S1 (Q1) WHEN a THEN, b", "a", "b"},
		{"- S1 (Q1) WHEN, a THEN, b", "a", "b"},
		{"- S1 (Q1) WHEN a reads `x THEN, y` THEN b", "a reads `x THEN, y`", "b"},
		{"- S1 (Q1) MODIFIES old/S1 WHEN a THEN b", "a", "b"},
	} {
		scs := ParseScenarios("## Scenarios\n\n" + c.line + "\n")
		if len(scs) != 1 || scs[0].When != c.when || scs[0].Then != c.then || scs[0].Req != "Q1" {
			t.Errorf("%q: %+v", c.line, scs)
		}
		root := evidenceRepo(t, "```change\nname: ev\n```\n\n## Scenarios\n\n"+c.line+"\n\n## Tasks\n")
		if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
			t.Fatalf("%q: %v", c.line, err)
		}
		if ef := readEvidence(t, root, "S1"); ef.Test == nil || ef.Test.Result != "pass" {
			t.Errorf("%q: %+v", c.line, ef)
		}
	}
}

// The hash is written out so that a change in what is read of a plain line
// shows: it is `printf 'a\nb' | shasum -a 256`.
func TestScenarioLinesPlainHashUnchanged(t *testing.T) {
	root := evidenceRepo(t, scenarioLinesManifest)
	p := evidencePath(root, "S1")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	old := `{"schema":"` + EvidenceSchema + `","version":1,"change":"ev","scenario":"S1","requirements":["Q1"],` +
		`"scenario_sha":"7e18f737311b2dc3b2f269dd78396b0351f14fb66efa879f768cb23181883c78","test":{"result":"pass","command":"true"}}`
	if err := os.WriteFile(p, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	sts, err := ListEvidence(root, "ev")
	if err != nil || sts[0].Result != "pass" || sts[0].Stale {
		t.Fatalf("%+v %v", sts, err)
	}
}

func TestScenarioLinesPrefixIsNotHashed(t *testing.T) {
	root := evidenceRepo(t, scenarioLinesManifest)
	if _, err := RecordEvidence(root, "ev", "S2", "true", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	stale := func(manifest string) bool {
		t.Helper()
		writeScenarioManifest(t, root, manifest)
		sts, err := ListEvidence(root, "ev")
		if err != nil || len(sts) != 3 {
			t.Fatalf("%+v %v", sts, err)
		}
		return sts[1].Stale
	}
	if stale(strings.Replace(scenarioLinesManifest, "MODIFIES a/S4 and a/S6", "MODIFIES b/S1", 1)) {
		t.Error("a changed prefix made the evidence stale")
	}
	if !stale(strings.Replace(scenarioLinesManifest, "WHEN c ", "WHEN changed ", 1)) {
		t.Error("a changed WHEN clause did not make the evidence stale")
	}
}

func TestScenarioLinesBDDView(t *testing.T) {
	root := evidenceRepo(t, scenarioLinesManifest)
	v, err := BuildBDDView(root, "ev")
	if err != nil || strings.Join(v.IDs, ",") != "S1,S2,S3" {
		t.Fatalf("ids = %v %v", v.IDs, err)
	}
}
