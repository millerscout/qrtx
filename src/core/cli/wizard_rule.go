package cli

// The wizard's rows for the trackers configured in trackers.yaml: the list,
// the project pick and what a confirmed pick writes.

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	qrtx "github.com/millerscout/qrtx/src/core"
)

const (
	ruleRow       = "\x00rule\x00" // prefixes a rule row's pattern
	createProject = "\x00create"
	// newProjectID stands for a project that does not exist yet while the
	// switch and the migration are decided.
	newProjectID = "new-project"
)

// ruleRows are the configured trackers, the repository's matching one first,
// and whether that one is in force. An unreadable rules file is a note and no
// rows.
func (w *wizard) ruleRows(root string) (rows []row, inForce bool) {
	rules, err := qrtx.TrackerRules(root)
	if err != nil {
		fmt.Fprintf(w, "note: %v; its trackers are not listed\n", err)
		return nil, false
	}
	slices.SortStableFunc(rules, func(a, b qrtx.TrackerRuleInfo) int {
		switch {
		case a.Matches == b.Matches:
			return 0
		case a.Matches:
			return -1
		}
		return 1
	})
	for _, r := range rules {
		label := r.Backend
		if host, err := hostOf(r.URL); err == nil {
			label += " " + host
		}
		rows = append(rows, row{label: label + " (" + r.Match + ")", value: ruleRow + r.Match})
		inForce = inForce || r.InForce
	}
	return rows, inForce
}

// rulePick is the plan for a chosen rule row. A nil plan changes nothing: the
// rule already applies and names one fixed place.
func (w *wizard) rulePick(root, value string, args []string) (*setupPlan, error) {
	rules, err := qrtx.TrackerRules(root)
	if err != nil {
		return nil, err
	}
	match := strings.TrimPrefix(value, ruleRow)
	// A repeated pattern is the first one, as when the rules are applied.
	i := slices.IndexFunc(rules, func(r qrtx.TrackerRuleInfo) bool { return r.Match == match })
	if i < 0 {
		return nil, fmt.Errorf("tracker setup: the rule %s is gone", match)
	}
	r := rules[i]
	return w.plan(func() (*setupPlan, error) { return planRulePick(root, r, args, w) })
}

func planRulePick(root string, r qrtx.TrackerRuleInfo, args []string, stdout io.Writer) (*setupPlan, error) {
	w := activeWizard
	w.backend = r.Backend
	p := &setupPlan{root: root, backend: r.Backend, rule: &r, cfg: r.Config}
	have, err := qrtx.LoadRepoConfig(root)
	if err != nil {
		return nil, err
	}
	timeout := r.Timeout
	if timeout == 0 && r.Backend == "kaneo" {
		timeout = kaneoTimeout
	}
	if !r.NeedsPlace() {
		if r.InForce {
			fmt.Fprintf(stdout, "unchanged  the rule %s in %s already applies here\n", r.Match, r.File)
			return nil, nil
		}
		p.noBind = true
		p.migrate.Next = ruleBlock(r, r.Config, timeout, have.Tracker.Mirror)
		return p, detectRuleSwitch(p, args, stdout)
	}

	if _, oidcOn, loginOn, err := sourceFlags(p, args); err != nil {
		return nil, err
	} else {
		if p.host, err = hostOf(r.URL); err != nil {
			return nil, err
		}
		if err := ruleSources(p, args, stdout, oidcOn, loginOn); err != nil {
			return nil, err
		}
	}
	p.grant, p.scope = r.Workspace, r.Workspace

	id, name, create, err := w.pickProject(p, r, stdout)
	if err != nil {
		return nil, err
	}
	p.project = name
	cfg := map[string]any{"url": r.URL, "workspace": r.Workspace}
	if create {
		p.newProject = name
	} else {
		cfg["project"] = id
	}
	p.cfg = cfg
	if r.InForce {
		// Only the place file is written: no block, no switch, no migration.
		return p, qrtx.CheckRulePlace(root, r, id, name)
	}
	p.migrate.Next = ruleBlock(r, cfg, timeout, have.Tracker.Mirror)
	if create {
		// The switch is decided now, before anything is written, with a
		// placeholder id: the new project's own id cannot change the answer.
		// apply puts the real id in.
		cfg["project"] = newProjectID
	}
	return p, detectRuleSwitch(p, args, stdout)
}

