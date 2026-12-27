package qrtx

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const evidenceManifest = "```change\nname: ev\nstatus: planning\npackages: []\n```\n\n## Scenarios\n\n" +
	"- S1 (Q1) WHEN a THEN b\n" +
	"- S2 (Q1, Q2) WHEN c THEN d\n\n## Validate\n\n" +
	"- [ ] V1.1 `true` covers S1\n" +
	"- [ ] V1.2 manual: look at it covers S1\n" +
	"- [ ] V1.3 `true`\n"

// evidenceRepo makes a temp repository root with the change "ev" and lets
// run-validate and record run any command.
func evidenceRepo(t *testing.T, manifest string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(EnvRunValidate, "1")
	dir := changeDir(root, "ev")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func evidencePath(root, scenario string) string {
	return evidenceFilePath(changeDir(root, "ev"), scenario)
}

func readEvidence(t *testing.T, root, scenario string) EvidenceFile {
	t.Helper()
	ef, err := ReadEvidenceFile(evidencePath(root, scenario))
	if err != nil {
		t.Fatalf("read %s: %v", scenario, err)
	}
	return ef
}

func noEvidenceFolder(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(evidenceDir(changeDir(root, "ev"))); !os.IsNotExist(err) {
		t.Fatalf("an evidence folder exists (err=%v)", err)
	}
}

// S8, S15: a file is written only when its bytes change; a file that is not
// valid evidence or comes from a newer version is reported, never replaced.
func TestEvidenceFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "evidence", "S1.json")
	ef := EvidenceFile{Change: "ev", Scenario: "S1", Requirements: []string{"Q1"}, ScenarioSHA: "abc",
		Test: &EvidenceTest{Command: "true", Result: "pass"}}
	if err := writeEvidenceFile(path, ef); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(path)
	if !bytes.HasSuffix(first, []byte("}\n")) || !bytes.Contains(first, []byte(`"schema": "qrtx.evidence"`)) {
		t.Fatalf("file = %q", first)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := writeEvidenceFile(path, ef); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if !info.ModTime().Equal(old.Truncate(time.Second)) && info.ModTime().After(old.Add(time.Minute)) {
		t.Fatal("identical content was written again")
	}
	back, err := ReadEvidenceFile(path)
	if err != nil || back.Test == nil || back.Test.Command != "true" || back.Version != EvidenceVersion {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	for name, body := range map[string]string{
		"bad.json":    "{not json",
		"newer.json":  `{"schema":"qrtx.evidence","version":2}`,
		"other.json":  `{"schema":"something.else","version":1}`,
		"zero.json":   `{"schema":"qrtx.evidence"}`,
		"string.json": `"x"`,
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadEvidenceFile(p); !errors.Is(err, errEvidenceUnreadable) {
			t.Fatalf("%s: want unreadable, got %v", name, err)
		}
	}
	if _, err := ReadEvidenceFile(filepath.Join(dir, "missing.json")); !os.IsNotExist(err) {
		t.Fatalf("missing: %v", err)
	}
}

func TestEvidenceRedactsAssignments(t *testing.T) {
	cases := map[string]string{
		"go test ./x":                   "go test ./x",
		"TOKEN=abc go test ./x":         "TOKEN=<value> go test ./x",
		`X="a b" Y=c true`:              "X=<value> Y=<value> true",
		"A='q r'  B=2   go run ./x":     "A=<value>  B=<value>   go run ./x",
		"go test -run T=1":              "go test -run T=1",
		"=oops true":                    "=oops true",
		"1BAD=x true":                   "1BAD=x true",
		`K="a \" b" true`:               "K=<value> true",
		"  TOKEN=abc true":              "TOKEN=<value> true",
		"python3 scripts/x.py --k=v":    "python3 scripts/x.py --k=v",
		"TOKEN=abc && echo TOKEN=still": "TOKEN=<value> && echo TOKEN=still",
	}
	for in, want := range cases {
		if got := redactAssignments(in); got != want {
			t.Errorf("redactAssignments(%q) = %q, want %q", in, got, want)
		}
	}
}

// S1, S2, S3, S4, S5, S8, S15, S16.
func TestEvidenceRecord(t *testing.T) {
	t.Run("pass", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		var out bytes.Buffer
		exit, err := RecordEvidence(root, "ev", "S1", "echo OUTPUT-$((1+1))", "", &out, &out)
		if err != nil || exit != 0 {
			t.Fatalf("exit=%d err=%v", exit, err)
		}
		if !strings.Contains(out.String(), "OUTPUT-2") {
			t.Fatalf("the output was not streamed: %q", out.String())
		}
		raw, _ := os.ReadFile(evidencePath(root, "S1"))
		if bytes.Contains(raw, []byte("OUTPUT-2")) {
			t.Fatalf("the file holds command output: %s", raw)
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"schema", "version", "change", "scenario", "requirements", "scenario_sha", "test"} {
			if _, ok := fields[k]; !ok {
				t.Fatalf("missing key %s in %s", k, raw)
			}
		}
		if len(fields) != 7 {
			t.Fatalf("unexpected keys (a time or output?): %s", raw)
		}
		ef := readEvidence(t, root, "S1")
		if ef.Test.Result != "pass" || ef.Test.Exit != 0 || ef.Test.Command != "echo OUTPUT-$((1+1))" || ef.Test.Base != "" || ef.Test.Dirty {
			t.Fatalf("test = %+v", ef.Test)
		}
		if len(ef.Requirements) != 1 || ef.Requirements[0] != "Q1" {
			t.Fatalf("requirements = %v", ef.Requirements)
		}
	})

	t.Run("fail", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		exit, err := RecordEvidence(root, "ev", "S1", "sh -c 'exit 3'", "", os.Stderr, os.Stderr)
		if err != nil || exit != 3 {
			t.Fatalf("exit=%d err=%v", exit, err)
		}
		ef := readEvidence(t, root, "S1")
		if ef.Test.Result != "fail" || ef.Test.Exit != 3 {
			t.Fatalf("test = %+v", ef.Test)
		}
	})

	t.Run("two scenarios", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		if _, err := RecordEvidence(root, "ev", "S1,S2", "true", "V1.1", os.Stderr, os.Stderr); err != nil {
			t.Fatal(err)
		}
		s1, s2 := readEvidence(t, root, "S1"), readEvidence(t, root, "S2")
		if strings.Join(s1.Requirements, ",") != "Q1" || strings.Join(s2.Requirements, ",") != "Q1,Q2" {
			t.Fatalf("requirements %v %v", s1.Requirements, s2.Requirements)
		}
		if s2.Test.Line != "V1.1" || s1.ScenarioSHA == s2.ScenarioSHA {
			t.Fatalf("line %q, hashes %q %q", s2.Test.Line, s1.ScenarioSHA, s2.ScenarioSHA)
		}
	})

	t.Run("refusals write nothing", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		marker := filepath.Join(root, "ran")
		cases := []struct{ change, scenarios, cmd, line, want string }{
			{"ev", "S9", "touch ran", "", "no scenario S9"},
			{"nope", "S1", "touch ran", "", "no active change"},
			{"ev", "S1", "   ", "", "after --"},
			{"ev", "", "touch ran", "", "at least one scenario"},
			{"ev", "one", "touch ran", "", "not a scenario id"},
			{"ev", "S1", "touch ran", "x1", "not a Validate id"},
			{"../ev", "S1", "touch ran", "", "invalid change slug"},
		}
		for _, c := range cases {
			exit, err := RecordEvidence(root, c.change, c.scenarios, c.cmd, c.line, os.Stderr, os.Stderr)
			if err == nil || !strings.Contains(err.Error(), c.want) || exit != 0 {
				t.Errorf("%+v: exit=%d err=%v", c, exit, err)
			}
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("a refused command ran")
		}
		noEvidenceFolder(t, root)
	})

	t.Run("not allowlisted", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		t.Setenv(EnvRunValidate, "")
		_, err := RecordEvidence(root, "ev", "S1", "echo hi", "", os.Stderr, os.Stderr)
		if err == nil || !strings.Contains(err.Error(), "allowlisted") {
			t.Fatalf("err = %v", err)
		}
		noEvidenceFolder(t, root)
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("validate_allow:\n  - true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
			t.Fatalf("a command allowed by validate_allow was refused: %v", err)
		}
	})

	t.Run("a leading assignment is redacted", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		if _, err := RecordEvidence(root, "ev", "S1", "TOKEN=abcsecret true", "", os.Stderr, os.Stderr); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(evidencePath(root, "S1"))
		if bytes.Contains(raw, []byte("abcsecret")) || readEvidence(t, root, "S1").Test.Command != "TOKEN=<value> true" {
			t.Fatalf("file = %s", raw)
		}
		if !bytes.Contains(raw, []byte(`"command": "TOKEN=<value> true"`)) {
			t.Fatalf("the file must read <value>, not an HTML escape: %s", raw)
		}
	})

	t.Run("a command killed by a signal is recorded as 128 plus the signal", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		exit, err := RecordEvidence(root, "ev", "S1", "sh -c 'kill -9 $$'", "", os.Stderr, os.Stderr)
		if err != nil || exit != 137 {
			t.Fatalf("exit=%d err=%v", exit, err)
		}
		if ef := readEvidence(t, root, "S1"); ef.Test.Exit != 137 || ef.Test.Result != "fail" {
			t.Fatalf("test = %+v", ef.Test)
		}
	})

	t.Run("a line id must be exactly a Validate id", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		for _, line := range []string{"V1.1 ; x", "V1.1abc", "v1.1", "V", "V1."} {
			if _, err := RecordEvidence(root, "ev", "S1", "true", line, os.Stderr, os.Stderr); err == nil || !strings.Contains(err.Error(), "not a Validate id") {
				t.Errorf("%q: %v", line, err)
			}
		}
		if _, err := RecordEvidence(root, "ev", "S1", "true", "V12.3.4", os.Stderr, os.Stderr); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("an unreadable file is left alone and the command does not run", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		for name, body := range map[string]string{"bad": "{not json", "newer": `{"schema":"qrtx.evidence","version":9}`} {
			p := evidencePath(root, "S1")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := RecordEvidence(root, "ev", "S1,S2", "touch ran", "", os.Stderr, os.Stderr)
			if err == nil || !errors.Is(err, errEvidenceUnreadable) {
				t.Fatalf("%s: err = %v", name, err)
			}
			if got, _ := os.ReadFile(p); string(got) != body {
				t.Fatalf("%s: the file changed: %q", name, got)
			}
			if _, err := os.Stat(filepath.Join(root, "ran")); !os.IsNotExist(err) {
				t.Fatalf("%s: the command ran", name)
			}
			if _, err := os.Stat(evidencePath(root, "S2")); !os.IsNotExist(err) {
				t.Fatalf("%s: S2 was written", name)
			}
		}
	})

	t.Run("a repeat is byte-identical and keeps screenshots", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
			t.Fatal(err)
		}
		first, _ := os.ReadFile(evidencePath(root, "S1"))
		ef := readEvidence(t, root, "S1")
		ef.Attachments = []EvidenceAttachment{{File: "S1/abc.png", SHA256: "abc", Bytes: 3}}
		if err := writeEvidenceFile(evidencePath(root, "S1"), ef); err != nil {
			t.Fatal(err)
		}
		if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
			t.Fatal(err)
		}
		again := readEvidence(t, root, "S1")
		if len(again.Attachments) != 1 || again.Attachments[0].File != "S1/abc.png" {
			t.Fatalf("attachments lost: %+v", again.Attachments)
		}
		again.Attachments = nil
		if err := writeEvidenceFile(evidencePath(root, "S1"), again); err != nil {
			t.Fatal(err)
		}
		if now, _ := os.ReadFile(evidencePath(root, "S1")); !bytes.Equal(now, first) {
			t.Fatalf("a repeat changed the file:\n%s\n%s", first, now)
		}
	})
}

