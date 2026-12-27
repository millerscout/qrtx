package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Living specs: opsx merges each change's scenarios into openspec/specs/ at
// archive, so the next planner reads what the system already promises. SDD
// scenarios used to stay in sdd/changes/archive/. ArchiveChange now appends a
// change's Requirements and Scenarios to the `## Behaviour` section of each
// touched package's contract.sdd.md, and propose-context shows those blocks.

const (
	behaviourHeading  = "## Behaviour"
	behaviourMaxRunes = 4000
)

// ExistingBehaviour is the `## Behaviour` block of one package contract.
type ExistingBehaviour struct {
	Package string `json:"package"`
	Text    string `json:"text"`
}

// behaviourPackages returns the package dirs a change touches that have a
// contract: its `packages:` list plus dirs of cited files.
func behaviourPackages(repoRoot string, packages []string, text string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(dir string) {
		dir = strings.Trim(filepath.ToSlash(dir), "/")
		if dir == "" || seen[dir] {
			return
		}
		if st, err := os.Stat(filepath.Join(repoRoot, dir, contractFileName)); err != nil || st.IsDir() {
			return
		}
		seen[dir] = true
		out = append(out, dir)
	}
	for _, p := range packages {
		add(p)
	}
	for _, c := range citedPaths(repoRoot, text) {
		add(pathDir(c.path))
	}
	sort.Strings(out)
	return out
}

// behaviourBlock renders a change's requirements and scenarios, ids prefixed with the slug.
func behaviourBlock(slug, date, text string) string {
	reqs, _ := parseRequirements(text)
	scenarios, _ := parseScenarios(text)
	if len(reqs) == 0 && len(scenarios) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### %s %s\n\n", date, slug)
	for _, r := range reqs {
		fmt.Fprintf(&b, "- %s/%s\n", slug, r.Text)
	}
	for _, sc := range scenarios {
		fmt.Fprintf(&b, "- %s/%s\n", slug, sc.Text)
	}
	return b.String()
}

// hasBehaviourBlock reports whether a contract already holds the block for slug (any date).
func hasBehaviourBlock(contract, slug string) bool {
	for _, line := range strings.Split(contract, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "### ") && strings.HasSuffix(trim, " "+slug) {
			return true
		}
	}
	return false
}

// promoteBehaviour appends the change's requirements and scenarios to each
// touched package contract. It is idempotent and returns the contracts written.
func promoteBehaviour(repoRoot, slug, date string) ([]string, error) {
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return nil, err
	}
	text := string(raw)
	block := behaviourBlock(slug, date, text)
	if block == "" {
		return nil, nil
	}
	man, err := ParseChangeMarkdown(text, changeFilePath(repoRoot, slug))
	if err != nil {
		return nil, err
	}
	var written []string
	for _, dir := range behaviourPackages(repoRoot, man.Packages, text) {
		path := filepath.Join(repoRoot, dir, contractFileName)
		b, err := os.ReadFile(path)
		if err != nil {
			return written, err
		}
		contract := string(b)
		if hasBehaviourBlock(contract, slug) {
			continue
		}
		contract = strings.TrimRight(contract, "\n") + "\n\n"
		if !strings.Contains(contract, "\n"+behaviourHeading+"\n") {
			contract += behaviourHeading + "\n\nWhat archived changes promised for this package (`qrtx change archive` appends; newest last).\n\n"
		}
		contract += block
		if err := os.WriteFile(path, []byte(contract), 0o644); err != nil {
			return written, err
		}
		written = append(written, filepath.ToSlash(filepath.Join(dir, contractFileName)))
	}
	return written, nil
}

// existingBehaviour reads the `## Behaviour` section of each package contract.
func existingBehaviour(repoRoot string, dirs []string) []ExistingBehaviour {
	var out []ExistingBehaviour
	for _, dir := range dirs {
		b, err := os.ReadFile(filepath.Join(repoRoot, dir, contractFileName))
		if err != nil {
			continue
		}
		section := strings.TrimSpace(sectionAfterHeading(string(b), behaviourHeading))
		if section == "" {
			continue
		}
		out = append(out, ExistingBehaviour{Package: dir, Text: keepNewestBlocks(dropSuperseded(section), behaviourMaxRunes)})
	}
	return out
}

// sectionAfterHeading returns the text after an exact `## ` heading up to the next `## ` heading.
func sectionAfterHeading(text, heading string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != heading {
			continue
		}
		var body []string
		for _, l := range lines[i+1:] {
			if strings.HasPrefix(l, "## ") {
				break
			}
			body = append(body, l)
		}
		return strings.Join(body, "\n")
	}
	return ""
}

