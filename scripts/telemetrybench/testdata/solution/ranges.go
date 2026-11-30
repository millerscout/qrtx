package benchtask

import (
	"math"
	"slices"
)

// Range is the integers from Start to End, both included.
type Range struct{ Start, End int }

// Merge is the reference solution.
func Merge(ranges []Range) []Range {
	sorted := slices.Clone(ranges)
	slices.SortFunc(sorted, func(a, b Range) int {
		switch {
		case a.Start < b.Start:
			return -1
		case a.Start > b.Start:
			return 1
		}
		return 0
	})
	out := []Range{}
	for _, r := range sorted {
		if r.End < r.Start {
			continue
		}
		if n := len(out); n > 0 && (out[n-1].End == math.MaxInt || r.Start <= out[n-1].End+1) {
			out[n-1].End = max(out[n-1].End, r.End)
			continue
		}
		out = append(out, r)
	}
	return out
}
