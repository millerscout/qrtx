package qrtx

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractValidateCommand(t *testing.T) {
	cmd, skip, err := extractValidateCommand("V1.1 `go test ./internal/sdd/ -run TestFoo`")
	if err != nil || skip || cmd != "go test ./internal/sdd/ -run TestFoo" {
		t.Fatalf("got cmd=%q skip=%v err=%v", cmd, skip, err)
	}
	_, skip, err = extractValidateCommand("V1.2 manual: read diff")
	if err != nil || !skip {
		t.Fatalf("manual skip=%v err=%v", skip, err)
	}
	_, _, err = extractValidateCommand("V1.1 (TBD — e.g. go test)")
	if err == nil {
		t.Fatal("expected template error")
	}
}

func TestAllowedValidateCommand(t *testing.T) {
	if !allowedValidateCommand("go test ./internal/sdd/ -count=1", false, nil) {
		t.Fatal("go test should be allowed")
	}
	if allowedValidateCommand("rm -rf /", false, nil) {
		t.Fatal("rm should be rejected")
	}
	if !allowedValidateCommand("rm -rf /", true, nil) {
		t.Fatal("escape hatch should allow")
	}
	for _, c := range []string{"qrtx change verify --change x", "./qrtx change verify --change x"} {
		if !allowedValidateCommand(c, false, nil) {
			t.Fatalf("%q should be allowed", c)
		}
	}
	for _, c := range []string{"sdd change verify --change x", "./sdd change verify --change x", "SDD_REPO=. sdd change verify --change x"} {
		if allowedValidateCommand(c, false, nil) {
			t.Fatalf("%q should be rejected", c)
		}
	}
	if !allowedValidateCommand("sdd change verify --change x", false, []string{"sdd "}) {
		t.Fatal("validate_allow should allow sdd")
	}
	os.Unsetenv(EnvRunValidate)
}

// S2, S3, S4, S5, S10, S11: what counts as one plain command.
func TestShellOperator(t *testing.T) {
	plain := []string{
		"go test ./src/core -run 'TestA|TestB' -count=1",
		"go test ./src/core -run '^$' -count=1",
		`go test ./src/core -run "TestA|TestB"`,
		`grep -n "a\|b" docs/x.md`,
		"FOO=1 QRTX_X=a go test ./x",
		"go test ./x -run=A -v",
		`go test ./x -run A\;B`,
		"go test ./x '\\' -count=1",
		"go test ./x 'a;b && c $(d) `e`'",
		`go test ./x "a;b && c"`,
		"go test -run '^TestA$' ./x",
	}
	for _, c := range plain {
		if got := shellOperator(c); got != "" {
			t.Errorf("%q should be plain, got %q", c, got)
		}
	}
	refused := []struct{ cmd, want string }{
		{"go test ./x ; touch m", "`;`"},
		{"go test ./x;touch m", "`;`"},
		{"go test ./x && go vet ./x", "`&&`"},
		{"go test ./x || true", "`||`"},
		{"go test ./x | cat", "`|`"},
		{"go test ./x &", "`&`"},
		{"go test ./x > out", "`>`"},
		{"go test ./x 2>&1", "`>`"},
		{"go test ./x < in", "`<`"},
		{"go test ./x <<EOF", "`<`"},
		{"go test ./x\ntouch m", "newline"},
		{"go test ./x $(touch m)", "`$(`"},
		{"go test ./x `touch m`", "backtick"},
		{`go test ./x "$(touch m)"`, "`$(`"},
		{"go test ./x \"`touch m`\"", "backtick"},
		{"X=$(touch m) go test ./x", "`$(`"},
		{"go test ./x <(echo a)", "`<(`"},
		{"go test ./x >(cat)", "`>(`"},
		{"go test ./x '\\'; touch m ''", "`;`"},
		{"go test ./x $'a'", "`$'`"},
		{`go test ./x $"a"`, "`$\"`"},
		{"go test ./x 'a", "not closed"},
		{`go test ./x "a`, "not closed"},
	}
	for _, c := range refused {
		if got := shellOperator(c.cmd); got == "" || !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want a reason with %q", c.cmd, got, c.want)
		}
	}
}

