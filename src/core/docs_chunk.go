package qrtx

import (
	"fmt"
	"regexp"
	"strings"
)

// A generated chunk lives between its own begin and end markers on a wiki
// page. Text outside every marker pair belongs to the author and is never
// changed by generation or publish.

var chunkMarkerRE = regexp.MustCompile(`<!-- qrtx:(begin|end) ([a-z0-9][a-z0-9_.-]*) -->`)

func chunkBegin(id string) string { return "<!-- qrtx:begin " + id + " -->" }
func chunkEnd(id string) string   { return "<!-- qrtx:end " + id + " -->" }

// CheckChunks reports an unmatched, nested or repeated marker, naming the id.
func CheckChunks(page string) error {
	open := ""
	seen := map[string]bool{}
	for _, m := range chunkMarkerRE.FindAllStringSubmatch(page, -1) {
		kind, id := m[1], m[2]
		switch {
		case kind == "begin" && open != "":
			return fmt.Errorf("chunk %q begins inside chunk %q", id, open)
		case kind == "begin":
			if seen[id] {
				return fmt.Errorf("chunk %q appears twice", id)
			}
			seen[id] = true
			open = id
		case open != id:
			return fmt.Errorf("end marker for chunk %q has no matching begin marker", id)
		default:
			open = ""
		}
	}
	if open != "" {
		return fmt.Errorf("chunk %q has a begin marker and no end marker", open)
	}
	return nil
}

// ReplaceChunk puts body between the markers of chunk id. When the page has no
// such chunk it appends one at the end. Everything else is returned unchanged.
// A page whose markers do not pair up is refused whole.
func ReplaceChunk(page, id, body string) (string, error) {
	if err := CheckChunks(page); err != nil {
		return "", err
	}
	body = strings.TrimRight(body, "\n")
	block := chunkBegin(id) + "\n" + body + "\n" + chunkEnd(id)
	b := strings.Index(page, chunkBegin(id))
	if b < 0 {
		sep := ""
		switch {
		case page == "":
		case strings.HasSuffix(page, "\n\n"):
		case strings.HasSuffix(page, "\n"):
			sep = "\n"
		default:
			sep = "\n\n"
		}
		return page + sep + block + "\n", nil
	}
	e := strings.Index(page[b:], chunkEnd(id)) + b + len(chunkEnd(id))
	return page[:b] + block + page[e:], nil
}
