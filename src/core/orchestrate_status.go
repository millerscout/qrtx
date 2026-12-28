package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"time"
)

// OrchestrateStatus is `orchestrate status --json`.
type OrchestrateStatus struct {
	Level string `json:"level"`
	Cap   int    `json:"cap,omitempty"`
	Used  int    `json:"used"`
	// Left is the launches the auto level still allows.
	Left    int                 `json:"left"`
	Changes []OrchestrateChange `json:"changes"`
	Agents  []OrchestrateAgent  `json:"agents"`
	// OrcaError says why Agents could not be read.
	OrcaError string              `json:"orca_error,omitempty"`
	Launches  []OrchestrateRecord `json:"launches"`
}

// OrchestrateChange is an active change, read in the checkout that holds it.
type OrchestrateChange struct {
	Slug       string `json:"slug"`
	Status     string `json:"status"`
	Phase      string `json:"phase,omitempty"`
	TasksDone  int    `json:"tasks_done"`
	TasksTotal int    `json:"tasks_total"`
	Checkout   string `json:"checkout"`
	// Holders are the live sessions that claim a task or an issue of it.
	Holders []string `json:"holders,omitempty"`
}

// OrchestrateAgent is an agent Orca lists in a checkout of the project.
type OrchestrateAgent struct {
	Session  string `json:"session,omitempty"`
	State    string `json:"state"`
	Title    string `json:"title"`
	Checkout string `json:"checkout"`
}

// ReadOrchestrateStatus gathers the one view of the run. It asks Orca once.
func ReadOrchestrateStatus(repoRoot string, now time.Time) (OrchestrateStatus, error) {
	var s OrchestrateStatus
	if err := RequireOrchestrator(repoRoot); err != nil {
		return s, err
	}
	run, err := ReadOrchestrateRun(repoRoot)
	if err != nil {
		return s, err
	}
	s.Level, s.Cap, s.Used, s.Launches = run.Level, run.Cap, run.Used, run.Launches
	if run.Level == OrchestrateAuto {
		s.Left = max(run.Cap-run.Used, 0)
	}
	list, err := listWorktrees(repoRoot)
	if err != nil {
		return s, err
	}
	claims, err := ReadScopedClaims(repoRoot, now)
	if err != nil {
		return s, err
	}
	var checkouts []string
	found := map[string]OrchestrateChange{}
	for _, w := range list {
		path := canonicalRoot(w.Path)
		checkouts = append(checkouts, path)
		slugs, err := ListChanges(path)
		if err != nil {
			continue
		}
		for _, slug := range slugs {
			sum, err := SummarizeChange(path, slug)
			if err != nil {
				// Shown, so that a broken manifest does not hide a change.
				sum = ChangeSummary{Status: "unreadable"}
			}
			c := OrchestrateChange{Slug: slug, Status: sum.Status, Phase: strings.TrimSpace(strings.TrimLeft(sum.OpenPhase, "#")),
				TasksDone: sum.TasksDone, TasksTotal: sum.TasksTotal, Checkout: path}
			// The checkout on the change's branch holds it, else the one that
			// got furthest.
			prev, ok := found[slug]
			if ok && w.Branch != slug && (c.TasksDone <= prev.TasksDone || branchOf(list, prev.Checkout) == slug) {
				continue
			}
			found[slug] = c
		}
	}
	for _, c := range found {
		raw, _ := os.ReadFile(changeFilePath(c.Checkout, c.Slug))
		man, manErr := ParseChangeMarkdown(string(raw), changeFileName)
		for _, claim := range claims {
			held := strings.HasPrefix(claim.Key, c.Slug+"/") || manErr == nil && slices.Contains(man.Issues, claim.Key)
			if claim.Live && held && !slices.Contains(c.Holders, claim.Session) {
				c.Holders = append(c.Holders, claim.Session)
			}
		}
		sort.Strings(c.Holders)
		s.Changes = append(s.Changes, c)
	}
	sort.Slice(s.Changes, func(i, j int) bool { return s.Changes[i].Slug < s.Changes[j].Slug })
	s.Agents, err = orchestrateAgents(checkouts)
	if err != nil {
		s.OrcaError = err.Error()
	}
	return s, nil
}

func branchOf(list []worktree, path string) string {
	for _, w := range list {
		if canonicalRoot(w.Path) == path {
			return w.Branch
		}
	}
	return ""
}

// orchestrateAgents lists the agents Orca has in one of checkouts.
func orchestrateAgents(checkouts []string) ([]OrchestrateAgent, error) {
	cli, looked := findOrcaCLI()
	if cli == "" {
		return nil, fmt.Errorf("no Orca CLI found (looked for %s)", strings.Join(looked, ", "))
	}
	raw, err := runOrca(cli, orcaCallTimeout, "agent", "list")
	if err != nil {
		return nil, err
	}
	var list struct {
		Agents []struct {
			Session    string `json:"orcaSessionId"`
			State      string `json:"state"`
			Title      string `json:"title"`
			WorktreeID string `json:"worktreeId"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &list); err != nil || list.Agents == nil {
		return nil, fmt.Errorf("orca agent list: unreadable answer: %s", raw)
	}
	var out []OrchestrateAgent
	for _, a := range list.Agents {
		_, path, ok := strings.Cut(a.WorktreeID, "::")
		if !ok {
			continue
		}
		path, _, _ = strings.Cut(path, "::workspace:")
		if path = canonicalRoot(path); slices.Contains(checkouts, path) {
			out = append(out, OrchestrateAgent{Session: a.Session, State: a.State, Title: a.Title, Checkout: path})
		}
	}
	return out, nil
}

// Write prints the view as text.
func (s OrchestrateStatus) Write(out io.Writer) {
	if s.Level == OrchestrateAuto {
		fmt.Fprintf(out, "level auto, %d of %d launches left\n", s.Left, s.Cap)
	} else {
		fmt.Fprintf(out, "level %s, %d launches made\n", s.Level, s.Used)
	}
	fmt.Fprintln(out, "changes:")
	for _, c := range s.Changes {
		fmt.Fprintf(out, "  %s  %s  %d/%d  %s", c.Slug, c.Status, c.TasksDone, c.TasksTotal, c.Checkout)
		if c.Phase != "" {
			fmt.Fprintf(out, "  [%s]", c.Phase)
		}
		if len(c.Holders) > 0 {
			fmt.Fprintf(out, "  held by %s", strings.Join(c.Holders, ", "))
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintln(out, "agents:")
	if s.OrcaError != "" {
		fmt.Fprintf(out, "  not read: %s\n", s.OrcaError)
	}
	for _, a := range s.Agents {
		fmt.Fprintf(out, "  %s  %q  %s\n", a.State, a.Title, a.Checkout)
	}
	fmt.Fprintln(out, "launches:")
	for _, r := range s.Launches {
		state := r.State
		if r.Reason != "" {
			state += ": " + r.Reason
		}
		approval := "not approved"
		if r.Approved {
			approval = "approved"
		}
		fmt.Fprintf(out, "  %s %s  %s, %s  %s %s\n", r.Change, r.Role, state, approval, r.Session, r.At.Local().Format("15:04:05"))
	}
}
