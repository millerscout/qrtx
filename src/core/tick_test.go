package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tickChange = "```change\nname: demo\nstatus: planning\n```\n\n## Tasks\n\n### Phase one\n{: id=\"phase-01\" status=\"accepted\" file=\"phases/01-a.md\"}\n\n## Validate\n\n- [ ] V1.1 `go test ./x` covers S1\n  continuation line\n\n## Wiki\n\n- [ ] wiki box\n\n```\n- [ ] 9.9 fenced\n```\n"

const tickPhase = "# Phase one\n\n- [ ] 1.1 first\n- [ ] 1.2 second\n  continued\n```\n- [ ] 1.3 fenced\n```\n"

func tickFixture(t *testing.T) (root string) {
	t.Helper()
	root = t.TempDir()
	dir := filepath.Join(root, "sdd", "changes", "demo")
	if err := os.MkdirAll(filepath.Join(dir, "phases"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(tickChange), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "phases", "01-a.md"), []byte(tickPhase), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func readTick(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "sdd", "changes", "demo", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestChangeTick(t *testing.T) {
	root := tickFixture(t)

	// S1: both lines are ticked, every other byte stays.
	res, err := TickTasks(root, "demo", []string{"1.2", "V1.1"}, false)
	if err != nil || len(res.Changed) != 2 || len(res.Already) != 0 {
		t.Fatalf("tick: %+v %v", res, err)
	}
	wantChange := strings.Replace(tickChange, "- [ ] V1.1", "- [x] V1.1", 1)
	wantPhase := strings.Replace(tickPhase, "- [ ] 1.2", "- [x] 1.2", 1)
	if got := readTick(t, root, "change.sdd.md"); got != wantChange {
		t.Fatalf("change.sdd.md = %q", got)
	}
	if got := readTick(t, root, "phases/01-a.md"); got != wantPhase {
		t.Fatalf("phase = %q", got)
	}

	// S2: an already ticked id is reported, the others are ticked.
	res, err = TickTasks(root, "demo", []string{"1.2", "1.1"}, false)
	if err != nil || len(res.Already) != 1 || res.Already[0] != "1.2" || len(res.Changed) != 1 || res.Changed[0] != "1.1" {
		t.Fatalf("second tick: %+v %v", res, err)
	}
	// --undo unmarks.
	if _, err = TickTasks(root, "demo", []string{"1.1", "1.2", "V1.1"}, true); err != nil {
		t.Fatal(err)
	}
	if got := readTick(t, root, "change.sdd.md"); got != tickChange {
		t.Fatalf("undo left %q", got)
	}
	if got := readTick(t, root, "phases/01-a.md"); got != tickPhase {
		t.Fatalf("undo left %q", got)
	}

	// S3: an unknown id writes nothing and names the id and the open ids.
	_, err = TickTasks(root, "demo", []string{"1.1", "7.7"}, false)
	if err == nil || !strings.Contains(err.Error(), "7.7") || !strings.Contains(err.Error(), "1.2") {
		t.Fatalf("unknown id error = %v", err)
	}
	if got := readTick(t, root, "phases/01-a.md"); got != tickPhase {
		t.Fatalf("a refused tick wrote: %q", got)
	}

	// S13: wiki and fenced checkboxes are not ids and never change.
	if _, err = TickTasks(root, "demo", []string{"9.9"}, false); err == nil {
		t.Fatal("a fenced id should be unknown")
	}
	if _, err = TickTasks(root, "demo", []string{"1.3"}, false); err == nil {
		t.Fatal("a fenced phase id should be unknown")
	}

	// S3: an id on two lines names both files and writes nothing.
	dup := tickPhase + "- [ ] V1.1 again\n"
	if err = os.WriteFile(filepath.Join(root, "sdd", "changes", "demo", "phases", "01-a.md"), []byte(dup), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = TickTasks(root, "demo", []string{"V1.1"}, false)
	if err == nil || !strings.Contains(err.Error(), "change.sdd.md") || !strings.Contains(err.Error(), "01-a.md") {
		t.Fatalf("duplicate error = %v", err)
	}
	if got := readTick(t, root, "change.sdd.md"); got != tickChange {
		t.Fatalf("a refused tick wrote: %q", got)
	}

	// S3: a phase file the roadmap names but that is missing is an error.
	if err = os.Remove(filepath.Join(root, "sdd", "changes", "demo", "phases", "01-a.md")); err != nil {
		t.Fatal(err)
	}
	_, err = TickTasks(root, "demo", []string{"V1.1"}, false)
	if err == nil || !strings.Contains(err.Error(), "01-a.md") {
		t.Fatalf("missing phase error = %v", err)
	}
}
