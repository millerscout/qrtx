package qrtx

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func editManifest(t *testing.T, root, slug string, edit func(string) string) {
	t.Helper()
	path := changeFilePath(root, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(edit(string(raw))), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFinishApplyScenarioCoverageAllCovered(t *testing.T) {
	root, slug := specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x` covers S1,S2")
	if err := FinishApply(root, slug, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestFinishApplyScenarioCitedOnlyByUncheckedTask(t *testing.T) {
	root, slug := specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x` covers S1")
	editManifest(t, root, slug, func(s string) string {
		return strings.Replace(s, "- [ ] 1.1 Add the list command", "- [ ] 1.1 Add the list command covers S2", 1)
	})
	err := FinishApply(root, slug, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "scenarios not covered by a checked task: S2") {
		t.Fatalf("want uncovered S2, got %v", err)
	}
	if strings.Contains(err.Error(), "S1") {
		t.Fatalf("S1 is covered by a checked line, got %v", err)
	}
}

func TestFinishApplyScenarioCoveredByCheckedPhaseLine(t *testing.T) {
	root, slug := specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x` covers S1")
	dir := filepath.Join(changeDir(root, slug), "phases")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	phase := "# Phase x\n\n- [ ] 1.1 Unrelated task covers S1\n  - [x] 1.2 Reject unknown flags covers S2\n"
	if err := os.WriteFile(filepath.Join(dir, "01-x.md"), []byte(phase), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := FinishApply(root, slug, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestFinishApplyLegacyManifestWithoutScenarios(t *testing.T) {
	root, slug := specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x`")
	editManifest(t, root, slug, func(s string) string {
		s = replaceSection(s, "Scenarios", "")
		return strings.Replace(s, "## Scenarios\n", "", 1)
	})
	raw, err := os.ReadFile(changeFilePath(root, slug))
	if err != nil {
		t.Fatal(err)
	}
	if hasSection(string(raw), "Scenarios") {
		t.Fatal("fixture still has a Scenarios section")
	}
	if err := FinishApply(root, slug, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestFinishApplyScenarioContinuation(t *testing.T) {
	const scenarios = goodScenarios + "\n- S3 WHEN the list is empty THEN stdout is empty"
	// The tracker-planka layout: sub-bullets, a blank line, an indented verify paragraph, an attribute line.
	task := func(mark, ids string) string {
		return "# Phase x\n\n- [" + mark + "] 1.1 Add the provider. It covers:\n" +
			"  - the board call;\n" +
			"  - the card pages.\n\n" +
			"  verify: the smoke test passes. covers " + ids + "\n" +
			"{: id=\"phase-01-task-1\"}\n"
	}
	const plainValidate = "- [x] V1.1 `go test ./x`"
	cases := []struct {
		name, validate, phase, missing string
	}{
		{"S1 checked phase task", plainValidate, task("x", "S1,S2,S3"), ""},
		{"S1 attribute line inside item", plainValidate, "- [x] 1.1 Add the provider\n{: id=\"phase-01-task-1\"}\n\tcovers S1,S2,S3\n", ""},
		{"S2 checked validate line", plainValidate + "\n\n  verify: it passes. covers S1,S2,S3", "", ""},
		{"S3 unchecked item", plainValidate + " covers S2,S3", task(" ", "S1"), "S1"},
		{"S4 nested unchecked child", plainValidate, "- [x] 1.1 Parent\n  covers S1,S2\n  - [ ] 1.1a Child\n    covers S3\n", "S3"},
		{"S4 nested unchecked child line", plainValidate, "- [x] 1.1 Parent\n  covers S1,S2\n  - [ ] 1.1a Child covers S3\n", "S3"},
		{"S4 unindented prose", plainValidate, "- [x] 1.1 Parent\n  covers S1,S2\ncovers S3\n", "S3"},
		{"S4 unindented bullet", plainValidate, "- [x] 1.1 Parent\n  covers S1,S2\n\n- note\n  covers S3\n", "S3"},
		{"S4 heading", plainValidate, "- [x] 1.1 Parent\n  covers S1,S2\n## Notes covers S3\n", "S3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, slug := specManifest(t, scenarios, goodDecisions, goodRisks, tc.validate)
			// Propose-time verify needs every scenario cited somewhere; an unchecked task does that without covering it.
			editManifest(t, root, slug, func(s string) string {
				return strings.Replace(s, "- [ ] 1.1 Add the list command", "- [ ] 1.1 Add the list command covers S1,S2,S3", 1)
			})
			if tc.phase != "" {
				dir := filepath.Join(changeDir(root, slug), "phases")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "01-x.md"), []byte(tc.phase), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			err := FinishApply(root, slug, io.Discard, io.Discard)
			if tc.missing == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			want := "scenario coverage: scenarios not covered by a checked task: " + tc.missing
			if err == nil || err.Error() != want {
				t.Fatalf("want %q, got %v", want, err)
			}
		})
	}
}

func TestRunValidateIgnoresContinuationLines(t *testing.T) {
	for _, line := range []string{"- [ ] V1.1 `go test ./...`", "- [ ] V1.1 go test ./..."} {
		boxes := parseValidateCheckboxes("## Validate\n\n" + line + "\n  covers S1\n")
		if len(boxes) != 1 {
			t.Fatalf("%q: want one box, got %d", line, len(boxes))
		}
		cmd, skip, err := extractValidateCommand(boxes[0].text)
		if err != nil || skip || cmd != "go test ./..." {
			t.Fatalf("%q: cmd=%q skip=%v err=%v", line, cmd, skip, err)
		}
	}
}
