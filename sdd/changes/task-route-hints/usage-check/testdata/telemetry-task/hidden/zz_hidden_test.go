package ledger

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestHiddenParse(t *testing.T) {
	got, err := Parse(strings.NewReader("# c\n\n  # d\n2024-02-29\tassets:bank  -12.5   rent  and more \n2024-03-01 income 7\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{"2024-02-29", "assets:bank", -1250, "rent  and more"}, {"2024-03-01", "income", 700, ""}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %#v", got)
	}
	for _, bad := range []string{"2023-02-29 a 1", "2024-01-01 a 1.234", "2024-01-01 a:: 1", "2024-01-01 a +1", "2024-01-01 a 1.", "2024-01-01 a .5", "2024-01-01 a", "2024-01-01 a 92233720368547758.08", "2024-1-01 a 1"} {
		_, err := Parse(strings.NewReader("# x\n" + bad + "\n"))
		if err == nil || !strings.HasPrefix(err.Error(), "line 2:") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestHiddenFormatAndRollup(t *testing.T) {
	for v, s := range map[int64]string{0: "0.00", -5: "-0.05", 1230: "12.30", math.MinInt64: "-92233720368547758.08", math.MaxInt64: "92233720368547758.07"} {
		if got := Format(v); got != s {
			t.Errorf("Format(%d) = %q, want %q", v, got, s)
		}
	}
	in := Balances([]Entry{{Account: "a:b:c", Amount: 1}, {Account: "a:b", Amount: 10}, {Account: "a:d", Amount: 100}, {Account: "a:b:c", Amount: 1}})
	out := Rollup(in)
	if len(in) != 3 || in["a:b"] != 10 || out["a"] != 112 || out["a:b"] != 12 || out["a:b:c"] != 2 || out["a:d"] != 100 || len(out) != 4 {
		t.Fatalf("in %v out %v", in, out)
	}
}

func TestHiddenStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "j")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("Open created the file")
	}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.Append(Entry{"2024-01-02", "a:b", int64(i), "m n"}); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	before, _ := os.ReadFile(path)
	for _, bad := range []Entry{{"2024-13-01", "a", 1, ""}, {"2024-01-01", "", 1, ""}, {"2024-01-01", "a b", 1, ""}, {"2024-01-01", "a", 1, "x\ny"}, {"2024-01-01", "a", 1, " x"}} {
		if s.Append(bad) == nil {
			t.Errorf("accepted %#v", bad)
		}
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) || len(s.Entries()) != 40 {
		t.Fatal("rejected entry changed state")
	}
	c := s.Entries()
	c[0].Account = "zzz"
	if s.Entries()[0].Account != "a:b" {
		t.Fatal("Entries is not a copy")
	}
	again, err := Open(path)
	if err != nil || len(again.Entries()) != 40 || Balances(again.Entries())["a:b"] != 780 {
		t.Fatalf("reopen: %v", err)
	}
	left, _ := os.ReadDir(filepath.Dir(path))
	if len(left) != 1 {
		t.Fatalf("temporary files left: %v", left)
	}
	os.WriteFile(path, []byte("nonsense\n"), 0o644)
	if _, err := Open(path); err == nil {
		t.Fatal("bad file opened")
	}
}

func TestHiddenRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "j")
	run := func(args ...string) (int, string, string) {
		var o, e bytes.Buffer
		return Run(args, &o, &e), o.String(), e.String()
	}
	if c, o, e := run("add", path, "2024-01-02", "x:y", "-3.5", "two", "words"); c != 0 || o != "" {
		t.Fatal(c, o, e)
	}
	if c, o, e := run("balance", path); c != 0 || o != "x -3.50\nx:y -3.50\n" {
		t.Fatal(c, o, e)
	}
	if c, _, e := run("add", path, "bad", "x", "1"); c != 1 || e == "" {
		t.Fatal(c, e)
	}
	for _, args := range [][]string{nil, {"nope"}, {"balance"}, {"add", path}} {
		if c, _, e := run(args...); c != 2 || e == "" {
			t.Error(args, c, e)
		}
	}
}
