package cli

// The wizard: questions answered through the arrow-key widget, kept in a log.
// Back drops the last answer and runs the same collecting code again, which
// reads the earlier answers from the log. Collecting writes nothing.

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	qrtx "github.com/millerscout/qrtx/src/core"
)

// Seams: tests make the wizard run on scripted keys.
var (
	wizardCapable = terminalCapable
	enterRaw      = rawTerminal
)

var (
	errCancelled = errors.New("cancelled; nothing was written")
	errBack      = errors.New("back")
	// errAsked ends a credential step that only asks, before anything is written.
	errAsked = errors.New("asked")
)

// activeWizard is set while a wizard collects. need, the pickers, the
// migration and the credential questions ask through it.
var activeWizard *wizard

// backends are the ones the backend list offers; another plugin is named as
// `tracker setup <name>`.
var backends = []string{"file", "github", "jira", "planka", "kaneo"}

type answer struct{ id, value string }

type placesResult struct {
	places []qrtx.Place
	err    error
}

type wizard struct {
	term    io.Writer // the terminal itself
	log     []answer
	pos     int               // how much of the log this pass has used
	dropped map[string]string // answers Back removed, offered again
	stop    error             // errBack or errCancelled, until the pass ends
	backend string            // prefixes the ids of the setup questions
	places  map[string]placesResult

	planned    *setupPlan // the last plan, and the answers it was built from
	plannedLog []answer
}

// plan is build, once per set of its answers: Back on a later step must not
// run its plugin calls and commands again.
func (w *wizard) plan(build func() (*setupPlan, error)) (*setupPlan, error) {
	if n := len(w.plannedLog); w.planned != nil && len(w.log) >= n && slices.Equal(w.log[:n], w.plannedLog) {
		w.pos = n
		w.planned.confirmed = nil // asked again, from the log or the user
		return w.planned, nil
	}
	p, err := build()
	if err != nil || p == nil {
		return nil, err
	}
	w.planned, w.plannedLog = p, slices.Clone(w.log[:w.pos])
	return p, nil
}

func newWizard(stdout io.Writer) *wizard {
	return &wizard{term: stdout, dropped: map[string]string{}, places: map[string]placesResult{}}
}

// Write is the output of a pass. What an earlier pass already printed, before
// a replayed answer, is not printed again.
func (w *wizard) Write(b []byte) (int, error) {
	if w.pos < len(w.log) || w.stop != nil {
		return len(b), nil
	}
	return w.term.Write(b)
}

// run calls collect until it gets through without Back.
func (w *wizard) run(collect func() error) error {
	activeWizard = w
	defer func() { activeWizard = nil }()
	for {
		w.pos, w.stop = 0, nil
		err := collect()
		switch {
		case errors.Is(w.stop, errBack):
			continue
		case w.stop != nil:
			// Whatever a caller made of the interrupted question, this is why.
			return w.stop
		}
		return err
	}
}

// ask answers id from the log, or asks the field build makes.
func (w *wizard) ask(id string, build func() *field) (string, error) {
	if w.stop != nil {
		return "", w.stop
	}
	if w.pos < len(w.log) && w.log[w.pos].id == id {
		w.pos++
		return w.log[w.pos-1].value, nil
	}
	w.log = w.log[:w.pos]
	f := build()
	f.canBack = len(w.log) > 0
	o, err := runField(w.term, f)
	switch {
	case err != nil:
		w.stop = err
	case o == outDone:
		v := f.value()
		w.log = append(w.log, answer{id, v})
		w.pos++
		return v, nil
	case o == outBack:
		last := w.log[len(w.log)-1]
		w.log, w.stop = w.log[:len(w.log)-1], errBack
		w.pos = len(w.log)
		w.dropped[last.id] = last.value
	default:
		w.stop = errCancelled
	}
	return "", w.stop
}

// text asks for a line. An answer Back dropped is what Enter gives again.
func (w *wizard) text(id, title string, check func(string) error) (string, error) {
	return w.ask(id, func() *field {
		return &field{title: title, def: w.dropped[id], check: check}
	})
}

