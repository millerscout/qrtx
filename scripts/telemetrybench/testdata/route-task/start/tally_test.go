package tally

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	got, err := Parse("apples=3\n\npears=1\napples=2\n")
	want := map[string]int{"apples": 5, "pears": 1}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := Parse("apples\n"); err == nil {
		t.Fatal("a line without = was accepted")
	}
	if _, err := Parse("apples=-1\n"); err == nil {
		t.Fatal("a negative count was accepted")
	}
}

func TestFormat(t *testing.T) {
	if got := Format(map[string]int{"pears": 1, "apples": 5}); got != "apples=5\npears=1\n" {
		t.Fatalf("got %q", got)
	}
	if got := Format(nil); got != "" {
		t.Fatalf("got %q", got)
	}
}
