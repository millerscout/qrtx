package cli

import (
	"bytes"
	"encoding/json"
	"image"
	pngenc "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

const cliEvidenceManifest = "```change\nname: ev\nstatus: planning\npackages: []\n```\n\n## Scenarios\n\n" +
	"- S1 (Q1) WHEN a THEN b\n" +
	"- S2 (Q1, Q2) WHEN c THEN d\n\n## Validate\n\n- [ ] V1.1 `true` covers S1\n"

func evidenceCLIRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv(qrtx.EnvRunValidate, "1")
	dir := filepath.Join(root, "sdd", "changes", "ev")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(cliEvidenceManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func evidenceFile(root, scenario string) string {
	return filepath.Join(root, "sdd", "changes", "ev", "evidence", scenario+".json")
}

// S1, S2, S4, S10, S11, S12 through the command line.
func TestEvidenceCLI(t *testing.T) {
	t.Run("record writes the file and fails with the command", func(t *testing.T) {
		root := evidenceCLIRepo(t)
		out, _, err := run(t, "evidence", "record", "--change", "ev", "--scenario", "S1", "--", "true")
		if err != nil || !strings.Contains(out, "recorded as pass for S1") {
			t.Fatalf("out=%q err=%v", out, err)
		}
		raw, _ := os.ReadFile(evidenceFile(root, "S1"))
		if !strings.Contains(string(raw), `"result": "pass"`) || !strings.Contains(string(raw), `"exit": 0`) {
			t.Fatalf("file = %s", raw)
		}
		if _, _, err := run(t, "evidence", "record", "--change", "ev", "--scenario", "S1,S2", "--", "sh", "-c", "exit 3"); err == nil || !strings.Contains(err.Error(), "exited 3") {
			t.Fatalf("a failing command must fail the record: %v", err)
		}
		raw, _ = os.ReadFile(evidenceFile(root, "S2"))
		if !strings.Contains(string(raw), `"result": "fail"`) || !strings.Contains(string(raw), `"exit": 3`) || !strings.Contains(string(raw), `sh -c 'exit 3'`) {
			t.Fatalf("S2 file = %s", raw)
		}
		if _, _, err := run(t, "evidence", "record", "--change", "ev", "--scenario", "S1", "--line", "V1.1", "--", "true"); err != nil {
			t.Fatal(err)
		}
		raw, _ = os.ReadFile(evidenceFile(root, "S1"))
		if !strings.Contains(string(raw), `"line": "V1.1"`) {
			t.Fatalf("--line missing: %s", raw)
		}
	})

	t.Run("record refuses without writing", func(t *testing.T) {
		root := evidenceCLIRepo(t)
		for _, c := range []struct {
			args []string
			want string
		}{
			{[]string{"evidence", "record", "--change", "ev", "--scenario", "S9", "--", "true"}, "no scenario S9"},
			{[]string{"evidence", "record", "--change", "nope", "--scenario", "S1", "--", "true"}, "no active change"},
			{[]string{"evidence", "record", "--change", "ev", "--scenario", "S1"}, "after --"},
			{[]string{"evidence", "record", "--change", "ev", "--scenario", "S1", "--"}, "after --"},
			{[]string{"evidence", "record", "--scenario", "S1", "--", "true"}, "pass --change"},
			{[]string{"evidence", "record", "--change", "ev", "--scenario", "S1", "--bogus", "x", "--", "true"}, "unknown flag --bogus"},
			{[]string{"evidence", "record", "--change"}, "needs a value"},
			{[]string{"evidence", "record", "--change", "ev", "--scenario", "S1", "--scenario", "S2", "--", "true"}, "given twice"},
			{[]string{"evidence", "record", "--change", "ev", "--scenario", "S1", "--line", "V1.1 ; x", "--", "true"}, "not a Validate id"},
			{[]string{"evidence", "record", "stray"}, "unexpected argument"},
			{[]string{"evidence", "nope"}, "unknown evidence subcommand"},
			{[]string{"evidence"}, "missing evidence subcommand"},
		} {
			if _, _, err := run(t, c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v: %v", c.args, err)
			}
		}
		if _, err := os.Stat(filepath.Dir(evidenceFile(root, "S1"))); !os.IsNotExist(err) {
			t.Fatal("a refusal created the evidence folder")
		}
	})

	t.Run("attach stores an image and refuses what is not one", func(t *testing.T) {
		root := evidenceCLIRepo(t)
		png := filepath.Join(t.TempDir(), "shot.png")
		var img bytes.Buffer
		if err := pngenc.Encode(&img, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(png, img.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		out, _, err := run(t, "evidence", "attach", "--change", "ev", "--scenario", "S1", "--file", png, "--note", "home page")
		if err != nil || !strings.Contains(out, "attached S1/") {
			t.Fatalf("out=%q err=%v", out, err)
		}
		raw, _ := os.ReadFile(evidenceFile(root, "S1"))
		if !strings.Contains(string(raw), `"note": "home page"`) {
			t.Fatalf("file = %s", raw)
		}
		before, _ := os.ReadFile(evidenceFile(root, "S1"))
		if _, _, err := run(t, "evidence", "attach", "--change", "ev", "--scenario", "S1", "--file", png); err != nil {
			t.Fatal(err)
		}
		if after, _ := os.ReadFile(evidenceFile(root, "S1")); string(after) != string(before) {
			t.Fatal("attaching again changed the file")
		}
		text := filepath.Join(t.TempDir(), "notes.png")
		if err := os.WriteFile(text, []byte("not an image"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := run(t, "evidence", "attach", "--change", "ev", "--scenario", "S2", "--file", text); err == nil || !strings.Contains(err.Error(), "not a PNG, JPEG, GIF or WebP") {
			t.Fatalf("text named .png: %v", err)
		}
		if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("evidence_max_bytes: 4\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := run(t, "evidence", "attach", "--change", "ev", "--scenario", "S2", "--file", png); err == nil || !strings.Contains(err.Error(), "over the cap of 4") {
			t.Fatalf("over the cap: %v", err)
		}
		for _, args := range [][]string{
			{"evidence", "attach", "--change", "ev", "--scenario", "S1"},
			{"evidence", "attach", "--change", "ev", "--scenario", "S1", "--file", png, "--", "x"},
			{"evidence", "attach", "--change", "ev", "--scenario", "S1", "--file", png, "--what", "x"},
		} {
			if _, _, err := run(t, args...); err == nil {
				t.Errorf("%v should fail", args)
			}
		}
	})

	t.Run("list prints text and stable json", func(t *testing.T) {
		evidenceCLIRepo(t)
		if _, _, err := run(t, "evidence", "record", "--change", "ev", "--scenario", "S1", "--", "true"); err != nil {
			t.Fatal(err)
		}
		out, _, err := run(t, "evidence", "list")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "ev/S1  pass") || !strings.Contains(out, "ev/S2  none") {
			t.Fatalf("list = %q", out)
		}
		out, _, err = run(t, "evidence", "list", "--change", "ev", "--json")
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Schema   string `json:"schema"`
			Version  int    `json:"version"`
			Evidence []struct {
				Key          string   `json:"key"`
				Change       string   `json:"change"`
				Scenario     string   `json:"scenario"`
				Requirements []string `json:"requirements"`
				Result       string   `json:"result"`
				Stale        bool     `json:"stale"`
				Attachments  []string `json:"attachments"`
			} `json:"evidence"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if got.Schema != "qrtx.evidence.list" || got.Version != 1 || len(got.Evidence) != 2 {
			t.Fatalf("json = %+v", got)
		}
		s1, s2 := got.Evidence[0], got.Evidence[1]
		if s1.Key != "ev/S1" || s1.Result != "pass" || s1.Stale || s1.Attachments == nil || s2.Result != "none" || strings.Join(s2.Requirements, ",") != "Q1,Q2" {
			t.Fatalf("json = %+v", got.Evidence)
		}
		if _, _, err := run(t, "evidence", "list", "--change", "nope"); err == nil || !strings.Contains(err.Error(), "no change named") {
			t.Fatalf("unknown change: %v", err)
		}
		if _, _, err := run(t, "evidence", "list", "--bogus", "x"); err == nil {
			t.Fatal("an unknown flag should fail")
		}
		for _, slug := range []string{"", "x/../../changes/ev", "ev/../ev"} {
			if _, _, err := run(t, "evidence", "list", "--change", slug); err == nil {
				t.Errorf("--change %q should fail", slug)
			}
		}
	})

	t.Run("help prints the usage and runs nothing", func(t *testing.T) {
		root := evidenceCLIRepo(t)
		out, _, err := run(t, "evidence", "--help")
		if err != nil || !strings.Contains(out, "evidence record --change") || !strings.Contains(out, "evidence attach") || !strings.Contains(out, "evidence list") {
			t.Fatalf("out=%q err=%v", out, err)
		}
		if _, err := os.Stat(filepath.Dir(evidenceFile(root, "S1"))); !os.IsNotExist(err) {
			t.Fatal("help created files")
		}
	})
}
