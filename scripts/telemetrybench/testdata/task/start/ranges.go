// Package benchtask is the task telemetrybench runs.
package benchtask

// Range is the integers from Start to End, both included. A Range with End
// below Start is empty.
type Range struct{ Start, End int }

// Merge returns the fewest ranges that hold exactly the integers of ranges,
// ordered by Start. Ranges that overlap or touch, such as 1-2 and 3-4, become
// one. Empty ranges are left out. The result is empty, not nil, when nothing
// remains. ranges and its elements are not changed. The ends of int are valid
// values.
func Merge(ranges []Range) []Range {
	return nil
}
