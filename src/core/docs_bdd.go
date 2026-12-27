package qrtx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The BDD view: each scenario of a change is one flow. Its first step is the
// WHEN clause and its last step the THEN clause, each verbatim and cut at a word
// boundary at 120 characters. The steps between are the Go packages of the files named by the
// tasks that cover the scenario. Nothing is guessed from the scenario's prose.

const bddClauseMax = 120

// scenarioHead is a scenario line up to the end of its WHEN clause.
const scenarioHead = `^- (S\d+) \((Q\d+(?:, ?Q\d+)*)\) .*?\bWHEN\b,? (.+?)`

// matchScenario returns the whole match, id, requirements, WHEN and THEN of a
// scenario line, or nil. "THEN, " counts only when the line has no " THEN ", so
// a "THEN," quoted inside a WHEN clause does not split it.
func matchScenario(line string) []string {
	if m := scenarioRE.FindStringSubmatch(line); m != nil {
		return m
	}
	return scenarioCommaRE.FindStringSubmatch(line)
}

var (
	// scenarioRE and scenarioCommaRE read a scenario line; matchScenario tries
	// them in that order. Text between (Q<n>) and WHEN, such as
	// "MODIFIES <slug>/S<m>", is left out of the clauses.
	scenarioRE      = regexp.MustCompile(scenarioHead + " THEN (.+)$")
	scenarioCommaRE = regexp.MustCompile(scenarioHead + " THEN, (.+)$")
	coversRE        = regexp.MustCompile(`covers\s+((?:S\d+[,\s]*)+)`)
	sidRE           = regexp.MustCompile(`S\d+`)
	ticksRE         = regexp.MustCompile("`([^`]+)`")
	pathTokRE       = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	taskLineRE      = regexp.MustCompile(`^\s*- \[[ xX]\] `)
	// archivedNameRE is the date prefix of an archived change directory.
	archivedNameRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)
)

// BDDScenario is one scenario read from a change.
type BDDScenario struct {
	ID, Req, When, Then string
}

// BDDTask is one task: its checkbox line and the indented lines after it.
type BDDTask struct {
	Text   string
	Covers []string // scenario ids named after "covers"
	Paths  []string // backticked path-like tokens
}

// BDDView is the BDD diagrams of one change.
type BDDView struct {
	Specs []DocSpec
	// IDs is the scenario id of each spec, in the same order.
	IDs []string
	// Unmapped counts scenarios whose flow has no package between its ends.
	Unmapped int
	// UnmappedScenarios are those scenarios, in file order.
	UnmappedScenarios []BDDScenario
}

// ParseScenarios reads `- S<n> (Q<n>) … WHEN … THEN …` lines.
func ParseScenarios(md string) []BDDScenario {
	var out []BDDScenario
	for _, line := range strings.Split(sectionMarkdown(md, "Scenarios"), "\n") {
		if m := matchScenario(strings.TrimSpace(line)); m != nil {
			out = append(out, BDDScenario{ID: m[1], Req: m[2], When: strings.TrimSpace(m[3]), Then: strings.TrimSpace(m[4])})
		}
	}
	return out
}

// ParseTasks splits task text into tasks: a checkbox line plus the lines up to
// the next checkbox. `covers S<n>` is read from the task's own lines.
func ParseTasks(md string) []BDDTask {
	var out []BDDTask
	var cur *BDDTask
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
		}
	}
	for _, line := range strings.Split(md, "\n") {
		if taskLineRE.MatchString(line) {
			flush()
			cur = &BDDTask{}
		}
		if cur == nil {
			continue
		}
		cur.Text += line + "\n"
	}
	flush()
	for i := range out {
		t := &out[i]
		for _, m := range coversRE.FindAllStringSubmatch(t.Text, -1) {
			t.Covers = append(t.Covers, sidRE.FindAllString(m[1], -1)...)
		}
		for _, m := range ticksRE.FindAllStringSubmatch(t.Text, -1) {
			tok := strings.TrimPrefix(strings.TrimSpace(m[1]), "./")
			if pathTokRE.MatchString(tok) && (strings.Contains(tok, "/") || strings.Contains(tok, ".")) && !strings.HasSuffix(tok, "/") {
				t.Paths = append(t.Paths, tok)
			}
		}
	}
	return out
}

// packageOfPath maps a path to a Go package: a path with no "/" belongs to the
// root package (when there is one); any other path to the longest package
// directory that is a prefix of it. Paths under no package map to "".
func packageOfPath(p string, dirs map[string]bool) string {
	if !strings.Contains(p, "/") {
		if dirs["."] && strings.HasSuffix(p, ".go") {
			return "."
		}
		return ""
	}
	best := ""
	for d := range dirs {
		if d != "." && (p == d || strings.HasPrefix(p, d+"/")) && len(d) > len(best) {
			best = d
		}
	}
	return best
}

// errNoManifest is returned when a change folder exists but holds no
// change.sdd.md, so it has no scenarios to draw.
var errNoManifest = errors.New("no change.sdd.md")

// BuildBDDView builds one diagram per scenario of the change with slug.
func BuildBDDView(repoRoot, slug string) (BDDView, error) {
	manifest, tasksMD, err := readChangeText(repoRoot, slug)
	if err != nil {
		return BDDView{}, err
	}
	pkgs, err := ScanGoPackages(repoRoot)
	if err != nil {
		return BDDView{}, err
	}
	dirs := map[string]bool{}
	for _, p := range pkgs {
		dirs[p.Dir] = true
	}
	return bddViewOf(slug, ParseScenarios(manifest), ParseTasks(tasksMD), dirs), nil
}