// keepNewestBlocks trims a Behaviour section to max runes by dropping the
// OLDEST archived blocks (`### <date> <slug>`), since archive appends newest
// last and the newest promises are the ones a new change most needs. A leading
// ellipsis line marks the cut. If even the newest block exceeds max, its tail
// is kept.
func keepNewestBlocks(section string, max int) string {
	r := []rune(section)
	if max <= 0 {
		return ""
	}
	if len(r) <= max {
		return section
	}
	parts := strings.Split(section, "\n### ")
	// parts[0] is any intro text before the first block; blocks are parts[1:].
	kept := ""
	for i := len(parts) - 1; i >= 1; i-- {
		block := "### " + parts[i]
		cand := block
		if kept != "" {
			cand = block + "\n" + kept
		}
		if len([]rune(cand)) > max {
			break
		}
		kept = cand
	}
	if kept == "" {
		return "…" + string(r[len(r)-max:])
	}
	return "…\n" + kept
}

// maxHiddenListed caps how many hidden promises the note names.
const maxHiddenListed = 5

var (
	behaviourOwnerRE = regexp.MustCompile(`^- ([A-Za-z0-9][A-Za-z0-9_-]*/[SQ]\d+)\b`)
	modifiesRE       = regexp.MustCompile(`\bMODIFIES `)
	// targetRE reads one item of a MODIFIES list; the slug may be left out
	// after the first. targetJoinRE joins two items, and targetEndRE is what
	// may follow an item with no slug when the list stops there.
	targetRE     = regexp.MustCompile(`^(?:([A-Za-z0-9][A-Za-z0-9_-]*)/)?([SQD]\d+)\b`)
	targetJoinRE = regexp.MustCompile(`^(?:\s*,\s*and\s+|\s*,\s*|\s+and\s+)`)
	targetEndRE  = regexp.MustCompile(`^(?:\s*$|\s*[.;:()]|\s+WHEN\b)`)
)

// modifiedTargets returns the ids in the lists written right after MODIFIES,
// such as `a/S4 and a/S6` or `a/Q2 and S3`, where an item with no slug takes
// the one before it. A list ends at the first other word. An item with no slug
// counts only when the list goes on or visibly ends after it, so prose such as
// `a/S4 and S6 stays` does not hide S6.
func modifiedTargets(line string) []string {
	var out []string
	for _, at := range modifiesRE.FindAllStringIndex(line, -1) {
		rest, slug := line[at[1]:], ""
		for {
			m := targetRE.FindStringSubmatch(rest)
			if m == nil {
				break
			}
			rest = rest[len(m[0]):]
			join := targetJoinRE.FindString(rest)
			if m[1] != "" {
				slug = m[1]
			} else if slug == "" || (join == "" && !targetEndRE.MatchString(rest)) {
				break
			}
			out = append(out, slug+"/"+m[2])
			if join == "" {
				break
			}
			rest = rest[len(join):]
		}
	}
	return out
}

// dropSuperseded hides the promises a later archived promise says it MODIFIES
// (`S1 (Q1) MODIFIES other-change/S4 WHEN …`), since the older one no longer
// holds and only costs context. The contract file is untouched, so history
// stays; the drop happens when propose-context reads the section. A block left
// with no bullets loses its heading, and a one-line note says how many were
// hidden. A promise never supersedes itself. A D<n> target hides nothing:
// behaviourBlock writes only requirements and scenarios into a contract, so
// there is no decision line to hide. ACE (arXiv 2510.04618) lists
// pruning outdated entries only as a possible extension, and WikiTrace (arXiv
// 2611.14320) revises conflicting entries instead of hiding them, so this is
// our design, not a result either paper shows.
func dropSuperseded(section string) string {
	lines := strings.Split(section, "\n")
	gone := map[string]string{} // hidden promise -> the promise that replaced it
	for _, l := range lines {
		m := behaviourOwnerRE.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		for _, t := range modifiedTargets(l) {
			if t != m[1] {
				if _, seen := gone[t]; !seen {
					gone[t] = m[1]
				}
			}
		}
	}
	if len(gone) == 0 {
		return section
	}
	var hidden []string
	var kept []string
	for _, l := range lines {
		if m := behaviourOwnerRE.FindStringSubmatch(strings.TrimSpace(l)); m != nil && gone[m[1]] != "" {
			hidden = append(hidden, m[1]+" (replaced by "+gone[m[1]]+")")
			continue
		}
		kept = append(kept, l)
	}
	if len(hidden) == 0 {
		return section
	}
	// Drop headings whose block lost every bullet.
	var out []string
	for i, l := range kept {
		if strings.HasPrefix(strings.TrimSpace(l), "### ") {
			empty := true
			for _, n := range kept[i+1:] {
				t := strings.TrimSpace(n)
				if strings.HasPrefix(t, "### ") {
					break
				}
				if strings.HasPrefix(t, "- ") {
					empty = false
					break
				}
			}
			if empty {
				continue
			}
		}
		out = append(out, l)
	}
	// Name what was hidden so the planner can ask for it; cap the list so a
	// long history cannot grow the note.
	sort.Strings(hidden)
	list := hidden
	more := ""
	if len(list) > maxHiddenListed {
		more = fmt.Sprintf(", and %d more", len(list)-maxHiddenListed)
		list = list[:maxHiddenListed]
	}
	return strings.TrimSpace(strings.Join(out, "\n")) + fmt.Sprintf("\n\n(%d superseded promise(s) hidden: %s%s; see contract.sdd.md)", len(hidden), strings.Join(list, "; "), more)
}