// S1, S4, S7, S8, S9, S12: run-validate and evidence record refuse a line that
// is not one plain command, run nothing, and write no evidence.
func TestValidateCommandRefusals(t *testing.T) {
	cases := []struct{ name, tmpl, want string }{
		{"semicolon", "go test ./nothing ; touch MARK", "`;`"},
		{"and", "go test ./nothing && touch MARK", "`&&`"},
		{"assignment substitution", "X=$(touch MARK) go test ./nothing", "`$(`"},
		{"single quote backslash", "go test ./nothing '\\'; touch MARK ''", "`;`"},
	}
	for _, c := range cases {
		t.Run("run-validate refuses "+c.name, func(t *testing.T) {
			mark := filepath.Join(t.TempDir(), "marker")
			cmd := strings.ReplaceAll(c.tmpl, "MARK", mark)
			root := evidenceRepo(t, strings.Replace(evidenceManifest, "`true` covers S1", "`"+cmd+"` covers S1", 1))
			t.Setenv(EnvRunValidate, "")
			err := RunValidateTasks(root, "ev", &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "its own Validate line") {
				t.Fatalf("err = %v", err)
			}
			if _, serr := os.Stat(mark); !os.IsNotExist(serr) {
				t.Fatal("the second command ran")
			}
			noEvidenceFolder(t, root)
		})
		t.Run("evidence record refuses "+c.name, func(t *testing.T) {
			mark := filepath.Join(t.TempDir(), "marker")
			root := evidenceRepo(t, evidenceManifest)
			t.Setenv(EnvRunValidate, "")
			_, err := RecordEvidence(root, "ev", "S1", strings.ReplaceAll(c.tmpl, "MARK", mark), "", os.Stderr, os.Stderr)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v", err)
			}
			if _, serr := os.Stat(mark); !os.IsNotExist(serr) {
				t.Fatal("the second command ran")
			}
			noEvidenceFolder(t, root)
		})
	}

	t.Run("the escape variable still runs them", func(t *testing.T) {
		mark := filepath.Join(t.TempDir(), "marker")
		root := evidenceRepo(t, evidenceManifest) // sets QRTX_RUN_VALIDATE=1
		if _, err := RecordEvidence(root, "ev", "S1", "go test ./nothing ; touch "+mark, "", os.Stderr, os.Stderr); err != nil {
			t.Fatalf("err = %v", err)
		}
		if _, serr := os.Stat(mark); serr != nil {
			t.Fatal("the command did not run under the escape variable")
		}
	})

	t.Run("a prefix miss keeps its wording", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		t.Setenv(EnvRunValidate, "")
		_, err := RecordEvidence(root, "ev", "S1", "echo hi", "", os.Stderr, os.Stderr)
		want := "command not allowlisted (set " + EnvRunValidate + "=1 to override): echo hi"
		if err == nil || err.Error() != want {
			t.Fatalf("err = %v, want %q", err, want)
		}
	})

	t.Run("a refusal does not print a leading assignment value", func(t *testing.T) {
		root := evidenceRepo(t, evidenceManifest)
		t.Setenv(EnvRunValidate, "")
		_, err := RecordEvidence(root, "ev", "S1", "TOKEN=abcsecret go test ./x ; true", "", os.Stderr, os.Stderr)
		if err == nil || strings.Contains(err.Error(), "abcsecret") || !strings.Contains(err.Error(), "TOKEN=<value>") {
			t.Fatalf("err = %v", err)
		}
		manifest := strings.Replace(evidenceManifest, "`true` covers S1", "`TOKEN=abcsecret echo hi` covers S1", 1)
		root = evidenceRepo(t, manifest)
		t.Setenv(EnvRunValidate, "")
		err = RunValidateTasks(root, "ev", &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || strings.Contains(err.Error(), "abcsecret") || !strings.Contains(err.Error(), "TOKEN=<value>") {
			t.Fatalf("run-validate err = %v", err)
		}
	})
}