// choose asks for one of rows, with def highlighted, or the answer Back
// dropped.
func (w *wizard) choose(id, title, def string, rows []row) (string, error) {
	return w.ask(id, func() *field {
		f := &field{title: title, rows: rows}
		if old, ok := w.dropped[id]; ok {
			def = old
		}
		for i, r := range rows {
			if r.value == def && r.act == outMore {
				f.cursor = i
				break
			}
		}
		return f
	})
}

// confirm is a yes or no list with def highlighted.
func (w *wizard) confirm(id, title string, def bool) (bool, error) {
	d := "no"
	if def {
		d = "yes"
	}
	v, err := w.choose(id, title, d, []row{{label: "No", value: "no"}, {label: "Yes", value: "yes"}})
	return v == "yes", err
}

// pick is the filterable list of projects or boards. "" means the id is to be
// typed.
func (w *wizard) pick(id, noun string, places []qrtx.Place) (string, error) {
	return w.ask(id, func() *field {
		f := &field{title: "Pick a " + noun + " (type to filter)", filter: true, noun: noun}
		for _, p := range places {
			if p.ID == w.dropped[id] {
				f.cursor = len(f.rows)
			}
			f.rows = append(f.rows, row{label: p.Label, detail: p.Detail, value: p.ID})
		}
		if old, ok := w.dropped[id]; ok && old == "" {
			f.cursor = len(f.rows)
		}
		f.rows = append(f.rows, row{label: "type the id by hand", always: true})
		return f
	})
}

// summary lists what will be written and asks to write, go back or cancel.
func (w *wizard) summary(lines []string) error {
	fmt.Fprintln(w)
	for _, l := range lines {
		fmt.Fprintln(w, clean(l))
	}
	_, err := w.ask("summary", func() *field {
		return &field{title: "Write this?", rows: []row{
			{label: "Write", value: "write"},
			{label: "Back", value: "back", act: outBack},
			{label: "Cancel", value: "cancel", act: outCancel},
		}}
	})
	return err
}

// chooseBackend offers the configured trackers of trackers.yaml and then the
// backends; current is highlighted, or the rule in force. With keep, or when
// current is a plugin the list does not offer, the first row keeps the
// repository as it is and answers "". Where a rule is in force, keeping would
// keep the rule, so the file backend is a row that writes its block.
func (w *wizard) chooseBackend(root, current string, keep bool) (string, error) {
	var rows []row
	def := current
	if def == "" {
		def = "file"
	}
	configured, inForce := w.ruleRows(root)
	keepsFile := keep && current == "" && !inForce
	if keep && !inForce || current != "" && (keep || !slices.Contains(backends, current)) {
		label := "keep current (" + current + ")"
		if current == "" {
			label = "keep the file backend"
		}
		rows, def = []row{{label: label}}, ""
	}
	if inForce {
		def = configured[0].value
	}
	rows = append(rows, configured...)
	for _, b := range backends {
		if keepsFile && b == "file" {
			continue
		}
		rows = append(rows, row{label: b, value: b})
	}
	return w.choose("backend", "Issue tracker", def, rows)
}

// migration asks what to do with the issues of the backend being left.
func (w *wizard) migration(to string, rep qrtx.SwitchReport) (string, error) {
	id := "migrate/" + to + "/"
	if rep.Resume != "" && rep.Unreachable == nil {
		yes, err := w.confirm(id+"resume", "Resume that copy?", true)
		if err != nil || yes {
			return qrtx.MigrateCopy, err
		}
	}
	rows := []row{{label: "keep", detail: "leave them readable", value: qrtx.MigrateKeep}}
	if rep.Unreachable == nil {
		rows = append(rows, row{label: "copy", detail: "copy them to the new place", value: qrtx.MigrateCopy})
	}
	rows = append(rows, row{label: "none", detail: "leave them behind", value: qrtx.MigrateNone})
	return w.choose(id+"mode", "Move the issues?", qrtx.MigrateKeep, rows)
}

