package qrtx

import (
	"encoding/json"
	"fmt"
	"strings"
)

// OrcaRecipe is one chore Orca runs on a schedule. Every prompt is read-only:
// it reports and changes nothing.
type OrcaRecipe struct {
	Name    string
	Trigger string
	Prompt  string
}

// OrcaRecipes are the chores `qrtx workspace automations` offers, in order.
var OrcaRecipes = []OrcaRecipe{
	{"update", "weekly", "Run `qrtx update --check` in this project and report in two lines whether a newer qrtx exists. Report only: change nothing."},
	{"outbox", "hourly", "Run `qrtx tracker outbox` in this project and report what is pending, if anything. Report only: change nothing."},
	{"backlog", "weekdays", "Run `qrtx tracker next --count 3` in this project and report the next ready issues with one line each. Report only: change nothing."},
}

// OrcaAutomation is one `automations create` call for a recipe.
type OrcaAutomation struct {
	Recipe string
	Name   string
	Args   []string
	Line   string
}

// OrcaAutomations is what `qrtx workspace automations` offers for a project.
type OrcaAutomations struct {
	CLI     string // "orca" when none was found
	Found   bool
	Main    string
	Project string
	Items   []OrcaAutomation
}

// OrcaAutomationLines builds the create call of each recipe in recipes.
func OrcaAutomationLines(cli, main, project, model, effort string, recipes []OrcaRecipe) []OrcaAutomation {
	var out []OrcaAutomation
	for _, r := range recipes {
		name := "qrtx " + r.Name + " " + project
		args := []string{"automations", "create", "--name", name, "--trigger", r.Trigger,
			"--prompt", r.Prompt, "--provider", "claude", "--workspace", "path:" + main}
		// A project automation rejects --model and --effort (they need --bot),
		// so the claude CLI gets them through --extra-agent-args, which Orca
		// stores and passes on (observed on `orca automations list`).
		if model != "" {
			extra := "--model " + model
			if effort != "" {
				extra += " --effort " + effort
			}
			args = append(args, "--extra-agent-args="+extra)
		}
		line := shellQuote(cli)
		for _, a := range args {
			line += " " + shellQuote(a)
		}
		out = append(out, OrcaAutomation{Recipe: r.Name, Name: name, Args: args, Line: line})
	}
	return out
}

// PlanOrcaAutomations resolves the project, its main checkout, the model and
// effort for handoffs, and the lines for recipe ("" = all). It writes nothing
// and does not call Orca.
func PlanOrcaAutomations(root, recipe string) (*OrcaAutomations, error) {
	recipes := OrcaRecipes
	if recipe != "" {
		recipes = nil
		var names []string
		for _, r := range OrcaRecipes {
			names = append(names, r.Name)
			if r.Name == recipe {
				recipes = []OrcaRecipe{r}
			}
		}
		if recipes == nil {
			return nil, fmt.Errorf("unknown recipe %q: choose one of %s", recipe, strings.Join(names, ", "))
		}
	}
	list, err := listWorktrees(root)
	if err != nil || len(list) == 0 {
		return nil, fmt.Errorf("%s is not in a git repository", root)
	}
	cfg, err := LoadRepoConfig(root)
	if err != nil {
		return nil, err
	}
	// The name comes from the main checkout, so every worktree of the project
	// asks for the same automations and none is created twice.
	main := canonicalRoot(list[0].Path)
	p := &OrcaAutomations{Main: main, Project: projectName(main, cfg)}
	model := cfg.HandoffModelID()
	effort := ""
	if model != "" {
		effort = cfg.HandoffEffortValue()
	}
	cli, _ := findOrcaCLI()
	p.Found = cli != ""
	p.CLI = cli
	if cli == "" {
		p.CLI = "orca"
	}
	p.Items = OrcaAutomationLines(p.CLI, p.Main, p.Project, model, effort, recipes)
	return p, nil
}

// OrcaAutomationNames returns the name of each automation Orca lists. An entry
// without a string name is an error: the caller must not guess that a recipe
// is absent.
func OrcaAutomationNames(cli string) ([]string, error) {
	raw, err := runOrca(cli, orcaCallTimeout, "automations", "list")
	if err != nil {
		return nil, err
	}
	var list struct {
		Automations []map[string]json.RawMessage `json:"automations"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("orca automations list: unreadable answer: %w", err)
	}
	var names []string
	for _, a := range list.Automations {
		var n string
		if json.Unmarshal(a["name"], &n) != nil || n == "" {
			return nil, fmt.Errorf("orca automations list: an entry has no name; the list could not be read")
		}
		names = append(names, n)
	}
	return names, nil
}

// OrcaAutomationCreate runs one `automations create` call.
func OrcaAutomationCreate(cli string, args []string) error {
	_, err := runOrca(cli, 2*orcaCallTimeout, args...)
	return err
}

// OrcaAutomationsApply creates each item whose name Orca does not list and
// says `created` or `exists` for it on say. It creates nothing when the list
// cannot be read.
func OrcaAutomationsApply(p *OrcaAutomations, say func(string)) error {
	if !p.Found {
		return fmt.Errorf("Orca CLI not found: nothing was created")
	}
	have, err := OrcaAutomationNames(p.CLI)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, n := range have {
		seen[n] = true
	}
	for _, it := range p.Items {
		if seen[it.Name] {
			say(it.Recipe + ": exists")
			continue
		}
		if err := OrcaAutomationCreate(p.CLI, it.Args); err != nil {
			return fmt.Errorf("%s: %w", it.Recipe, err)
		}
		say(it.Recipe + ": created")
	}
	return nil
}