func TestAllowedValidateCommandRepoPrefixes(t *testing.T) {
	extra := []string{"scripts/check.sh"}
	if !allowedValidateCommand("scripts/check.sh --quick", false, extra) || allowedValidateCommand("scripts/check.sh --quick; other", false, extra) || allowedValidateCommand("scripts/check.sh --quick && other", false, extra) {
		t.Fatal("a validate_allow prefix admits a plain command and not a chain")
	}
	if allowedValidateCommand("scripts/check.sh --quick", false, nil) {
		t.Fatal("unlisted script should be rejected")
	}
	if !allowedValidateCommand("scripts/check.sh --quick", false, extra) {
		t.Fatal("validate_allow prefix should be allowed")
	}
	if !allowedValidateCommand("FOO=1 scripts/check.sh", false, extra) {
		t.Fatal("env prefix should be stripped before matching")
	}
}

func TestLoadRepoConfig(t *testing.T) {
	root := t.TempDir()
	cfg, err := LoadRepoConfig(root)
	if err != nil || cfg.QuickCheck != "" || len(cfg.ValidateAllow) != 0 {
		t.Fatalf("missing file: %+v %v", cfg, err)
	}
	body := "validate_allow:\n  - scripts/check.sh\nquick_check: bash scripts/check.sh --quick\n"
	if err := os.WriteFile(root+"/"+RepoConfigFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadRepoConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QuickCheck != "bash scripts/check.sh --quick" || len(cfg.ValidateAllow) != 1 {
		t.Fatalf("cfg %+v", cfg)
	}
	if err := os.WriteFile(root+"/"+RepoConfigFile, []byte("validate_allow: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRepoConfig(root); err == nil {
		t.Fatal("bad yaml should error")
	}
}

func TestRunValidateTasksSkipsManual(t *testing.T) {
	root := t.TempDir()
	slug := "run-val-manual"
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, slug)
	raw, _ := os.ReadFile(path)
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "User goal.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- Done.", 1)
	text = RemovePlaceholderSpecSections(text) // legacy manifest: no spec sections
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [ ] V1.1 manual: operator confirms", 1)
	text = strings.Replace(text, "- [ ] V1.2 (optional) golden row in scripts/fixtures/ if behavior is user-visible", "", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := RunValidateTasks(root, slug, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "skipped=1") {
		t.Fatalf("out=%q errOut=%q", out.String(), errOut.String())
	}
}

func TestRunValidateTasksRejectsDisallowed(t *testing.T) {
	root := t.TempDir()
	slug := "run-val-bad"
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, slug)
	raw, _ := os.ReadFile(path)
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "User goal.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- Done.", 1)
	text = RemovePlaceholderSpecSections(text) // legacy manifest: no spec sections
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [ ] V1.1 `curl http://evil`", 1)
	text = strings.Replace(text, "- [ ] V1.2 (optional) golden row in scripts/fixtures/ if behavior is user-visible", "", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	err := RunValidateTasks(root, slug, os.Stdout, os.Stderr)
	if err == nil || !strings.Contains(err.Error(), "allowlisted") {
		t.Fatalf("err=%v", err)
	}
}

func TestFinishProposeFailsOnScaffold(t *testing.T) {
	root := t.TempDir()
	slug := "finish-bad"
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	err := FinishPropose(root, slug, &out, &errOut)
	if err == nil {
		t.Fatal("expected verify failure")
	}
}

func TestFinishProposeOK(t *testing.T) {
	root := t.TempDir()
	slug := "finish-ok"
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, slug)
	raw, _ := os.ReadFile(path)
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "Fix the comment in internal/sdd/finish.go.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- Verify passes.", 1)
	text = RemovePlaceholderSpecSections(text) // legacy manifest: no spec sections
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [x] V1.1 go test ./internal/sdd/", 1)
	text = strings.Replace(text, "- [ ] V1.2 (optional) golden row in scripts/fixtures/ if behavior is user-visible", "- [x] V1.2 manual: ok", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(root, "sdd"), 0o755)
	var out, errOut bytes.Buffer
	if err := FinishPropose(root, slug, &out, &errOut); err != nil {
		t.Fatalf("FinishPropose: %v stderr=%s", err, errOut.String())
	}
	if !strings.Contains(out.String(), `"score"`) {
		t.Fatalf("out=%s", out.String())
	}
}

