package zzcheck

import (
	"reflect"
	"testing"

	"routetask"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		name, in string
		want     map[string]int
		bad      bool
	}{
		{"empty", "", map[string]int{}, false},
		{"blank lines", "\n\na=1\n\n", map[string]int{"a": 1}, false},
		{"added", "a=1\nb=2\na=4\n", map[string]int{"a": 5, "b": 2}, false},
		{"no newline at the end", "a=1", map[string]int{"a": 1}, false},
		{"zero", "a=0\n", map[string]int{"a": 0}, false},
		{"no equals", "a\n", nil, true},
		{"empty name", "=3\n", nil, true},
		{"not a number", "a=x\n", nil, true},
		{"negative", "a=-2\n", nil, true},
		{"empty count", "a=\n", nil, true},
		{"one bad line among good ones", "a=1\nb\nc=2\n", nil, true},
	} {
		got, err := tally.Parse(c.in)
		switch {
		case c.bad && (err == nil || got != nil):
			t.Errorf("%s: got %v, %v", c.name, got, err)
		case !c.bad && (err != nil || !reflect.DeepEqual(got, c.want)):
			t.Errorf("%s: got %v, %v", c.name, got, err)
		}
	}
}

func TestFormat(t *testing.T) {
	for _, c := range []struct {
		name string
		in   map[string]int
		want string
	}{
		{"nil", nil, ""},
		{"empty", map[string]int{}, ""},
		{"one", map[string]int{"a": 1}, "a=1\n"},
		{"sorted", map[string]int{"pears": 1, "apples": 5, "figs": 0}, "apples=5\nfigs=0\npears=1\n"},
	} {
		if got := tally.Format(c.in); got != c.want {
			t.Errorf("%s: got %q", c.name, got)
		}
	}
	back, err := tally.Parse(tally.Format(map[string]int{"b": 2, "a": 1}))
	if err != nil || !reflect.DeepEqual(back, map[string]int{"a": 1, "b": 2}) {
		t.Errorf("round trip: %v, %v", back, err)
	}
}