// ruleBlock is the .sdd.yaml tracker block a rule that does not apply here is
// written as.
func ruleBlock(r qrtx.TrackerRuleInfo, cfg map[string]any, timeout int, mirror string) qrtx.TrackerConfig {
	if r.Mirror != "" {
		mirror = r.Mirror
	}
	return qrtx.TrackerConfig{Backend: r.Backend, Config: cfg, Timeout: timeout, Mirror: mirror}
}

// detectRuleSwitch is planSetup's last step for a rule's block.
func detectRuleSwitch(p *setupPlan, args []string, stdout io.Writer) error {
	rep, err := qrtx.DetectSwitch(p.root, p.migrate.Next)
	if err != nil {
		return err
	}
	p.rep, p.migrate.Next = rep, rep.Carry(p.migrate.Next)
	if rep.Host || !rep.Switch {
		return nil
	}
	return decideMigration(p, args, stdout)
}

// pickProject lists the projects of the rule's workspace, with the stored one,
// else the one named after the repository, highlighted.
func (w *wizard) pickProject(p *setupPlan, r qrtx.TrackerRuleInfo, stdout io.Writer) (id, name string, create bool, err error) {
	places, lerr := pickerPlaces(kaneoSource, p, r.URL, stdout)
	if lerr != nil {
		fmt.Fprintf(stdout, "could not list the projects (%v)\n", lerr)
	}
	repo, _ := qrtx.OriginRepo(p.root)
	parts := strings.Split(repo, "/")
	last := parts[len(parts)-1]
	named := func(n string) (string, bool) {
		for _, pl := range places {
			if strings.EqualFold(pl.Name, n) {
				return pl.ID, true
			}
		}
		return "", false
	}
	def, _ := named(last)
	stored, ok, err := qrtx.StoredTrackerPlace(p.root)
	if err != nil {
		return "", "", false, err
	}
	if ok && r.InForce && stored.URL == r.URL && stored.Parent == r.Workspace {
		def = stored.ID
	}

	v, err := w.ask(r.Backend+"/project", func() *field {
		f := &field{title: "Pick a project (type to filter)", filter: true, noun: "project"}
		want := def
		if old, ok := w.dropped[r.Backend+"/project"]; ok {
			want = old
		}
		for _, pl := range places {
			if pl.ID == want {
				f.cursor = len(f.rows)
			}
			f.rows = append(f.rows, row{label: pl.Label, detail: pl.Detail, value: pl.ID})
		}
		f.rows = append(f.rows,
			row{label: "create a new project", value: createProject, always: true},
			row{label: "type the id by hand", always: true})
		return f
	})
	if err != nil {
		return "", "", false, err
	}
	switch v {
	case createProject:
		if lerr != nil {
			fmt.Fprintln(stdout, "note: the project list could not be read, so a project of the same name will be adopted, not created again")
		}
		suggest := last
		if _, taken := named(suggest); taken && len(parts) > 1 {
			suggest = strings.Join(parts[len(parts)-2:], "/")
		}
		name, err = w.ask(r.Backend+"/project/name", func() *field {
			f := &field{title: "Name of the new project", def: suggest, check: func(n string) error {
				if n == "" {
					return errors.New("a name is needed here")
				}
				if _, taken := named(n); taken {
					return fmt.Errorf("the workspace already has a project %q; pick it, or name another", n)
				}
				return nil
			}}
			if old, ok := w.dropped[r.Backend+"/project/name"]; ok {
				f.def = old
			}
			return f
		})
		return "", name, true, err
	case "":
		id, err = w.text(r.Backend+"/project/id", "Kaneo project id (in the project's URL)", func(v string) error {
			if v == "" {
				return errors.New("a value is needed here")
			}
			// With the list in hand, an id outside it is not a project of
			// this workspace: refuse it before anything is stored.
			if lerr == nil {
				for _, pl := range places {
					if pl.ID == v {
						return nil
					}
				}
				return fmt.Errorf("%q is not a project of workspace %s", v, r.Workspace)
			}
			return nil
		})
		name = id
		for _, pl := range places {
			if pl.ID == id && pl.Name != "" {
				name = pl.Name
			}
		}
		return id, name, false, err
	}
	name = v
	for _, pl := range places {
		if pl.ID == v && pl.Name != "" {
			name = pl.Name
		}
	}
	return v, name, false, nil
}