func TestFinishProposePhases(t *testing.T) {
	prevR, prevE := queryRelatedHits, queryEmbeddingHits
	t.Cleanup(func() {
		queryRelatedHits = prevR
		queryEmbeddingHits = prevE
	})
	queryRelatedHits = func(string, string, int) []CodeHit { return nil }
	queryEmbeddingHits = func(string, string, int) []CodeHit { return nil }

	root := t.TempDir()
	if err := NewChange(root, "phase-context"); err != nil {
		t.Fatal(err)
	}
	writeProposeFixture(t, root, "phase-context", "Related queries return nothing", "- One check.", "### Phase One\n- [ ] 1.1 a\n- [ ] 1.2 b\n- [ ] 1.3 c\n- [ ] 1.4 d\n")
	var out, errOut bytes.Buffer
	err := FinishPropose(root, "phase-context", &out, &errOut)
	if err != nil {
		t.Fatalf("four tasks: %v stderr=%s out=%s", err, errOut.String(), out.String())
	}
	if !strings.Contains(out.String(), `"score"`) {
		t.Fatalf("score JSON missing: %s", out.String())
	}

	if err := NewChange(root, "phase-ready"); err != nil {
		t.Fatal(err)
	}
	writeProposeFixture(t, root, "phase-ready", "Related queries return nothing", "- One check.", "### Phase One\n- [x] 1.1 Done\n")
	out.Reset()
	errOut.Reset()
	if err := FinishPropose(root, "phase-ready", &out, &errOut); err != nil {
		t.Fatalf("ready: %v stderr=%s out=%s", err, errOut.String(), out.String())
	}
	if !strings.Contains(out.String(), `"score"`) {
		t.Fatalf("ready score missing: %s", out.String())
	}

	if err := NewChange(root, "phase-simple"); err != nil {
		t.Fatal(err)
	}
	writeProposeFixture(t, root, "phase-simple", "Fix the comment in internal/sdd/finish.go.", "- One check.", "- [x] 1.1 Done\n")
	out.Reset()
	errOut.Reset()
	if err := FinishPropose(root, "phase-simple", &out, &errOut); err != nil {
		t.Fatalf("simple: %v stderr=%s out=%s", err, errOut.String(), out.String())
	}
}

