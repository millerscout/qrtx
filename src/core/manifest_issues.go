package qrtx

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// setManifestIssues sets the issues list of the change block, the block and
// the YAML ParseChangeMarkdown reads. It replaces the lines of the issues
// entry, from its key's line to the line before the next top-level key (or
// the block's end), with one line, or appends that line when there is no
// entry; empty refs remove the entry. Every other line stays as it was. A
// block it cannot edit that way is an error.
func setManifestIssues(text string, refs []string) (string, error) {
	entry := ""
	if len(refs) > 0 {
		quoted := make([]string, len(refs))
		for i, r := range refs {
			quoted[i] = fmt.Sprintf("%q", r)
		}
		entry = "issues: [" + strings.Join(quoted, ", ") + "]"
	}
	out, err := editManifestKey(text, "issues", entry)
	if err != nil {
		return "", err
	}
	// Never hand back a manifest qrtx cannot read.
	if _, perr := ParseChangeMarkdown(out, "change"); perr != nil {
		return "", editParseError(text, "issues", perr)
	}
	return out, nil
}

// editParseError says why an edited change block does not parse: when the
// block did not parse before the edit, the edit is not at fault.
func editParseError(text, entry string, perr error) error {
	if _, ierr := ParseChangeMarkdown(text, "change"); ierr != nil {
		return fmt.Errorf("cannot edit the %s entry: the change block does not parse, so nothing was written: %w", entry, perr)
	}
	return fmt.Errorf("cannot edit the %s entry: the result would not parse: %w", entry, perr)
}

// setManifestDomain sets the domain of the change block like setManifestIssues
// sets issues: one line, every other line as it was, and an error rather than a
// manifest ParseChangeMarkdown cannot read. An empty id removes the entry.
func setManifestDomain(text, id string) (string, error) {
	entry := ""
	if id != "" {
		if !ValidChangeSlug(id) {
			return "", fmt.Errorf("cannot set domain %q: use lowercase kebab-case", id)
		}
		entry = "domain: " + id
	}
	out, err := editManifestKey(text, "domain", entry)
	if err != nil {
		return "", err
	}
	man, perr := ParseChangeMarkdown(out, "change")
	if perr != nil {
		return "", editParseError(text, "domain", perr)
	}
	if man.Domain != id {
		return "", fmt.Errorf("cannot edit the domain entry: the result reads %q, not %q", man.Domain, id)
	}
	return out, nil
}