// confirmWrite settles a credential [y/N] question. show is what would be
// written. Under a wizard it only asks: the answer is kept on the plan, and
// errAsked stops the caller from writing.
func confirmWrite(p *setupPlan, args []string, stdout io.Writer, show, question, noTerminal string) (bool, error) {
	if p.confirmed != nil {
		return *p.confirmed, nil // shown and asked before the first write
	}
	fmt.Fprint(stdout, show)
	switch {
	case hasFlag(args, "--yes"):
		return true, nil
	case activeWizard != nil:
		ok, err := activeWizard.confirm(p.backend+"/bind", question, false)
		if err != nil {
			return false, err
		}
		p.confirmed = &ok
		return false, errAsked
	case isTerminal():
		return strings.HasPrefix(strings.ToLower(ask(stdout, question+" [y/N] ")), "y"), nil
	}
	return false, errors.New(noTerminal)
}

// askBinding asks the credential question of a plan, when there is one to ask,
// before anything is written.
func askBinding(p *setupPlan, args []string, stdout io.Writer) error {
	if p.noBind || hasFlag(args, "--yes") {
		return nil
	}
	_, _, err := p.binder()(p, args, stdout)
	if !errors.Is(err, errAsked) {
		return err // nil: the binding is already there
	}
	// A rule pick is nothing without its binding: stop before any write.
	if !*p.confirmed && p.rule != nil {
		return fmt.Errorf("tracker setup: declined; nothing was changed")
	}
	if !*p.confirmed && p.migrate.Mode == qrtx.MigrateCopy {
		return fmt.Errorf("tracker setup: copying to %s needs its credentials binding; nothing was changed", p.backend)
	}
	return nil
}

// wizardPlan is planSetup and its credential question under one wizard. It
// returns the arguments applySetup takes, the chosen backend first. A nil
// plan with no error keeps the tracker as it is.
func wizardPlan(root string, args []string, stdout io.Writer) (p *setupPlan, full []string, err error) {
	w := newWizard(stdout)
	err = w.run(func() error {
		p, full = nil, args // an earlier pass may have planned
		if len(positionals(args)) == 0 {
			have, err := qrtx.LoadRepoConfig(root)
			if err != nil {
				return err
			}
			current := strings.TrimSpace(have.Tracker.Backend)
			b, err := w.chooseBackend(root, current, false)
			if err != nil {
				return err
			}
			if b == "" {
				fmt.Fprintf(w, "unchanged  %s tracker block (%s)\n", qrtx.RepoConfigFile, current)
				return nil
			}
			if strings.HasPrefix(b, ruleRow) {
				if p, err = w.rulePick(root, b, args); err != nil || p == nil {
					return err
				}
				full = append([]string{p.backend}, args...)
				if err := w.summary(append([]string{"About to write in " + root + ":"}, ruleSummary(root, p)...)); err != nil {
					return err
				}
				return askBinding(p, full, w)
			}
			full = append([]string{b}, args...)
		}
		if p, err = w.plan(func() (*setupPlan, error) { return planSetup(root, full, w) }); err != nil {
			return err
		}
		return askBinding(p, full, w)
	})
	return p, full, err
}

// initPlan is what init's wizard collected.
type initPlan struct {
	setup     *setupPlan // nil keeps the tracker as it is
	setupArgs []string
	options   [][2]string // --set pairs, then the answers
	// orcaCLI and orcaMain are set when the user said yes to adding the
	// project to Orca.
	orcaCLI, orcaMain string
}