func writeProposeFixture(t *testing.T, root, slug, request, acceptance, tasks string) {
	t.Helper()
	path := changeFilePath(root, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", request, 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", acceptance, 1)
	text = RemovePlaceholderSpecSections(text) // legacy manifest: no spec sections
	text = strings.Replace(text, "- [ ] 1.1 First implementation task", strings.TrimRight(tasks, "\n"), 1)
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [x] V1.1 manual: ok", 1)
	text = strings.Replace(text, "- [ ] V1.2 (optional) golden row in scripts/fixtures/ if behavior is user-visible", "", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// diffCheckRepo makes the specManifest change a git repository on a feature
// branch, with its manifest committed on main.
func diffCheckRepo(t *testing.T) (root, slug string) {
	t.Helper()
	root, slug = specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x` covers S1,S2")
	writeT(t, root, ".sdd.yaml", "# test\n")
	gitT(t, root, "init", "-q", "-b", "main")
	gitT(t, root, "add", ".")
	gitT(t, root, "commit", "-q", "-m", "base")
	gitT(t, root, "checkout", "-q", "-b", "feature")
	return root, slug
}

func TestFinishApplyDiff(t *testing.T) {
	// S9: not a git repository, one skip line and no failure.
	root, slug := specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x` covers S1,S2")
	var stderr bytes.Buffer
	if err := FinishApply(root, slug, io.Discard, &stderr); err != nil || !strings.Contains(stderr.String(), "diff check: skipped (not a git repository)") {
		t.Fatalf("non-git: err %v stderr %q", err, stderr.String())
	}

	// S9: nothing changed against the default branch.
	root, slug = diffCheckRepo(t)
	stderr.Reset()
	if err := FinishApply(root, slug, io.Discard, &stderr); err != nil || !strings.Contains(stderr.String(), "diff check: skipped (no changes against main)") {
		t.Fatalf("clean: err %v stderr %q", err, stderr.String())
	}

	// S7: warn is the default; both directions print and the exit stays 0.
	writeT(t, root, "b.go", "package b\n")
	editManifest(t, root, slug, func(s string) string {
		return strings.Replace(s, "- [ ] 1.1 Add the list command", "- [x] 1.1 Add the list command in `a.go`", 1)
	})
	stderr.Reset()
	if err := FinishApply(root, slug, io.Discard, &stderr); err != nil {
		t.Fatalf("warn: %v", err)
	}
	for _, want := range []string{"warning: diff check: task 1.1 is ticked and names a.go", "warning: diff check: b.go changed but no task names it"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("warn: missing %q in %q", want, stderr.String())
		}
	}

	// S7: fail returns the findings as an error.
	writeT(t, root, ".sdd.yaml", "diff_check: fail\n")
	err := FinishApply(root, slug, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "diff check:") || !strings.Contains(err.Error(), "b.go changed but no task names it") {
		t.Fatalf("fail: %v", err)
	}

	// S7: off runs no diff check at all, and an unknown value is refused.
	writeT(t, root, ".sdd.yaml", "diff_check: off\n")
	stderr.Reset()
	if err := FinishApply(root, slug, io.Discard, &stderr); err != nil || strings.Contains(stderr.String(), "diff check") {
		t.Fatalf("off: err %v stderr %q", err, stderr.String())
	}
	writeT(t, root, ".sdd.yaml", "diff_check: loud\n")
	if err := FinishApply(root, slug, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "diff_check must be warn, fail or off") {
		t.Fatalf("bad value: %v", err)
	}

	// S10: when the diff and the tasks agree, nothing new is printed.
	writeT(t, root, ".sdd.yaml", "# test\n")
	editManifest(t, root, slug, func(s string) string {
		return strings.Replace(s, "in `a.go`", "in `b.go`", 1)
	})
	var out bytes.Buffer
	stderr.Reset()
	if err := FinishApply(root, slug, &out, &stderr); err != nil || strings.Contains(stderr.String(), "diff check") {
		t.Fatalf("agree: err %v stderr %q", err, stderr.String())
	}
}

// S1-S4, S7: `## Gaps` is validated when present and ignored when absent.
func TestGapsValidate(t *testing.T) {
	cases := []struct {
		name    string
		section string
		want    string
	}{
		{"absent", "", ""},
		{"finding", "## Gaps\n\n- G1 Scenarios no case for an empty input → applied: added S9\n", ""},
		{"deferred finding", "## Gaps\n\n- G1 Deferred a mechanical hint → deferred: propose-gap-packet\n", ""},
		{"none", "## Gaps\n\n- None: re-read every section, no finding\n", ""},
		{"no arrow", "## Gaps\n\n- G1 Scenarios no case for an empty input\n", "needs `→ applied`"},
		{"no kind", "## Gaps\n\n- G1 Scenarios no case → fixed it\n", "needs `→ applied`"},
		{"none lookalike", "## Gaps\n\n- nonce check → applied: x\n", "must start with G<n>"},
		{"no id", "## Gaps\n\n- Scenarios no case → applied: x\n", "must start with G<n>"},
		{"placeholder", "## Gaps\n\n- (TBD — record the findings)\n", "still contains TBD"},
		{"empty", "## Gaps\n\n", "no bullet"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateGapsSection("s", "## Review\n\n- None: x\n\n"+c.section)
			if c.want == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

// S1, S3: a bad `## Gaps` line fails finish-propose and names the line; a good one passes.
func TestGapsFinish(t *testing.T) {
	root := t.TempDir()
	slug := "gaps-finish"
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, slug)
	raw, _ := os.ReadFile(path)
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "Fix the comment in internal/sdd/finish.go.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- Verify passes.", 1)
	text = RemovePlaceholderSpecSections(text)
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [x] V1.1 go test ./internal/sdd/", 1)
	text = strings.Replace(text, "- [ ] V1.2 (optional) golden row in scripts/fixtures/ if behavior is user-visible", "- [x] V1.2 manual: ok", 1)
	_ = os.MkdirAll(filepath.Join(root, "sdd"), 0o755)
	run := func(gaps string) (string, error) {
		if err := os.WriteFile(path, []byte(text+"\n"+gaps), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		err := FinishPropose(root, slug, &out, &errOut)
		return errOut.String(), err
	}
	// S6 through the pipeline: the fixture is in the simple band, so no warning.
	if errText, err := run(""); err != nil || strings.Contains(errText, "gap check") {
		t.Fatalf("simple band without Gaps: err = %v, stderr = %q", err, errText)
	}
	if _, err := run("## Gaps\n\n- G1 Tasks no check for the empty case → applied: added a task\n"); err != nil {
		t.Fatalf("valid Gaps: %v", err)
	}
	_, err := run("## Gaps\n\n- G1 Tasks no check for the empty case\n")
	if err == nil || !strings.Contains(err.Error(), "G1 Tasks no check for the empty case") {
		t.Fatalf("bad line: err = %v, want it to name the line", err)
	}
	_, err = run("## Gaps\n\n- (TBD)\n")
	if err == nil || !strings.Contains(err.Error(), "record each finding") {
		t.Fatalf("placeholder: err = %v", err)
	}
}

// S5, S6: the warning appears for a plan without `## Gaps` outside the simple band.
func TestGapsWarning(t *testing.T) {
	simple := "## User request\n\nFix the comment in internal/sdd/finish.go.\n\n## Acceptance\n\n- Verify passes.\n"
	if w := gapCheckWarning(simple, false); w != "" {
		t.Fatalf("simple band warned: %q", w)
	}
	broad := "## User request\n\nMake the planner stop losing the answers of the user.\n\n## Acceptance\n\n- The answers stay.\n"
	if w := gapCheckWarning(broad, false); !strings.Contains(w, "gap check not recorded") {
		t.Fatalf("broad plan: warning = %q", w)
	}
	if w := gapCheckWarning(broad+"\n## Gaps\n\n- None: checked\n", false); w != "" {
		t.Fatalf("recorded plan warned: %q", w)
	}
}

// A scaffold placeholder in `## Gaps` is dropped by an automated propose, as for Review.
func TestGapsRemovePlaceholder(t *testing.T) {
	text := "## Review\n\n- None: x\n\n## Gaps\n\n- (TBD — record the findings)\n"
	got := RemovePlaceholderSpecSections(text)
	if strings.Contains(got, "## Gaps") || !strings.Contains(got, "## Review") {
		t.Fatalf("got %q", got)
	}
}

// proposeFaultPlan writes a context-band plan whose tasks name ungrounded
// tokens, with a constitution rule file and one bad Constitution line.
func proposeFaultPlan(t *testing.T, root, slug string, tasks []string, constitution, review string) {
	t.Helper()
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	writeProposeFixture(t, root, slug, "Related queries return nothing", "- One check.", "### Phase One\n"+strings.Join(tasks, "\n")+"\n")
	writeFile(t, root, DefaultConstitutionFile, "# C\n\n## Rule 1: Tests before code\n")
	path := changeFilePath(root, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw) + "\n## Constitution\n\n" + constitution + "\n\n## Review\n\n" + review + "\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFinishProposeAllFaults(t *testing.T) {
	prevR, prevE := queryRelatedHits, queryEmbeddingHits
	t.Cleanup(func() {
		queryRelatedHits = prevR
		queryEmbeddingHits = prevE
	})
	queryRelatedHits = func(string, string, int) []CodeHit { return nil }
	queryEmbeddingHits = func(string, string, int) []CodeHit { return nil }

	// S1: three ungrounded tasks, a Constitution line naming no rule and a bad
	// review line fail in one run, all named.
	root := t.TempDir()
	proposeFaultPlan(t, root, "many", []string{
		"- [ ] 1.1 edit `src/nowhere/alpha.go` now",
		"- [ ] 1.2 edit `src/nowhere/beta.go` now",
		"- [ ] 1.3 edit `src/nowhere/gamma.go` now",
	}, "- C1 Rule 9 → whatever", "- R1 no arrow here")
	var out, errOut bytes.Buffer
	err := FinishPropose(root, "many", &out, &errOut)
	if err == nil {
		t.Fatalf("want faults, out=%s", out.String())
	}
	for _, want := range []string{"alpha.go", "beta.go", "gamma.go", "names no rule", "review finding needs"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}

	// S1: an unanswered review hint is listed next to another review fault.
	hintRoot, hintSlug := reviewManifest(t, revAcceptance, revScenarios, revDecisions, revRisks, "- Finding: A1 vs code → D2\n- None: looked at everything")
	var hintTexts []string
	for _, f := range manifestFaults(hintRoot, hintSlug) {
		hintTexts = append(hintTexts, f.Error())
	}
	joined := strings.Join(hintTexts, "\n")
	if !strings.Contains(joined, "review hint not answered") || !strings.Contains(joined, "must start with R<n>") {
		t.Errorf("want the hint and the bad id together, got:\n%s", joined)
	}

	// S2: more than 25 faults list the first 25 and a count.
	var tasks []string
	for i := 1; i <= 30; i++ {
		tasks = append(tasks, fmt.Sprintf("- [ ] 1.%d edit `src/nowhere/f%d.go` now", i, i))
	}
	root = t.TempDir()
	proposeFaultPlan(t, root, "cap", tasks, "- C1 Rule 1 → ok", "- None: checked")
	err = FinishPropose(root, "cap", io.Discard, io.Discard)
	if err == nil {
		t.Fatal("want faults")
	}
	lines := strings.Split(err.Error(), "\n")
	if len(lines) != 26 || lines[25] != "… and 5 more" {
		t.Fatalf("got %d lines, last %q\n%v", len(lines), lines[len(lines)-1], err)
	}

	// S3: one fault keeps its single line.
	root = t.TempDir()
	proposeFaultPlan(t, root, "one", []string{"- [ ] 1.1 edit `src/nowhere/alpha.go` now"}, "- C1 Rule 1 → ok", "- None: checked")
	out.Reset()
	err = FinishPropose(root, "one", &out, io.Discard)
	if err == nil || strings.Contains(err.Error(), "\n") || !strings.HasPrefix(err.Error(), "phases: context plan is not ready: grounded") {
		t.Fatalf("one fault: %v", err)
	}
	if !strings.Contains(out.String(), "qrtx change verify: OK") {
		t.Errorf("verify line missing: %q", out.String())
	}

	// S5: ValidateChangeManifest reports the first fault only.
	root = t.TempDir()
	if err := NewChange(root, "two"); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, "two")
	raw, _ := os.ReadFile(path)
	text := strings.Replace(string(raw), "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "Fix it.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- One check.", 1)
	text = RemovePlaceholderSpecSections(text) + "\n## Review\n\n- R1 no arrow\n- R2 no arrow either\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if faults := manifestFaults(root, "two"); len(faults) < 2 {
		t.Fatalf("want two faults, got %v", faults)
	}
	err = ValidateChangeManifest(root, "two")
	if err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), "R1") || strings.Contains(err.Error(), "R2") {
		t.Fatalf("first fault only: %v", err)
	}
}

