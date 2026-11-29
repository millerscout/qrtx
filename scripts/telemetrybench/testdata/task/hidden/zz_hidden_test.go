package benchtask

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

func TestHiddenMerge(t *testing.T) {
	for _, c := range []struct {
		name     string
		in, want []Range
	}{
		{"nil", nil, []Range{}},
		{"only empty", []Range{{3, 2}}, []Range{}},
		{"one", []Range{{1, 1}}, []Range{{1, 1}}},
		{"unordered", []Range{{5, 6}, {1, 2}}, []Range{{1, 2}, {5, 6}}},
		{"overlap", []Range{{1, 4}, {2, 6}}, []Range{{1, 6}}},
		{"touch", []Range{{1, 2}, {3, 4}}, []Range{{1, 4}}},
		{"gap of one", []Range{{1, 2}, {4, 5}}, []Range{{1, 2}, {4, 5}}},
		{"contained", []Range{{1, 9}, {3, 4}, {10, 10}}, []Range{{1, 10}}},
		{"empty between", []Range{{1, 2}, {9, 3}, {3, 3}}, []Range{{1, 3}}},
		{"top end", []Range{{math.MaxInt, math.MaxInt}, {0, math.MaxInt}}, []Range{{0, math.MaxInt}}},
		{"touch at the top", []Range{{math.MaxInt, math.MaxInt}, {math.MaxInt - 1, math.MaxInt - 1}}, []Range{{math.MaxInt - 1, math.MaxInt}}},
		{"both ends", []Range{{math.MinInt, math.MinInt}, {math.MaxInt, math.MaxInt}}, []Range{{math.MinInt, math.MinInt}, {math.MaxInt, math.MaxInt}}},
	} {
		in := slices.Clone(c.in)
		got := Merge(in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Merge(%v) = %#v, want %#v", c.name, c.in, got, c.want)
		}
		if !slices.Equal(in, c.in) {
			t.Errorf("%s: input changed to %v", c.name, in)
		}
	}
}
