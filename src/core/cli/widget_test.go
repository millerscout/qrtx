package cli

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
)

const (
	kUp    = "\x1b[A"
	kDown  = "\x1b[B"
	kLeft  = "\x1b[D"
	kEnter = "\r"
	kCtrlC = "\x03"
	kBack  = "\x7f"
)

func keys(t *testing.T, f *field, input string) outcome {
	t.Helper()
	r := bufio.NewReader(strings.NewReader(input))
	o := outMore
	for o == outMore {
		k, err := readKey(r)
		if err != nil {
			return outMore
		}
		o = f.handle(k)
	}
	return o
}

func TestWidgetReadKey(t *testing.T) {
	for in, want := range map[string]keyKind{
		kUp: keyUp, kDown: keyDown, kLeft: keyLeft, "\x1bOA": keyUp, "\x1b[1;5B": keyDown, "\x1b[C": keyOther,
		kEnter: keyEnter, "\n": keyEnter, kCtrlC: keyCancel, "\x04": keyCancel, kBack: keyBackspace, "\b": keyBackspace,
		"\x1b": keyEsc, "\t": keyOther, "é": keyRune,
	} {
		k, err := readKey(bufio.NewReader(strings.NewReader(in)))
		if err != nil || k.kind != want {
			t.Errorf("%q: got %v %v, want %v", in, k.kind, err, want)
		}
	}
}

func three() []row {
	return []row{{label: "one", value: "1"}, {label: "two", value: "2"}, {label: "three", value: "3"}}
}

// S2: up, down and Enter; the highlight stops at the ends.
func TestWidgetList(t *testing.T) {
	for in, want := range map[string]string{
		kEnter: "1", kUp + kUp + kEnter: "1", kDown + kEnter: "2", strings.Repeat(kDown, 5) + kEnter: "3",
		kDown + kDown + kUp + kEnter: "2", "x" + kEnter: "1",
	} {
		f := &field{rows: three()}
		if o := keys(t, f, in); o != outDone || f.value() != want {
			t.Errorf("%q: %v %q, want %q", in, o, f.value(), want)
		}
	}
	if o := keys(t, &field{rows: three()}, kLeft+kCtrlC); o != outCancel {
		t.Fatalf("left on the first step: %v", o)
	}
	if o := keys(t, &field{rows: three(), canBack: true}, kLeft); o != outBack {
		t.Fatalf("left: %v", o)
	}
	if o := keys(t, &field{rows: three()}, "\x1b"); o != outCancel {
		t.Fatalf("esc: %v", o)
	}
}

// S2: a long list scrolls, a wide row is cut and control characters in names
// are not printed.
func TestWidgetScrollAndCut(t *testing.T) {
	f := &field{title: strings.Repeat("a long question ", 6), canBack: true}
	for range 50 {
		f.rows = append(f.rows, row{label: "name\x1b[2J\u202e" + strings.Repeat("w", 100) + "漢字漢字", value: "v"})
	}
	f.rows[49].label = "last"
	check := func() string {
		lines := f.lines(30, 10)
		if len(lines) > 10 {
			t.Fatalf("%d lines on a screen of 10:\n%s", len(lines), strings.Join(lines, "\n"))
		}
		for _, l := range lines {
			if cellWidth(l) > 29 || strings.ContainsAny(l, "\x1b\u202e\r\n") {
				t.Fatalf("line %q (%d cells)", l, cellWidth(l))
			}
		}
		return strings.Join(lines, "\n")
	}
	if out := check(); strings.Contains(out, "last") || !strings.Contains(out, "below") {
		t.Fatalf("top:\n%s", out)
	}
	for range 60 {
		f.handle(key{kind: keyDown})
	}
	if out := check(); !strings.Contains(out, "> last") || !strings.Contains(out, "0 below") {
		t.Fatalf("bottom:\n%s", out)
	}
}

// S2: wide symbols take two columns, so a cut row does not wrap.
func TestWidgetWideSymbols(t *testing.T) {
	for _, r := range "✅⭐⌚⚡🚀漢Ａ" {
		if got := runeCells(r); got != 2 {
			t.Errorf("%q: %d cells", r, got)
		}
	}
	for _, r := range "aé─→" {
		if got := runeCells(r); got != 1 {
			t.Errorf("%q: %d cells", r, got)
		}
	}
	if got := cut(strings.Repeat("✅", 20), 9); cellWidth(got) != 8 {
		t.Fatalf("%q", got)
	}
}

// S12: the signals that end the process restore the terminal, SIGQUIT too.
func TestWidgetRestoreSignals(t *testing.T) {
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if !slices.Contains(restoreSignals, s) {
			t.Errorf("%v is not restored on", s)
		}
	}
}

// S3: typing narrows to the rows holding every word, Backspace widens it, no
// match says so and the typed-id row stays.
func TestWidgetFilter(t *testing.T) {
	f := &field{filter: true, noun: "project", rows: []row{
		{label: "Acme / fake", value: "proj1"}, {label: "Beta / Billing", value: "proj2"}, {label: "Beta / Reports", value: "proj3"},
		{label: "type the id by hand", always: true},
	}}
	keys(t, f, "beta bill")
	if got := f.visible(); len(got) != 2 || got[0] != 1 {
		t.Fatalf("visible: %v", got)
	}
	keys(t, f, "zz")
	out := strings.Join(f.lines(80, 24), "\n")
	if !strings.Contains(out, `no project matches "beta billzz"`) || !strings.Contains(out, "> type the id by hand") {
		t.Fatalf("no match:\n%s", out)
	}
	keys(t, f, kBack+kBack+kBack+kBack+kBack)
	if got := f.visible(); len(got) != 3 {
		t.Fatalf("widened: %v (query %q)", got, string(f.query))
	}
	if o := keys(t, f, kDown+kEnter); o != outDone || f.value() != "proj3" {
		t.Fatalf("picked %q", f.value())
	}
}

func TestWidgetText(t *testing.T) {
	f := &field{title: "URL", canBack: true}
	// Left leaves typed text alone and goes back only from an empty field.
	if o := keys(t, f, "ab"+kLeft); o != outMore || string(f.text) != "ab" {
		t.Fatalf("%v %q", o, string(f.text))
	}
	if o := keys(t, f, kBack+kBack+kBack+kLeft); o != outBack {
		t.Fatalf("back: %v", o)
	}
	f = &field{def: "old"}
	if o := keys(t, f, kEnter); o != outDone || f.value() != "old" {
		t.Fatalf("default: %q", f.value())
	}
	f = &field{check: func(v string) error {
		if v != "7" {
			return errors.New("not seven")
		}
		return nil
	}}
	if o := keys(t, f, "8"+kEnter); o != outMore || !strings.Contains(strings.Join(f.lines(80, 24), "\n"), "not seven") {
		t.Fatalf("refusal: %v", o)
	}
	if o := keys(t, f, kBack+"7"+kEnter); o != outDone || f.value() != "7" {
		t.Fatalf("%q", f.value())
	}
}

// S1: only a real terminal runs the wizard. The positive case needs one and is
// checked by hand (V1.4).
func TestWidgetCapable(t *testing.T) {
	if terminalCapable(&bytes.Buffer{}) {
		t.Fatal("a buffer is not a terminal")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if terminalCapable(w) {
		t.Fatal("a pipe is not a terminal")
	}
}