// S11: finish-propose on a change that links a card, mirror off and no
// overlap, makes no tracker call.
func TestFinishProposeNoTrackerCall(t *testing.T) {
	prevR, prevE := queryRelatedHits, queryEmbeddingHits
	t.Cleanup(func() {
		queryRelatedHits = prevR
		queryEmbeddingHits = prevE
	})
	queryRelatedHits = func(string, string, int) []CodeHit { return nil }
	queryEmbeddingHits = func(string, string, int) []CodeHit { return nil }

	root, dir := fakeRepo(t, "")
	if err := NewChange(root, "linked"); err != nil {
		t.Fatal(err)
	}
	writeProposeFixture(t, root, "linked", "Fix the comment in internal/sdd/finish.go.", "- One check.", "- [x] 1.1 Done\n")
	path := changeFilePath(root, "linked")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(raw), "packages: []\n", "packages: []\nissues: [\"fake:F-1\"]\n", 1)
	if text == string(raw) {
		t.Fatalf("no issues line to link in:\n%s", raw)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := FinishPropose(root, "linked", &out, &errOut); err != nil {
		t.Fatalf("FinishPropose: %v stderr=%s", err, errOut.String())
	}
	if log := fakeLog(dir); len(log) != 0 {
		t.Fatalf("tracker was called: %v", log)
	}
}