// editManifestKey replaces the top-level key's entry with the one line entry
// (empty removes it), or appends the line when the key is absent.
func editManifestKey(text, name, entry string) (string, error) {
	start, end, lead, err := fencedBlockBounds(text, "change")
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(text[start:end])
	// base is where body begins in text.
	base := start + lead
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return "", fmt.Errorf("invalid change yaml: %w", err)
	}
	var keys []*yaml.Node
	var entries []*yaml.Node // key, value, key, value, …
	if len(doc.Content) > 0 {
		m := doc.Content[0]
		if m.Kind != yaml.MappingNode {
			return "", fmt.Errorf("change block is not a YAML mapping")
		}
		if m.Style&yaml.FlowStyle != 0 {
			return "", fmt.Errorf("change block is a {…} mapping, where %s shares its lines with other keys; write one key per line", name)
		}
		entries = m.Content
		for i := 0; i < len(entries); i += 2 {
			keys = append(keys, entries[i])
		}
	}
	found := -1
	for i, k := range keys {
		if k.Kind == yaml.ScalarNode && k.Value == name {
			found = i
			break
		}
	}
	if found < 0 && entry == "" {
		return text, nil
	}
	nl := "\n"
	if strings.Contains(text[start:end], "\r\n") {
		nl = "\r\n"
	}
	lines := yamlLineStarts(body)
	// markerAfter is the offset of the first document marker after line n
	// (1-based), where the mapping ends, or len(body).
	markerAfter := func(n int) int {
		for _, at := range lines[min(n, len(lines)):] {
			if isDocumentMarker(body[at:]) {
				return at
			}
		}
		return len(body)
	}

	if found < 0 {
		indent := ""
		if len(keys) > 0 {
			indent = strings.Repeat(" ", keys[0].Column-1)
		}
		first := 1
		if len(keys) > 0 {
			first = keys[0].Line
		}
		at := end
		if stop := markerAfter(first); stop < len(body) {
			at = base + stop
		} else if i := strings.IndexByte(text[base+len(body):end], '\n'); body != "" && i >= 0 {
			// After the content's last line.
			at = base + len(body) + i + 1
		} else if body != "" {
			at = base + len(body)
		}
		ins := indent + entry + nl
		if at == start || text[at-1] != '\n' {
			ins = nl + ins
		}
		return text[:at] + ins + text[at:], nil
	}

	key := keys[found]
	if key.Line < 1 || key.Line > len(lines) {
		return "", fmt.Errorf("cannot locate the %s key", name)
	}
	from := lines[key.Line-1]
	for i, k := range keys {
		if i != found && k.Line == key.Line {
			return "", fmt.Errorf("%s shares a line with another key; put it on its own line", name)
		}
	}
	// Only indentation may come before the key on its line.
	indent := leadingRunes(body[from:], key.Column-1)
	if strings.Trim(indent, " \t") != "" {
		return "", fmt.Errorf("cannot edit the %s entry: text comes before the key on its line", name)
	}
	to := markerAfter(key.Line)
	if found+1 < len(keys) {
		next := keys[found+1].Line
		if next <= key.Line || next > len(lines) {
			return "", fmt.Errorf("cannot tell where the %s entry ends", name)
		}
		to = min(to, lines[next-1])
	}
	if aliasedOutside(doc.Content[0], 2*found) {
		return "", fmt.Errorf("another key refers to an anchor inside the %s entry", name)
	}
	a, b := base+from, base+to
	repl := ""
	switch {
	case entry != "":
		repl = indent + entry
		// Keep what follows on a line of its own.
		if to < len(body) || b == end {
			repl += nl
		}
	case to == len(body) && from > 0:
		// Removing the last lines: take the line break that ended them too.
		if rest := text[b:end]; strings.HasPrefix(rest, "\r\n") {
			b += 2
		} else if strings.HasPrefix(rest, "\n") {
			b++
		}
	}
	return text[:a] + repl + text[b:], nil
}

// yamlLineStarts returns the byte offset of each line of s, splitting where
// YAML does, so that line n of a yaml.Node starts at element n-1.
func yamlLineStarts(s string) []int {
	starts := []int{0}
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
		case '\r':
			if i < len(s) && s[i] == '\n' {
				i++
			}
		case '\n', '\u0085', '\u2028', '\u2029':
		default:
			continue
		}
		starts = append(starts, i)
	}
	return starts
}

// isDocumentMarker reports whether the line s begins with "---" or "...".
func isDocumentMarker(s string) bool {
	if !strings.HasPrefix(s, "---") && !strings.HasPrefix(s, "...") {
		return false
	}
	if len(s) == 3 {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[3:])
	return strings.ContainsRune(" \t\r\n\u0085\u2028\u2029", r)
}

// leadingRunes returns the first n runes of s.
func leadingRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// aliasedOutside reports whether an alias outside the entry at m.Content[i]
// (its key and value) names an anchor defined inside it.
func aliasedOutside(m *yaml.Node, i int) bool {
	inside := map[*yaml.Node]bool{}
	var mark func(n *yaml.Node)
	mark = func(n *yaml.Node) {
		inside[n] = true
		for _, c := range n.Content {
			mark(c)
		}
	}
	mark(m.Content[i])
	mark(m.Content[i+1])
	var refers func(n *yaml.Node) bool
	refers = func(n *yaml.Node) bool {
		if inside[n] {
			return false
		}
		if n.Kind == yaml.AliasNode && inside[n.Alias] {
			return true
		}
		for _, c := range n.Content {
			if refers(c) {
				return true
			}
		}
		return false
	}
	return refers(m)
}