// inForcePick reports a pick that is kept in the place file.
func inForcePick(p *setupPlan) bool { return p != nil && p.rule != nil && p.rule.InForce }

// ruleStays reports whether a rule is the repository's tracker once p is
// applied: one is in force now and p writes no block.
func ruleStays(root string, p *setupPlan) bool {
	if p != nil && !inForcePick(p) {
		return false
	}
	r, err := qrtx.RuleInForce(root)
	return err == nil && r != nil
}

// ruleSummary is what a rule pick will write.
func ruleSummary(root string, p *setupPlan) []string {
	r := p.rule
	var lines []string
	if r.NeedsPlace() {
		lines = append(lines, fmt.Sprintf("  workspace %s in the bindings of %s", r.Workspace, p.host))
		if p.newProject != "" {
			lines = append(lines, fmt.Sprintf("  create project %q in workspace %s on %s", p.newProject, r.Workspace, r.URL))
		} else {
			lines = append(lines, fmt.Sprintf("  project %q on %s", p.project, r.URL))
		}
	}
	if r.InForce {
		file, _ := qrtx.TrackerRulesFile()
		lines = append(lines, "  kept beside "+file+"; "+qrtx.RepoConfigFile+" is not changed")
		if n := qrtx.OpenFileIssues(root); n > 0 {
			lines = append(lines, fmt.Sprintf("  the %d open issues in %s are not copied", n, qrtx.IssuesFile))
		}
		return lines
	}
	lines = append(lines, "  "+qrtx.RepoConfigFile+" tracker: "+p.backend+" (from the rule "+r.Match+")")
	if m := p.migrate.Mode; m != "" {
		lines = append(lines, strings.TrimRight("  issues: "+m+" "+p.migrate.Scope, " "))
	}
	return lines
}

// apply writes a plan: a rule pick has its own order.
func apply(root string, p *setupPlan, args []string, stdout io.Writer) ([]step, error) {
	if p.rule == nil || !p.rule.NeedsPlace() {
		return applySetup(root, p, args, stdout)
	}
	// Bindings first: creating the project needs them.
	steps, declined, err := p.binder()(p, args, stdout)
	if err != nil {
		return steps, err
	}
	if declined {
		return nil, fmt.Errorf("tracker setup: declined; nothing was changed")
	}
	p.noBind = true
	id, _ := p.cfg["project"].(string)
	if p.newProject != "" {
		got, err := qrtx.EnsureProject(p.backend, map[string]any{"url": p.rule.URL, "workspace": p.rule.Workspace},
			p.newProject, p.rule.Workspace, placesTimeout)
		if err != nil {
			printSteps(stdout, steps)
			return steps, fmt.Errorf("tracker setup: the project %q was not created: %w", p.newProject, err)
		}
		id = got.ID
		steps = append(steps, step{"created", fmt.Sprintf("project %q (%s)", p.newProject, id)})
	}
	if !p.rule.InForce {
		p.cfg["project"] = id
		p.migrate.Next.Config = p.cfg
		rest, err := applySetup(root, p, args, stdout)
		printSteps(stdout, steps)
		return append(steps, rest...), err
	}
	file, changed, err := qrtx.SaveRulePlace(root, *p.rule, id, p.project)
	if err != nil {
		printSteps(stdout, steps)
		return steps, fmt.Errorf("tracker setup: %w", err)
	}
	steps = append(steps, step{actionOf(changed), fmt.Sprintf("%s project %s (%s)", file, p.project, id)})
	results, err := qrtx.CheckTracker(root, "", false)
	if err != nil {
		printSteps(stdout, steps)
		return steps, err
	}
	failed := 0
	for _, res := range results {
		mark := "pass"
		if !res.OK {
			mark, failed = "FAIL", failed+1
		}
		steps = append(steps, step{"check", mark + " " + res.Op + " " + res.Detail})
	}
	printSteps(stdout, steps)
	if failed > 0 {
		return steps, fmt.Errorf("tracker setup: %d check(s) failed", failed)
	}
	return steps, nil
}