// wizardInit asks everything init needs and shows it, writing nothing.
func wizardInit(root string, args []string, sets [][2]string, stdout io.Writer) (res initPlan, err error) {
	w := newWizard(stdout)
	// Asked once: Back runs the questions again.
	cli, main, offer := orcaUnlisted(root, orcaListProbe)
	err = w.run(func() error {
		res = initPlan{options: append([][2]string(nil), sets...)}
		backend := flagValue(args, "--tracker")
		if backend == "" {
			have, err := qrtx.LoadRepoConfig(root)
			if err != nil {
				return err
			}
			if backend, err = w.chooseBackend(root, strings.TrimSpace(have.Tracker.Backend), true); err != nil {
				return err
			}
		}
		if strings.HasPrefix(backend, ruleRow) {
			var err error
			if res.setup, err = w.rulePick(root, backend, args); err != nil {
				return err
			}
			if res.setup != nil {
				res.setupArgs = append([]string{res.setup.backend}, args...)
			}
		} else if backend != "" {
			res.setupArgs = append([]string{backend}, args...)
			var err error
			if res.setup, err = w.plan(func() (*setupPlan, error) { return planSetup(root, res.setupArgs, w) }); err != nil {
				return err
			}
		}
		if err := w.askOptions(root, sets, &res); err != nil {
			return err
		}
		if offer {
			yes, err := w.confirm("orca/add", orcaQuestion(main), false)
			if err != nil {
				return err
			}
			if yes {
				res.orcaCLI, res.orcaMain = cli, main
			}
		}
		if len(w.log) > 0 {
			if err := w.summary(initSummary(root, args, res)); err != nil {
				return err
			}
		}
		if res.setup != nil {
			return askBinding(res.setup, res.setupArgs, w)
		}
		return nil
	})
	return res, err
}

// askOptions asks one question per option that .sdd.yaml does not set and no
// --set gives.
func (w *wizard) askOptions(root string, sets [][2]string, res *initPlan) error {
	if err := qrtx.ConfigEditable(root); err != nil {
		fmt.Fprintf(w, "note: %v; options were not asked\n", err)
		return nil
	}
	unset, err := qrtx.UnsetConfigOptions(root)
	if err != nil {
		return err
	}
	given := map[string]bool{}
	for _, s := range sets {
		given[s[0]] = true
	}
	for _, o := range unset {
		// Writing tracker.mirror would make a block, which turns the rule off.
		if given[o.Key] || o.NotOnInit || o.Key == "tracker.mirror" && ruleStays(root, res.setup) {
			continue
		}
		if err := qrtx.ConfigWritable(root, o); err != nil {
			fmt.Fprintf(w, "note: %v; not asked\n", err)
			continue
		}
		var rows []row
		def := choiceUnset
		if o.Values != nil && o.AskOnRefresh {
			// Enter writes these, so a refresh does not ask them again.
			def = o.Default
		} else {
			rows = []row{{label: unsetLabel(o), value: choiceUnset}}
		}
		v, err := w.askOption(o, def, append(rows, optionRows(o)...))
		if err != nil {
			return err
		}
		if v != choiceUnset {
			res.options = append(res.options, [2]string{o.Key, v})
		}
	}
	return nil
}

// Row values that are not option values.
const (
	choiceUnset = "\x00default"
	choiceKeep  = "\x00keep"
	choiceType  = "\x00type"
)

// unsetLabel is the row that leaves an option unset.
func unsetLabel(o qrtx.ConfigOption) string {
	if o.Default == "" {
		return "leave unset"
	}
	return "use default (" + o.Default + ")"
}

// optionRows lists the values an option can be set to.
func optionRows(o qrtx.ConfigOption) []row {
	values := o.Values
	typed := o.Typed
	if values == nil && typed == "" {
		if o.Check("inherit") == nil {
			values, typed = []string{"inherit", "off"}, "type a model id"
		} else {
			values, typed = []string{"off"}, "type a share (like 55%) or a token count"
		}
	}
	var rows []row
	for _, v := range values {
		rows = append(rows, row{label: v, value: v})
	}
	if typed != "" {
		rows = append(rows, row{label: typed, value: choiceType})
	}
	return rows
}

// askOption asks for one option and, when a value is to be typed, for that.
func (w *wizard) askOption(o qrtx.ConfigOption, def string, rows []row) (string, error) {
	id := "option/" + o.Key
	v, err := w.choose(id, o.Key+": "+o.Question, def, rows)
	if err != nil || v != choiceType {
		return v, err
	}
	return w.text(id+"/value", o.Key+": "+o.Allowed, o.Check)
}