func bddViewOf(slug string, scs []BDDScenario, tasks []BDDTask, dirs map[string]bool) BDDView {
	var v BDDView
	for _, sc := range scs {
		var chain []string
		seen := map[string]bool{}
		for _, t := range tasks {
			covers := false
			for _, id := range t.Covers {
				if id == sc.ID {
					covers = true
				}
			}
			if !covers {
				continue
			}
			var here []string
			for _, p := range t.Paths {
				if d := packageOfPath(p, dirs); d != "" && !seen[d] {
					seen[d] = true
					here = append(here, d)
				}
			}
			sort.Strings(here)
			chain = append(chain, here...)
		}
		if len(chain) > MaxSpecNodes-2 {
			chain = chain[:MaxSpecNodes-2]
		}
		if len(chain) == 0 {
			v.Unmapped++
			v.UnmappedScenarios = append(v.UnmappedScenarios, sc)
		}
		sid := strings.ToLower(sc.ID)
		spec := DocSpec{ID: "bdd_" + docNodeID(slug) + "_" + sid, Title: sc.ID + " (" + sc.Req + ")"}
		spec.Nodes = append(spec.Nodes, DocNode{ID: "when", Label: truncWords(sc.When, bddClauseMax), Role: "user"})
		prev := "when"
		flow := DocFlow{ID: sid, Title: sc.ID + " (" + sc.Req + ")"}
		for i, d := range chain {
			id := docNodeID(d)
			label := d
			if d == "." {
				label = "(root)"
			}
			spec.Nodes = append(spec.Nodes, DocNode{ID: id, Label: label, Role: "compute", Source: d})
			lbl := ""
			if i == 0 {
				lbl = "WHEN " + truncWords(sc.When, bddClauseMax)
			}
			flow.Steps = append(flow.Steps, DocStep{From: prev, To: id, Label: lbl})
			prev = id
		}
		spec.Nodes = append(spec.Nodes, DocNode{ID: "then", Label: truncWords(sc.Then, bddClauseMax), Role: "seed"})
		last := "THEN " + truncWords(sc.Then, bddClauseMax)
		if len(chain) == 0 {
			last = "WHEN " + truncWords(sc.When, bddClauseMax) + " → THEN " + truncWords(sc.Then, bddClauseMax)
		}
		flow.Steps = append(flow.Steps, DocStep{From: prev, To: "then", Label: last})
		spec.Flows = []DocFlow{flow}
		v.Specs = append(v.Specs, spec)
		v.IDs = append(v.IDs, sc.ID)
	}
	return v
}

// truncWords is truncRunes that cuts at a word boundary: a text longer than n
// runes ends at its last space, never inside a word unless it has no space, and
// a backtick left open by the cut is dropped with it.
func truncWords(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := r[:n-1]
	if r[n-1] != ' ' {
		for i := len(cut) - 1; i > 0; i-- {
			if cut[i] == ' ' {
				cut = cut[:i]
				break
			}
		}
	}
	t := strings.TrimRight(string(cut), " ,;:")
	if strings.Count(t, "`")%2 == 1 {
		t = t[:strings.LastIndex(t, "`")]
		t = strings.TrimRight(t, " ,;:")
	}
	return t + "…"
}

// evidenceLine is the text of the Evidence line of a scenario page section:
// the result (pass, fail or none), then " · stale" when the scenario text
// changed since the recording, then the number of screenshots. A file that
// cannot be read says so. Screenshots are counted, not shown.
func evidenceLine(st EvidenceStatus) string {
	if st.Unreadable != "" {
		return "unreadable"
	}
	res := st.Result
	if res == "" {
		res = "none"
	}
	if st.Stale {
		res += " · stale"
	}
	if n := len(st.Attachments); n > 0 {
		res += fmt.Sprintf(" · %d screenshot(s) in the change folder", n)
	}
	return res
}

// readChangeText returns the manifest text and the text that holds the tasks:
// every phases/*.md in file order, or the manifest when the change has none.
// It finds the change under sdd/changes or, once archived, under archive.
func readChangeText(repoRoot, slug string) (manifest, tasks string, err error) {
	dir, err := findChangeDir(repoRoot, slug)
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "change.sdd.md"))
	if errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf("%w in %s", errNoManifest, filepath.ToSlash(dir))
	}
	if err != nil {
		return "", "", err
	}
	manifest = string(raw)
	files, _ := filepath.Glob(filepath.Join(dir, "phases", "*.md"))
	if len(files) == 0 {
		return manifest, sectionMarkdown(manifest, "Tasks"), nil
	}
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return "", "", err
		}
		tasks += string(b) + "\n"
	}
	return manifest, tasks, nil
}

// UnparsedScenarioLines returns the scenario lines of md that ParseScenarios
// does not read: a line that starts "- S<n>" but does not match matchScenario,
// such as one without (Q<n>) or without THEN.
func UnparsedScenarioLines(md string) []string {
	var out []string
	for _, line := range strings.Split(sectionMarkdown(md, "Scenarios"), "\n") {
		t := strings.TrimSpace(line)
		if unparsedStartRE.MatchString(t) && matchScenario(t) == nil {
			out = append(out, t)
		}
	}
	return out
}

// unparsedStartRE finds a list item that looks like a scenario: it starts with an
// id in any case or style, or it holds a WHEN clause.
var unparsedStartRE = regexp.MustCompile(`(?i)^[-*]\s+(?:[*_]*s\d+\b|.*\bWHEN\b)`)
