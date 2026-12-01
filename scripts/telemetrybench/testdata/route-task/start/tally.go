// Package tally reads and writes lists of name=count lines.
package tally

// Parse reads text made of lines such as "apples=3". Blank lines are skipped.
// A name that appears twice has its counts added. A line without "=", with an
// empty name or with a count that is not a whole number of at least zero is an
// error, and no map is returned with it.
func Parse(text string) (map[string]int, error) {
	return nil, nil
}

// Format writes counts as lines such as "apples=3", ordered by name, each line
// ending in a newline. An empty or nil map gives the empty string.
func Format(counts map[string]int) string {
	return ""
}