// initSummary is what init will write.
func initSummary(root string, args []string, res initPlan) []string {
	lines := []string{"About to write in " + root + ":"}
	var parts []string
	if !hasFlag(args, "--no-skills") {
		parts = append(parts, "skills under .claude/skills")
	}
	if !hasFlag(args, "--no-constitution") {
		parts = append(parts, "the constitution, if there is none")
	}
	if inGit(root) {
		parts = append(parts, "the issues.jsonl merge driver")
	}
	for _, p := range parts {
		lines = append(lines, "  "+p)
	}
	if p := res.setup; p == nil {
		lines = append(lines, "  tracker: unchanged")
	} else if p.rule != nil {
		lines = append(lines, ruleSummary(root, p)...)
	} else {
		var cfg []string
		for k, v := range p.cfg {
			cfg = append(cfg, fmt.Sprintf("%s: %v", k, v))
		}
		sort.Strings(cfg)
		lines = append(lines, strings.TrimRight("  tracker: "+p.backend+"  "+strings.Join(cfg, ", "), " "))
		if m := p.migrate.Mode; m != "" {
			lines = append(lines, strings.TrimRight("  issues: "+m+" "+p.migrate.Scope, " "))
		}
	}
	for _, o := range res.options {
		lines = append(lines, "  "+o[0]+": "+o[1])
	}
	if res.orcaMain != "" {
		lines = append(lines, "  and outside it: add "+res.orcaMain+" to Orca")
	}
	return lines
}

// configEditWizard is `qrtx config edit`: every option with its current value
// marked; only what changed is written, in one replacement.
func configEditWizard(root string, stdout io.Writer) error {
	if err := qrtx.ConfigEditable(root); err != nil {
		return fmt.Errorf("config edit: %w", err)
	}
	values, err := qrtx.ReadConfigValues(root)
	if err != nil {
		return err
	}
	w := newWizard(stdout)
	var edits []qrtx.ConfigEdit
	err = w.run(func() error {
		edits = nil
		lines := []string{"About to change " + qrtx.RepoConfigFile + ":"}
		for _, have := range values {
			o, err := qrtx.FindConfigOption(have.Key)
			if err != nil {
				return err
			}
			if err := qrtx.ConfigWritable(root, o); err != nil {
				fmt.Fprintf(w, "note: %v; not asked\n", err)
				continue
			}
			rows := optionRows(o)
			// Never offer what Write would refuse, losing the other answers.
			if err := qrtx.CheckConfigUnset(root, o.Key); err != nil {
				fmt.Fprintf(w, "note: %v; \"use default\" is not offered\n", err)
			} else {
				rows = append([]row{{label: unsetLabel(o), value: choiceUnset}}, rows...)
			}
			current := choiceUnset
			if have.Source != "default" {
				current = choiceKeep
				for _, r := range rows {
					if have.Invalid == "" && r.value == have.Value {
						current = r.value
					}
				}
				if current == choiceKeep {
					label := "keep " + have.Value
					if have.Invalid != "" {
						label = "keep what the file says (invalid)"
					}
					rows = append([]row{{label: label, value: choiceKeep}}, rows...)
				}
			}
			for i := range rows {
				if rows[i].value == current {
					rows[i].detail = "current"
				}
			}
			v, err := w.askOption(o, current, rows)
			if err != nil {
				return err
			}
			switch {
			case v == current || v == choiceKeep:
			case v == choiceUnset:
				edits = append(edits, qrtx.ConfigEdit{Key: o.Key})
				lines = append(lines, "  "+o.Key+": use default")
			case have.Source == "default" || have.Invalid != "" || v != have.Value:
				value := v
				edits = append(edits, qrtx.ConfigEdit{Key: o.Key, Value: &value})
				lines = append(lines, "  "+o.Key+": "+v)
			}
		}
		if len(edits) == 0 {
			return nil
		}
		return w.summary(lines)
	})
	if err != nil {
		return err
	}
	if len(edits) == 0 {
		fmt.Fprintln(stdout, "nothing changed")
		return nil
	}
	if err := qrtx.EditConfig(root, edits); err != nil {
		return fmt.Errorf("config edit: %w", err)
	}
	for _, e := range edits {
		if e.Value == nil {
			fmt.Fprintf(stdout, "unset %s in %s\n", e.Key, qrtx.RepoConfigFile)
			continue
		}
		fmt.Fprintf(stdout, "set %s: %s in %s\n", e.Key, *e.Value, qrtx.RepoConfigFile)
	}
	return nil
}