// S1: base is HEAD and dirty counts uncommitted changes outside the change
// folder only.
func TestEvidenceBaseAndDirty(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := evidenceRepo(t, evidenceManifest)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	ef := readEvidence(t, root, "S1")
	if len(ef.Test.Base) != 40 || ef.Test.Dirty {
		t.Fatalf("a clean tree with only change-folder edits: %+v", ef.Test)
	}
	if err := os.WriteFile(filepath.Join(root, "code.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	if ef = readEvidence(t, root, "S1"); !ef.Test.Dirty {
		t.Fatalf("an untracked source file should make the tree dirty: %+v", ef.Test)
	}
}

// S6, S7, S14.
func TestRunValidateEvidence(t *testing.T) {
	t.Run("a covering line records, a manual or uncovered one does not", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		var out, errOut bytes.Buffer
		if err := RunValidateTasks(root, "ev", &out, &errOut); err != nil {
			t.Fatalf("%v %s", err, errOut.String())
		}
		ef := readEvidence(t, root, "S1")
		if ef.Test.Result != "pass" || ef.Test.Line != "V1.1" || ef.Test.Command != "true" {
			t.Fatalf("test = %+v", ef.Test)
		}
		entries, _ := os.ReadDir(evidenceDir(changeDir(root, "ev")))
		if len(entries) != 1 {
			t.Fatalf("want only S1.json, got %v", entries)
		}
	})

	t.Run("a MODIFIES scenario records like a plain one", func(t *testing.T) {
		manifest := strings.Replace(evidenceManifest, "- S2 (Q1, Q2) WHEN", "- S2 (Q1) MODIFIES old/S1 WHEN", 1)
		manifest = strings.Replace(manifest, "`true` covers S1", "`true` covers S2", 1)
		root := evidenceRepo(t, manifest)
		var errOut bytes.Buffer
		if err := RunValidateTasks(root, "ev", &bytes.Buffer{}, &errOut); err != nil {
			t.Fatalf("%v %s", err, errOut.String())
		}
		if strings.Contains(errOut.String(), "not a scenario") {
			t.Fatalf("stderr = %q", errOut.String())
		}
		ef := readEvidence(t, root, "S2")
		if ef.Test == nil || ef.Test.Result != "pass" || ef.Test.Line != "V1.1" || strings.Join(ef.Requirements, ",") != "Q1" {
			t.Fatalf("evidence = %+v", ef)
		}
	})

	t.Run("a failing line records fail and still fails", func(t *testing.T) {
		manifest := strings.Replace(evidenceManifest, "- [ ] V1.1 `true` covers S1", "- [ ] V1.1 `sh -c 'exit 4'` covers S1,S2", 1)
		root := evidenceRepo(t, manifest)
		err := RunValidateTasks(root, "ev", &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil {
			t.Fatal("run-validate should fail")
		}
		for _, id := range []string{"S1", "S2"} {
			ef := readEvidence(t, root, id)
			if ef.Test.Result != "fail" || ef.Test.Exit != 4 || ef.Test.Line != "V1.1" {
				t.Fatalf("%s: %+v", id, ef.Test)
			}
		}
	})

	t.Run("a ticked line runs nothing and writes nothing", func(t *testing.T) {
		manifest := strings.Replace(evidenceManifest, "- [ ] V1.1", "- [x] V1.1", 1)
		root := evidenceRepo(t, manifest)
		var out bytes.Buffer
		if err := RunValidateTasks(root, "ev", &out, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		noEvidenceFolder(t, root)
	})

	t.Run("a change with no covering line creates no file", func(t *testing.T) {
		manifest := "```change\nname: ev\n```\n\n## Scenarios\n\n- S1 (Q1) WHEN a THEN b\n\n## Validate\n\n- [ ] V1.1 `true`\n"
		root := evidenceRepo(t, manifest)
		if err := RunValidateTasks(root, "ev", &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		noEvidenceFolder(t, root)
	})

	t.Run("a line that covers an unknown scenario warns and records nothing", func(t *testing.T) {
		manifest := strings.Replace(evidenceManifest, "`true` covers S1", "`true` covers S9", 1)
		root := evidenceRepo(t, manifest)
		var errOut bytes.Buffer
		if err := RunValidateTasks(root, "ev", &bytes.Buffer{}, &errOut); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(errOut.String(), "S9 is not a scenario") {
			t.Fatalf("stderr = %q", errOut.String())
		}
		noEvidenceFolder(t, root)
	})

	t.Run("an unreadable evidence file does not fail the run", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		p := evidencePath(root, "S1")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{not json"), 0o644); err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		if err := RunValidateTasks(root, "ev", &bytes.Buffer{}, &errOut); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(p); string(got) != "{not json" || !strings.Contains(errOut.String(), "not recorded") {
			t.Fatalf("file %q stderr %q", got, errOut.String())
		}
	})
}

// S9, S12.
func TestEvidenceList(t *testing.T) {
	root := evidenceRepo(t, evidenceManifest)
	sts, err := ListEvidence(root, "ev")
	if err != nil || len(sts) != 2 || sts[0].Result != "none" || sts[1].Result != "none" || sts[0].Stale {
		t.Fatalf("before any record: %+v %v", sts, err)
	}
	if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordEvidence(root, "ev", "S2", "false", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	sts, _ = ListEvidence(root, "ev")
	if sts[0].Key != "ev/S1" || sts[0].Result != "pass" || sts[0].Stale || sts[0].Command != "true" || sts[1].Result != "fail" || sts[0].Attachments == nil {
		t.Fatalf("after records: %+v", sts)
	}
	path := changeFilePath(root, "ev")
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "WHEN a THEN b", "WHEN a THEN b changed", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	sts, _ = ListEvidence(root, "ev")
	if !sts[0].Stale || sts[1].Stale {
		t.Fatalf("only S1 should be stale: %+v", sts)
	}
	if err := os.WriteFile(evidencePath(root, "S2"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	sts, err = ListEvidence(root, "ev")
	if err != nil || sts[1].Unreadable == "" || sts[1].Result != "none" {
		t.Fatalf("an unreadable file is reported, not fatal: %+v %v", sts[1], err)
	}
	if _, err := ListEvidence(root, "nope"); err == nil || !strings.Contains(err.Error(), "no change named") {
		t.Fatalf("unknown change: %v", err)
	}
	for _, slug := range []string{"", "x/../../changes/ev", "ev/../ev", "../ev", ".", "a b"} {
		if _, err := ListEvidence(root, slug); err == nil || !strings.Contains(err.Error(), "invalid change slug") {
			t.Errorf("%q: %v", slug, err)
		}
	}
}

// S13: evidence moves with the change and is still listed afterwards.
func TestEvidenceArchive(t *testing.T) {
	root := t.TempDir()
	if err := NewChange(root, "ev"); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, "ev")
	raw, _ := os.ReadFile(path)
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "Keep evidence.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- Evidence moves.", 1)
	text = RemovePlaceholderSpecSections(text)
	text = strings.Replace(text, "- [ ] 1.1 First implementation task", "- [x] 1.1 Done", 1)
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [x] V1.1 go test ./internal/foo -run TestX", 1)
	text = strings.Replace(text, "- [ ] V1.2 (optional) golden row in scripts/fixtures/ if behavior is user-visible", "- [x] V1.2 manual: n/a", 1)
	text = strings.Replace(text, "status: planning", "status: complete", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	sc := BDDScenario{ID: "S1", Req: "Q1", When: "a", Then: "b"}
	ef := EvidenceFile{Change: "ev", Scenario: "S1", Requirements: []string{"Q1"}, ScenarioSHA: scenarioHash(sc), Test: &EvidenceTest{Command: "true", Result: "pass"}}
	if err := writeEvidenceFile(evidenceFilePath(changeDir(root, "ev"), "S1"), ef); err != nil {
		t.Fatal(err)
	}
	if err := ArchiveChange(root, "ev"); err != nil {
		t.Fatal(err)
	}
	archived, err := findChangeDir(root, "ev")
	if err != nil || !strings.Contains(filepath.ToSlash(archived), "/archive/") {
		t.Fatalf("archived dir %q %v", archived, err)
	}
	if _, err := ReadEvidenceFile(filepath.Join(archived, EvidenceDir, "S1.json")); err != nil {
		t.Fatalf("the evidence did not move: %v", err)
	}
	if _, err := os.Stat(changeDir(root, "ev")); !os.IsNotExist(err) {
		t.Fatal("the active folder is still there")
	}
	f, err := os.OpenFile(filepath.Join(archived, "change.sdd.md"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\n## Scenarios\n\n- S1 (Q1) WHEN a THEN b\n")
	f.Close()
	sts, err := ListEvidence(root, "ev")
	if err != nil || len(sts) != 1 || sts[0].Result != "pass" || sts[0].Stale {
		t.Fatalf("archived list: %+v %v", sts, err)
	}
	if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err == nil || !strings.Contains(err.Error(), "no active change") {
		t.Fatalf("record on an archived change: %v", err)
	}
}

// S14: an evidence folder does not trouble verify or lint-active, and a change
// without one behaves as before.
func TestEvidenceFolderIgnored(t *testing.T) {
	root := t.TempDir()
	if err := NewChange(root, "ok"); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, "ok")
	raw, _ := os.ReadFile(path)
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "Enable feature X for operators.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- Operator sees feature X in UI.", 1)
	text = RemovePlaceholderSpecSections(text)
	text = strings.Replace(text, "- [ ] 1.1 First implementation task", "- [x] 1.1 Wire feature X", 1)
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [x] V1.1 go test ./internal/foo -run TestFeatureX", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	var before bytes.Buffer
	if err := ValidateChangeManifest(root, "ok"); err != nil {
		t.Fatal(err)
	}
	if err := LintActiveChanges(root, &before); err != nil {
		t.Fatal(err)
	}
	dir := changeDir(root, "ok")
	if err := os.MkdirAll(filepath.Join(dir, EvidenceDir, "S1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, EvidenceDir, "S1.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, EvidenceDir, "S1", "abc.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var after bytes.Buffer
	if err := ValidateChangeManifest(root, "ok"); err != nil {
		t.Fatalf("verify with an evidence folder: %v", err)
	}
	if err := LintActiveChanges(root, &after); err != nil {
		t.Fatalf("lint-active with an evidence folder: %v", err)
	}
	if before.String() != after.String() {
		t.Fatalf("lint output changed:\n%s\n%s", before.String(), after.String())
	}
	if slugs, _ := ListChanges(root); len(slugs) != 1 || slugs[0] != "ok" {
		t.Fatalf("changes = %v", slugs)
	}
}

func evidenceImage(prefix string, size int) []byte {
	b := []byte(prefix)
	for len(b) < size {
		b = append(b, byte(len(b)))
	}
	return b
}

// testImage returns a tiny real image of the given kind: png, jpeg, gif or
// webp (a RIFF container whose length matches; no decoder is needed for it).
func testImage(t *testing.T, kind string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var b bytes.Buffer
	var err error
	switch kind {
	case "png":
		err = png.Encode(&b, img)
	case "jpeg":
		err = jpeg.Encode(&b, img, nil)
	case "gif":
		err = gif.Encode(&b, img, nil)
	case "webp":
		body := append([]byte("WEBPVP8 "), 0, 0, 0, 0, 1, 2, 3, 4)
		b.WriteString("RIFF")
		_ = binary.Write(&b, binary.LittleEndian, uint32(len(body)))
		b.Write(body)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// S10, S11, S15, and the screenshots a record keeps (S8).
func TestEvidenceAttach(t *testing.T) {
	write := func(t *testing.T, name string, data []byte) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	png := testImage(t, "png")

	t.Run("a png is stored by content and attaching it again changes nothing", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		src := write(t, "shot.png", png)
		rel, err := AttachEvidence(root, "ev", "S1", src, "login page")
		if err != nil || !strings.HasPrefix(rel, "S1/") || !strings.HasSuffix(rel, ".png") || len(rel) != len("S1/")+12+len(".png") {
			t.Fatalf("rel=%q err=%v", rel, err)
		}
		stored, err := os.ReadFile(filepath.Join(evidenceDir(changeDir(root, "ev")), filepath.FromSlash(rel)))
		if err != nil || !bytes.Equal(stored, png) {
			t.Fatalf("stored copy differs: %v", err)
		}
		ef := readEvidence(t, root, "S1")
		if len(ef.Attachments) != 1 || ef.Attachments[0].File != rel || ef.Attachments[0].Bytes != len(png) || ef.Attachments[0].Note != "login page" || len(ef.Attachments[0].SHA256) != 64 {
			t.Fatalf("attachments = %+v", ef.Attachments)
		}
		if ef.Test != nil {
			t.Fatalf("a screenshot alone must not invent a test result: %+v", ef.Test)
		}
		first, _ := os.ReadFile(evidencePath(root, "S1"))
		rel2, err := AttachEvidence(root, "ev", "S1", src, "another note")
		if err != nil || rel2 != rel {
			t.Fatalf("again: %q %v", rel2, err)
		}
		if now, _ := os.ReadFile(evidencePath(root, "S1")); !bytes.Equal(now, first) {
			t.Fatal("attaching the same bytes changed the file")
		}
		if _, err := RecordEvidence(root, "ev", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
			t.Fatal(err)
		}
		if ef = readEvidence(t, root, "S1"); len(ef.Attachments) != 1 || ef.Test == nil {
			t.Fatalf("a record must keep the screenshot: %+v", ef)
		}
	})

	t.Run("each image type is accepted by content", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		for kind, ext := range map[string]string{"jpeg": ".jpg", "gif": ".gif", "webp": ".webp"} {
			rel, err := AttachEvidence(root, "ev", "S2", write(t, "x.bin", testImage(t, kind)), "")
			if err != nil || !strings.HasSuffix(rel, ext) {
				t.Fatalf("%s: rel=%q err=%v", ext, rel, err)
			}
		}
		if ef := readEvidence(t, root, "S2"); len(ef.Attachments) != 3 {
			t.Fatalf("attachments = %+v", ef.Attachments)
		}
	})

	t.Run("the type is read from the content, not the name", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		for name, data := range map[string][]byte{
			"fake.png": []byte("just text, not an image"),
			"x.svg":    []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"),
			"x.pdf":    []byte("%PDF-1.4 hello"),
		} {
			if _, err := AttachEvidence(root, "ev", "S1", write(t, name, data), ""); err == nil || !strings.Contains(err.Error(), "not a PNG, JPEG, GIF or WebP") {
				t.Fatalf("%s: err = %v", name, err)
			}
		}
		noEvidenceFolder(t, root)
	})

	t.Run("a file that only starts like an image is refused", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		full := testImage(t, "png")
		for name, data := range map[string][]byte{
			"signature.png": []byte("\x89PNG\r\n\x1a\n"),
			"cut.png":       full[:20],
			"gif.gif":       []byte("GIF89a"),
			"jpeg.jpg":      []byte("\xFF\xD8\xFF"),
			"riff.webp":     []byte("RIFF\xff\xff\xff\x7fWEBPVP8 "),
		} {
			if _, err := AttachEvidence(root, "ev", "S1", write(t, name, data), ""); err == nil || !strings.Contains(err.Error(), "truncated or damaged") {
				t.Errorf("%s: err = %v", name, err)
			}
		}
		noEvidenceFolder(t, root)
	})

	t.Run("a file over the cap is refused", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		big := write(t, "big.png", evidenceImage("\x89PNG\r\n\x1a\n", DefaultEvidenceMaxBytes+1))
		if _, err := AttachEvidence(root, "ev", "S1", big, ""); err == nil || !strings.Contains(err.Error(), "over the cap of 2097152") {
			t.Fatalf("default cap: %v", err)
		}
		exact := []byte("evidence_max_bytes: " + strconv.Itoa(len(png)) + "\n")
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), exact, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := AttachEvidence(root, "ev", "S1", write(t, "ok.png", png), ""); err != nil {
			t.Fatalf("a file exactly at the cap is allowed: %v", err)
		}
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("evidence_max_bytes: 10\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := AttachEvidence(root, "ev", "S2", write(t, "small.png", png), ""); err == nil || !strings.Contains(err.Error(), "over the cap of 10") {
			t.Fatalf("configured cap: %v", err)
		}
		if _, err := os.Stat(filepath.Join(evidenceDir(changeDir(root, "ev")), "S2")); !os.IsNotExist(err) {
			t.Fatal("a refused file left a folder behind")
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil || cfg.EvidenceMaxBytes != 10 {
			t.Fatalf("cfg = %+v %v", cfg, err)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		src := write(t, "shot.png", png)
		for _, c := range []struct{ change, scenario, file, want string }{
			{"ev", "S9", src, "no scenario S9"},
			{"ev", "S1,S2", src, "exactly one scenario"},
			{"nope", "S1", src, "no active change"},
			{"ev", "S1", filepath.Join(t.TempDir(), "missing.png"), "no such file"},
			{"ev", "S1", t.TempDir(), "not a regular file"},
		} {
			if _, err := AttachEvidence(root, c.change, c.scenario, c.file, ""); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%+v: %v", c, err)
			}
		}
		noEvidenceFolder(t, root)
	})

	t.Run("an unreadable evidence file is left alone", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		p := evidencePath(root, "S1")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(`{"schema":"qrtx.evidence","version":7}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := AttachEvidence(root, "ev", "S1", write(t, "shot.png", png), ""); !errors.Is(err, errEvidenceUnreadable) {
			t.Fatalf("err = %v", err)
		}
		if got, _ := os.ReadFile(p); string(got) != `{"schema":"qrtx.evidence","version":7}` {
			t.Fatalf("the file changed: %q", got)
		}
		if _, err := os.Stat(filepath.Join(evidenceDir(changeDir(root, "ev")), "S1")); !os.IsNotExist(err) {
			t.Fatal("the image was copied anyway")
		}
	})
}
