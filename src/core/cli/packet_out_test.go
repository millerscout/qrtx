package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// packetRun runs a packet command without and with --out and returns the plain
// output, the --out output and the file it wrote.
func packetRun(t *testing.T, root, sub, name string) (plain, short, file string) {
	t.Helper()
	plain, _ = mustRun(t, "change", sub, "--change", "demo")
	// A path after --out is not taken as the file.
	short, _ = mustRun(t, "change", sub, "--change", "demo", "--out", "elsewhere.md")
	path := filepath.Join(qrtx.StateDir(root), name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("wrote %s (%d bytes)\n", path, len(raw)); !strings.HasPrefix(short, want) {
		t.Fatalf("stdout = %q, want it to start %q", short, want)
	}
	if exists(filepath.Join(root, "elsewhere.md")) {
		t.Fatal("the argument after --out was written")
	}
	return plain, short, string(raw)
}

// brokenStateDir puts a file where the state folder belongs and checks that
// the command fails, names the path and prints nothing.
func brokenStateDir(t *testing.T, root, sub, name string) {
	t.Helper()
	dir := qrtx.StateDir(root)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "not a folder\n")
	out, _, err := run(t, "change", sub, "--change", "demo", "--out")
	if err == nil || out != "" || !strings.Contains(err.Error(), filepath.Join(dir, name)) {
		t.Fatalf("out %q, err %v", out, err)
	}
}

// audit-token-trims S9, S11.
func TestReviewPacketOut(t *testing.T) {
	root := rotationProject(t)
	plain, _, file := packetRun(t, root, "review-packet", "review-demo.md")
	if file != plain || !strings.HasPrefix(plain, "# Review packet: demo") {
		t.Fatalf("file:\n%s\nplain:\n%s", file, plain)
	}

	var out strings.Builder
	pkt := qrtx.ReviewPacket{
		Slug:    "demo",
		Hints:   []qrtx.ReviewHint{{Kind: "clash", Claims: []string{"D1", "S2"}, Text: "they disagree"}},
		Touches: []qrtx.ReviewTouch{{Path: "a.go"}, {Path: "a.go"}, {Path: "b.go", Cited: true}},
	}
	if err := writeReviewPacket(root, pkt, false, &out); err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(out.String(), "\n")
	if rest != "- clash D1,S2 they disagree\nuncited: a.go\n" {
		t.Fatalf("summary = %q", rest)
	}

	if _, _, err := run(t, "change", "review-packet", "--change", "../demo", "--out"); err == nil || !strings.Contains(err.Error(), "invalid change slug") {
		t.Fatalf("a slug with a path: %v", err)
	}
	brokenStateDir(t, root, "review-packet", "review-demo.md")
}

// audit-token-trims S10, S11.
func TestCriticPacketOut(t *testing.T) {
	root := rotationProject(t)
	gitIn(t, root, "branch", "main") // the diff is against it
	plain, short, file := packetRun(t, root, "critic-packet", "critic-demo.md")
	if file != plain || !strings.HasPrefix(plain, "# Critic packet: demo") || strings.Count(short, "\n") != 1 {
		t.Fatalf("stdout %q, file:\n%s\nplain:\n%s", short, file, plain)
	}

	var out strings.Builder
	if err := writeCriticPacket(root, qrtx.CriticPacket{Slug: "demo", Truncated: true}, false, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), " bytes)\ndiff truncated\n") {
		t.Fatalf("summary = %q", out.String())
	}
	brokenStateDir(t, root, "critic-packet", "critic-demo.md")
}
