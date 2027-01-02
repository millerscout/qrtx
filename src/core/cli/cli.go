// Package cli is the command-line front end shared by the qrtx binary and
// hosts that embed qrtx under their own command name.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/skills"
)

const topUsage = "Usage: %s verify-ast|graph|sync-from-code|mutate|change|skills|constitution|domain|tracker|docs|evidence|plugin|update|auto|init|config|install|remove|sync|workspace|orca|telemetry|version [--help]\n"

const (
	changeUsage       = "Usage: %s change new <slug> | list [--claims] | status [--change <slug>] | verify --change <slug> | score --change <slug> | review-packet --change <slug> [--json] [--out] | critic-packet --change <slug> [--json] [--out] | lint-active | propose-context --change <slug> [--json] [--refresh-graph] | finish-propose --change <slug> | finish-apply --change <slug> | run-validate --change <slug> | sync-base | defer --change <slug> <question> | tick --change <slug> <id>... [--undo] | handoff [--change <slug>] [--session <id>] [--role build|validate] [--delegate] [--here] [--from-chain] [--json] | wait --change <slug> [--timeout <minutes>] | chain --change <slug> [--resume] [--keep] [--quiet <seconds>] [--timeout <minutes>] | advance --change <slug> [--keep] [--release <n>] [--watch] [--json] | archive <slug> [--run-validate] [--quick-check] | cleanup <slug> [--branch <name>] [--dry-run]\n"
	skillsUsage       = "Usage: %s skills list | install [--dir <dir>] [--force] [--hooks [--shared|--global]] | refresh [--no-prompt]\n"
	constitutionUsage = "Usage: %[1]s constitution show [--json] | init [--force]\n" +
		"       %[1]s constitution propose \"<title>\" --evidence \"<text>\" [--body \"<text>\"]\n" +
		"       %[1]s constitution edit <id> [--title \"<title>\"] [--body \"<text>\"] [--evidence \"<text>\"]\n" +
		"       %[1]s constitution list [--pending] [--json]\n" +
		"       %[1]s constitution accept <id> --answer \"<the user's reply>\"\n" +
		"       %[1]s constitution reject <id> --why \"<reason>\"\n"
	configUsage = "Usage: %s config list [--json] | get <key> | set <key> <value> | unset <key> | edit\n" +
		"  edit asks each option with arrow keys, marks the current value and writes what changed.\n" +
		"  Shows and changes the options of this repository's .sdd.yaml: pr_mode, pr_sync,\n" +
		"  diff_check, edit_guard, handoff_in_app, handoff_model, handoff_effort, handoff_chain, apply_builder,\n" +
		"  apply_builder_model, pr_account, cleanup_ignore, session_rotate_at, session_rotate_at_phase\n" +
		"  and tracker.mirror.\n" +
		"  cleanup_ignore takes a comma-separated list, and set writes the whole list.\n" +
		"  unset goes back to the default.\n"
	initUsage = "Usage: %s init [--no-skills] [--no-constitution] [--set key=value]... [--tracker file|github|jira|planka|kaneo|plugin [tracker setup flags]]\n" +
		"  On a terminal it is a wizard: the tracker backend and each `config` option that is not\n" +
		"  set (cleanup_ignore aside) are lists (up/down, Enter, left goes back, Esc cancels), and\n" +
		"  a summary is confirmed before anything is written. With QRTX_PLAIN=1, TERM=dumb or on Windows it asks line\n" +
		"  questions instead. --set sets an option without asking.\n" +
		"  Installs the sdd skills under .claude/skills, writes sdd/constitution.md when the\n" +
		"  project has none, and registers the issues.jsonl merge driver in a git repository.\n" +
		"  When Orca runs and does not list the project, asks to add it (without a terminal it\n" +
		"  only prints the command).\n" +
		"  --tracker runs `tracker setup` too (github: --repo, --api-url, --token-env|--token-command;\n" +
		"  jira: --url, --project, --issue-type, --email-env, --token-env|--token-command;\n" +
		"  planka: --url, --board, --token-env|--token-command;\n" +
		"  kaneo: --url, --project, --token-env|--token-command; another plugin: --config key=value).\n" +
		"  When the backend changes and the old one holds issues, it asks to copy, keep or leave\n" +
		"  them; without a terminal pass --migrate copy|keep|none [--migrate-scope open|all].\n"
	graphUsage        = "Usage: %s graph\n  Writes the repository's package graph.\n"
	syncFromCodeUsage = "Usage: %s sync-from-code [--package <path>]... [--drifted-only]\n"
	orcaUsage         = "Usage: %s orca close-self --change <slug> [--wait] | --handed-off\n" +
		"  Closes the Orca chat this runs in, after a short delay: run it in the background as the last step.\n" +
		"  --change closes the chat that finished the change, only once origin's default branch holds its archive.\n" +
		"  --wait, when the archive is pushed and not merged, leaves a process behind that closes the chat,\n" +
		"  once it is idle, after the merge; it gives up after 14 days.\n" +
		"  --handed-off closes a chat whose work goes on in another session. With neither, nothing closes.\n" +
		"  It exits 0 and says so when the chat cannot be closed.\n"
	verifyASTUsage = "Usage: %s verify-ast [--package <path>]...\n"
	mutateUsage    = "Usage: %s mutate --package <path> [--package <path>]...\n"
)

// subUsage holds each subcommand's usage format (one %s: qrtx.CLIName).
var subUsage = map[string]string{
	"verify-ast":     verifyASTUsage,
	"graph":          graphUsage,
	"sync-from-code": syncFromCodeUsage,
	"mutate":         mutateUsage,
	"change":         changeUsage,
	"skills":         skillsUsage,
	"constitution":   constitutionUsage,
	"domain":         domainUsage,
	"tracker":        trackerUsage,
	"init":           initUsage,
	"config":         configUsage,
	"install":        installUsage,
	"remove":         installUsage,
	"sync":           syncUsage,
	"telemetry":      telemetryUsage,
	"docs":           docsUsage,
	"evidence":       evidenceUsage,
	"workspace":      workspaceUsage,
	"orca":           orcaUsage,
	"plugin":         pluginUsage,
	"update":         updateUsage,
	"auto":           autoUsage,
}

// helpRequested reports whether args hold -h or --help before a bare "--".
func helpRequested(args []string) bool {
	for _, a := range args {
		switch a {
		case "--":
			return false
		case "-h", "--help":
			return true
		}
	}
	return false
}

// Run executes one qrtx subcommand: verify-ast, graph, sync-from-code, mutate,
// change, skills, constitution, tracker, workspace, init, sync or telemetry. `-h` or `--help`
// anywhere before "--" prints the subcommand's usage on stdout and runs
// nothing. While telemetry is enabled, the command is also recorded locally.
func Run(args []string, stdout, stderr io.Writer) error {
	started := time.Now()
	err := dispatch(args, stdout, stderr)
	recordCommand(args, started, err != nil)
	return err
}

func dispatch(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, topUsage, qrtx.CLIName)
		return fmt.Errorf("missing subcommand")
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprintf(stdout, topUsage, qrtx.CLIName)
		return nil
	}
	switch args[0] {
	case "version", "--version":
		v := qrtx.CurrentVersion()
		if v == "" {
			v = "unknown"
		}
		fmt.Fprintf(stdout, "%s %s\n", qrtx.CLIName, v)
		return nil
	}
	if usage, ok := subUsage[args[0]]; ok && helpRequested(args[1:]) {
		fmt.Fprintf(stdout, usage, qrtx.CLIName)
		return nil
	}
	if args[0] == "change" {
		return runChange(args[1:], stdout, stderr)
	}
	if args[0] == "skills" {
		return runSkills(args[1:], stdout, stderr)
	}
	if args[0] == "constitution" {
		return runConstitution(args[1:], stdout, stderr)
	}
	if args[0] == "domain" {
		return runDomain(args[1:], stdout, stderr)
	}
	if args[0] == "tracker" {
		return runTracker(args[1:], stdout, stderr)
	}
	if args[0] == "docs" {
		return runDocs(args[1:], stdout, stderr)
	}
	if args[0] == "evidence" {
		return runEvidence(args[1:], stdout, stderr)
	}
	if args[0] == "workspace" {
		return runWorkspace(args[1:], stdout, stderr)
	}
	if args[0] == "orca" {
		return runOrcaCommand(args[1:], stdout, stderr)
	}
	if args[0] == "plugin" {
		return runPluginCmd(args[1:], stdout, stderr)
	}
	if args[0] == "self-update" {
		return errors.New("self-update was removed; run: qrtx update")
	}
	if args[0] == "update" {
		return runUpdate(args[1:], stdout, stderr)
	}
	if args[0] == "auto" {
		return runAuto(args[1:], stdout, stderr)
	}
	if args[0] == "init" {
		return runInit(args[1:], stdout, stderr)
	}
	if args[0] == "config" {
		return runConfig(args[1:], stdout, stderr)
	}
	if args[0] == "install" {
		return runInstall(args[1:], stdout, stderr)
	}
	if args[0] == "remove" {
		return runRemove(args[1:], stdout, stderr)
	}
	if args[0] == "sync" {
		return runSync(args[1:], stdout, stderr)
	}
	if args[0] == "telemetry" {
		return runTelemetry(args[1:], stdout, stderr)
	}
	switch args[0] {
	case "graph":
		root, err := qrtx.RepoRoot()
		if err != nil {
			return err
		}
		path, err := qrtx.WriteGraph(root)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "wrote %s\n", path)
		return nil
	case "sync-from-code":
		root, err := qrtx.RepoRoot()
		if err != nil {
			return err
		}
		var pkgs []string
		driftedOnly := false
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--package":
				i++
				if i < len(args) {
					pkgs = append(pkgs, args[i])
				}
			case "--drifted-only":
				driftedOnly = true
			}
		}
		if driftedOnly {
			return qrtx.SyncDriftedPackages(root, pkgs)
		}
		for _, pkg := range pkgs {
			if err := qrtx.SyncPackageFromCode(root, pkg); err != nil {
				return err
			}
		}
		if len(pkgs) == 0 {
			return qrtx.SyncDriftedPackages(root, nil)
		}
		return nil
	case "verify-ast":
		root, err := qrtx.RepoRoot()
		if err != nil {
			return err
		}
		var pkgs []string
		for i := 1; i < len(args); i++ {
			if args[i] == "--package" && i+1 < len(args) {
				pkgs = append(pkgs, args[i+1])
				i++
			}
		}
		return qrtx.VerifyAST(stdout, root, pkgs)
	case "mutate":
		root, err := qrtx.RepoRoot()
		if err != nil {
			return err
		}
		var pkgs []string
		for i := 1; i < len(args); i++ {
			if args[i] == "--package" && i+1 < len(args) {
				pkgs = append(pkgs, args[i+1])
				i++
			}
		}
		if len(pkgs) == 0 {
			return fmt.Errorf("qrtx mutate: pass --package <path> (repeatable)")
		}
		for _, pkg := range pkgs {
			if err := qrtx.MutatePackage(root, pkg); err != nil {
				return err
			}
		}
		return nil
	default:
		fmt.Fprintf(stderr, topUsage, qrtx.CLIName)
		return fmt.Errorf("unknown subcommand: %s", args[0])
	}
}

// changeHolders reads who holds each of slugs. It only informs, so claims that
// cannot be read are one warning and no marks.
func changeHolders(root string, slugs []string, who qrtx.SessionInfo, stderr io.Writer) map[string][]qrtx.ChangeHolder {
	if len(slugs) == 0 {
		return nil
	}
	held, warnings, err := qrtx.ChangeHolders(root, slugs, who, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "qrtx: cannot read claims, holders not shown: %v\n", err)
		return nil
	}
	for _, w := range warnings {
		fmt.Fprintf(stderr, "qrtx: %s\n", w)
	}
	return held
}

// holderLabels names each holding session once.
func holderLabels(holders []qrtx.ChangeHolder) string {
	var labels []string
	seen := map[string]bool{}
	for _, h := range holders {
		if !seen[h.Session] {
			seen[h.Session] = true
			labels = append(labels, h.Label())
		}
	}
	return strings.Join(labels, "; ")
}

// chooseChange is the change `change status` shows when none is named: the
// first free one. A caller with no session id skips nothing, because a claim
// of its own can look like another session's.
func chooseChange(slugs []string, held map[string][]qrtx.ChangeHolder, who qrtx.SessionInfo, stderr io.Writer) string {
	if who.Unattributed {
		return slugs[0]
	}
	var skipped []string
	for _, slug := range slugs {
		if len(held[slug]) == 0 {
			for _, line := range skipped {
				fmt.Fprintln(stderr, line)
			}
			return slug
		}
		skipped = append(skipped, fmt.Sprintf("qrtx: skipped %s, claimed by %s", slug, holderLabels(held[slug])))
	}
	fmt.Fprintf(stderr, "qrtx: every active change is held; showing %s\n", slugs[0])
	return slugs[0]
}

func runChange(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, changeUsage, qrtx.CLIName)
		return fmt.Errorf("missing change subcommand")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	switch args[0] {
	case "new":
		if len(args) < 2 {
			return fmt.Errorf("qrtx change new: pass change slug")
		}
		if err := qrtx.NewChange(root, args[1]); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "created sdd/changes/%s/\n", strings.TrimSpace(args[1]))
		warnWorkspaceLock(root, stderr)
		// A hosted tracker gets a card now, started; it only ever warns.
		qrtx.EnsureCardAfterNew(root, strings.TrimSpace(args[1]), stdout, stderr)
		return nil
	case "list":
		slugs, err := qrtx.ListChanges(root)
		if err != nil {
			return err
		}
		var held map[string][]qrtx.ChangeHolder
		if slices.Contains(args[1:], "--claims") {
			held = changeHolders(root, slugs, qrtx.ResolveSession(root, "", ""), stderr)
		}
		for _, slug := range slugs {
			if len(held[slug]) > 0 {
				_, _ = fmt.Fprintf(stdout, "%s\tclaimed by %s\n", slug, holderLabels(held[slug]))
				continue
			}
			_, _ = fmt.Fprintln(stdout, slug)
		}
		return nil
	case "status":
		slug := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "--change" && i+1 < len(args) {
				slug = args[i+1]
				i++
			}
		}
		who := qrtx.ResolveSession(root, "", "")
		var held map[string][]qrtx.ChangeHolder
		chosen := slug != ""
		if !chosen {
			slugs, err := qrtx.ListChanges(root)
			if err != nil {
				return err
			}
			if len(slugs) == 0 {
				return fmt.Errorf("no active SDD changes")
			}
			held = changeHolders(root, slugs, who, stderr)
			slug = chooseChange(slugs, held, who, stderr)
		}
		sum, err := qrtx.SummarizeChange(root, slug)
		if err != nil {
			return err
		}
		if chosen {
			held = changeHolders(root, []string{slug}, who, stderr)
		}
		out := map[string]any{
			"slug":        sum.Slug,
			"status":      sum.Status,
			"tasks_total": sum.TasksTotal,
			"tasks_done":  sum.TasksDone,
			"open_phase":  sum.OpenPhase,
		}
		if len(sum.Deferred) > 0 {
			out["deferred_questions"] = sum.Deferred
		}
		if len(held[slug]) > 0 {
			out["claimed_by"] = held[slug]
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	case "verify":
		slug := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "--change" && i+1 < len(args) {
				slug = args[i+1]
				i++
			}
		}
		if slug == "" && len(args) >= 2 && args[1] != "--change" {
			slug = args[1]
		}
		if slug == "" {
			return fmt.Errorf("qrtx change verify: pass --change <slug>")
		}
		if err := qrtx.CheckDomains(root); err != nil {
			return err
		}
		if err := qrtx.ValidateChangeManifest(root, slug); err != nil {
			return err
		}
		if w := qrtx.DomainWarning(root, strings.TrimSpace(slug)); w != "" {
			_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		_, _ = fmt.Fprintf(stdout, "qrtx change verify: OK (%s)\n", strings.TrimSpace(slug))
		return nil
	case "score":
		slug := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "--change" && i+1 < len(args) {
				slug = args[i+1]
				i++
			}
		}
		if slug == "" {
			return fmt.Errorf("qrtx change score: pass --change <slug>")
		}
		sc, err := qrtx.ScoreChangeManifest(root, slug)
		if err != nil {
			return err
		}
		out := qrtx.ScoreJSON(sc)
		enc := json.NewEncoder(stdout)
		return enc.Encode(out)
	case "review-packet":
		slug := ""
		asJSON, toFile := false, false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--change" && i+1 < len(args):
				slug = args[i+1]
				i++
			case args[i] == "--json":
				asJSON = true
			case args[i] == "--out":
				toFile = true
			}
		}
		if slug == "" {
			return fmt.Errorf("qrtx change review-packet: pass --change <slug>")
		}
		if toFile && !qrtx.ValidChangeSlug(slug) {
			return fmt.Errorf("qrtx change review-packet: invalid change slug %q", slug)
		}
		pkt, err := qrtx.BuildReviewPacket(root, slug)
		if err != nil {
			return err
		}
		warnWorkspaceLock(root, stderr)
		if toFile {
			return writeReviewPacket(root, pkt, asJSON, stdout)
		}
		if asJSON {
			return json.NewEncoder(stdout).Encode(pkt)
		}
		_, _ = fmt.Fprint(stdout, qrtx.FormatReviewPacket(pkt))
		return nil
	case "critic-packet":
		slug := ""
		asJSON, toFile := false, false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--change" && i+1 < len(args):
				slug = args[i+1]
				i++
			case args[i] == "--json":
				asJSON = true
			case args[i] == "--out":
				toFile = true
			}
		}
		if slug == "" {
			return fmt.Errorf("qrtx change critic-packet: pass --change <slug>")
		}
		if toFile && !qrtx.ValidChangeSlug(slug) {
			return fmt.Errorf("qrtx change critic-packet: invalid change slug %q", slug)
		}
		pkt, err := qrtx.BuildCriticPacket(root, slug)
		if err != nil {
			return err
		}
		if toFile {
			return writeCriticPacket(root, pkt, asJSON, stdout)
		}
		if asJSON {
			return json.NewEncoder(stdout).Encode(pkt)
		}
		_, _ = fmt.Fprint(stdout, qrtx.FormatCriticPacket(pkt))
		return nil
	case "lint-active":
		if err := qrtx.LintActiveChanges(root, stdout); err != nil {
			return err
		}
		return nil
	case "propose-context":
		slug := ""
		jsonOut := false
		refresh := false
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--change":
				i++
				if i < len(args) {
					slug = args[i]
				}
			case "--json":
				jsonOut = true
			case "--refresh-graph":
				refresh = true
			}
		}
		if slug == "" {
			return fmt.Errorf("qrtx change propose-context: pass --change <slug>")
		}
		rep, err := qrtx.ProposeContext(root, slug, qrtx.ProposeContextOpts{RefreshGraph: refresh})
		if err != nil {
			return err
		}
		warnWorkspaceLock(root, stderr)
		for _, w := range rep.Warnings {
			_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		if jsonOut {
			return qrtx.WriteProposeContextJSON(stdout, rep)
		}
		return qrtx.WriteProposeContextHuman(stdout, rep)
	case "finish-propose":
		slug := slugFromArgs(args[1:])
		if slug == "" {
			return fmt.Errorf("qrtx change finish-propose: pass --change <slug>")
		}
		return qrtx.FinishPropose(root, slug, stdout, stderr)
	case "finish-apply":
		slug := slugFromArgs(args[1:])
		if slug == "" {
			return fmt.Errorf("qrtx change finish-apply: pass --change <slug>")
		}
		return qrtx.FinishApply(root, slug, stdout, stderr)
	case "sync-base":
		return qrtx.SyncBase(root, stdout, stderr)
	case "defer":
		slug, question := "", []string{}
		for i := 1; i < len(args); i++ {
			if args[i] == "--change" && i+1 < len(args) {
				slug = args[i+1]
				i++
				continue
			}
			question = append(question, args[i])
		}
		if slug == "" {
			return fmt.Errorf("qrtx change defer: pass --change <slug> and the question")
		}
		id, err := qrtx.DeferQuestion(root, slug, strings.Join(question, " "))
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "deferred as task %s: answer it, then tick it\n", id)
		return nil
	case "tick":
		slug, undo, ids := "", false, []string{}
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--change" && i+1 < len(args):
				slug = args[i+1]
				i++
			case args[i] == "--undo":
				undo = true
			default:
				ids = append(ids, args[i])
			}
		}
		if slug == "" || len(ids) == 0 {
			return fmt.Errorf("qrtx change tick: pass --change <slug> and the task ids [--undo]")
		}
		res, err := qrtx.TickTasks(root, slug, ids, undo)
		if err != nil {
			return err
		}
		verb := "ticked"
		if undo {
			verb = "unticked"
		}
		if len(res.Changed) > 0 {
			_, _ = fmt.Fprintf(stdout, "%s %s\n", verb, strings.Join(res.Changed, " "))
		}
		for _, id := range res.Already {
			_, _ = fmt.Fprintf(stdout, "%s was already %s\n", id, verb)
		}
		return nil
	case "cleanup":
		return runChangeCleanup(root, args[1:], stdout)
	case "run-validate":
		slug := slugFromArgs(args[1:])
		if slug == "" {
			return fmt.Errorf("qrtx change run-validate: pass --change <slug>")
		}
		return qrtx.RunValidateTasks(root, slug, stdout, stderr)
	case "handoff":
		slug, session, role, delegate, asJSON := "", "", qrtx.HandoffRoleBuild, false, false
		fromChain, here := false, false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--here":
				here = true
			case args[i] == "--change" && i+1 < len(args):
				slug = args[i+1]
				i++
			case args[i] == "--from-chain":
				fromChain = true
			case args[i] == "--session" && i+1 < len(args):
				session = args[i+1]
				i++
			case args[i] == "--role":
				if i+1 >= len(args) {
					return fmt.Errorf("qrtx change handoff: --role needs a value: %s", strings.Join(qrtx.HandoffRoles, " or "))
				}
				role = args[i+1]
				i++
			case args[i] == "--delegate":
				delegate = true
			case args[i] == "--json":
				asJSON = true
			default:
				return fmt.Errorf("qrtx change handoff: unknown argument %q; pass [--change <slug>] [--session <id>] [--role build|validate] [--delegate] [--here] [--from-chain] [--json]", args[i])
			}
		}
		slug, err := qrtx.PickChange(root, slug)
		if err != nil {
			return fmt.Errorf("qrtx change handoff: %w", err)
		}
		who := qrtx.ResolveSession(root, session, "")
		if who.Unattributed {
			who.ID = ""
		}
		h, err := qrtx.WriteHandoffRole(root, slug, who.ID, role, delegate, fromChain, time.Now(), qrtx.HandoffOptions{Here: here, Record: true})
		if err != nil {
			return err
		}
		for _, w := range h.Warnings {
			_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		// On stderr, so that --json output stays valid.
		if h.NotesLines > qrtx.HandoffMaxNotes {
			_, _ = fmt.Fprintf(stderr, "warning: Notes are %d lines; keep them under %d\n", h.NotesLines, qrtx.HandoffMaxNotes)
		}
		if asJSON {
			return writeJSON(stdout, h)
		}
		// A child reads the in-app output too, so there no line of this head
		// tells the reader to start a session.
		lead := "Fill its Notes section, then start a fresh session with this prompt:"
		if h.App != nil {
			lead = "Fill its Notes section.\nThe prompt for the next session:"
		}
		if h.Held {
			// Nothing starts from a busy folder, so no prompt is handed out.
			_, _ = fmt.Fprintf(stdout, "wrote %s\nFill its Notes section.\n", h.Path)
		} else {
			_, _ = fmt.Fprintf(stdout, "wrote %s\n%s\n  %s\n", h.Path, lead, h.Prompt)
		}
		if h.Model != "" && !h.Held {
			_, _ = fmt.Fprintf(stdout, "Model: %s\n", h.Model)
		}
		// App is set only when handoff_in_app is true (and inside the desktop
		// app); otherwise the output is the prompt and the launch lines.
		if h.NoSteps != "" {
			_, _ = fmt.Fprintf(stdout, "No start steps: %s\n", h.NoSteps)
		}
		if h.App != nil {
			_, _ = fmt.Fprintf(stdout, "Steps for this session, in %s:\n", h.App.Folder)
			for _, s := range h.App.Steps {
				_, _ = fmt.Fprintf(stdout, "  %s\n", s)
			}
			if len(h.Launch) > 0 {
				_, _ = fmt.Fprintln(stdout, "Launch lines, for when the session could not be started:")
			}
		}
		for _, l := range h.Launch {
			_, _ = fmt.Fprintf(stdout, "%s: %s\n", l.Host, l.Command)
		}
		if len(h.Launch) == 0 && !h.Held {
			_, _ = fmt.Fprintln(stdout, "No agent CLI found on this machine: paste it into a new session.")
		}
		return nil
	case "wait":
		const flags = "--change <slug> [--timeout <minutes>]"
		var slug string
		var timeout time.Duration
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--change" && i+1 < len(args):
				slug = args[i+1]
				i++
			case args[i] == "--timeout" && i+1 < len(args):
				n, err := strconv.Atoi(args[i+1])
				if err != nil || n <= 0 {
					return fmt.Errorf("qrtx change wait: --timeout needs a whole number of minutes above 0, got %q", args[i+1])
				}
				timeout = time.Duration(n) * time.Minute
				i++
			case args[i] == "--change" || args[i] == "--timeout":
				return fmt.Errorf("qrtx change wait: %s needs a value; pass %s", args[i], flags)
			default:
				return fmt.Errorf("qrtx change wait: unknown argument %q; pass %s", args[i], flags)
			}
		}
		slug, err := qrtx.PickChange(root, slug)
		if err != nil {
			return fmt.Errorf("qrtx change wait: %w", err)
		}
		res, err := qrtx.WaitForBlockers(root, slug, qrtx.WaitOptions{Timeout: timeout}, stdout)
		for _, b := range res.Open {
			line := b.Ref
			if b.Slug != "" {
				line += " (" + b.Slug + ")"
			}
			if b.Title != "" {
				line += " " + b.Title
			}
			fmt.Fprintf(stdout, "open: %s\n", line)
		}
		if err != nil {
			return fmt.Errorf("qrtx change wait: %w", err)
		}
		if res.Note != "" {
			fmt.Fprintf(stdout, "no blockers open: %s\n", res.Note)
		} else {
			fmt.Fprintln(stdout, "no blockers open")
		}
		return nil
	case "chain":
		opt := qrtx.ChainOptions{}
		number := func(i int, name string) (int, error) {
			if i+1 >= len(args) {
				return 0, fmt.Errorf("qrtx change chain: %s needs a number", name)
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n <= 0 {
				return 0, fmt.Errorf("qrtx change chain: %s needs a whole number above 0, got %q", name, args[i+1])
			}
			return n, nil
		}
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--change" && i+1 < len(args):
				opt.Slug = args[i+1]
				i++
			case args[i] == "--change":
				return fmt.Errorf("qrtx change chain: --change needs a slug")
			case args[i] == "--resume":
				opt.Resume = true
			case args[i] == "--keep":
				opt.Keep = true
			case args[i] == "--quiet":
				n, err := number(i, "--quiet (seconds)")
				if err != nil {
					return err
				}
				opt.Quiet = time.Duration(n) * time.Second
				i++
			case args[i] == "--timeout":
				n, err := number(i, "--timeout (minutes)")
				if err != nil {
					return err
				}
				opt.Timeout = time.Duration(n) * time.Minute
				i++
			default:
				return fmt.Errorf("qrtx change chain: unknown argument %q; pass --change <slug> [--resume] [--keep] [--quiet <seconds>] [--timeout <minutes>]", args[i])
			}
		}
		slug, err := qrtx.PickChange(root, opt.Slug)
		if err != nil {
			return fmt.Errorf("qrtx change chain: %w", err)
		}
		opt.Slug = slug
		if err := qrtx.RunChain(root, opt, stdout); err != nil {
			return fmt.Errorf("qrtx change chain: %w", err)
		}
		return nil
	case "advance":
		const flags = "--change <slug> [--keep] [--release <n>] [--watch] [--json]"
		opt := qrtx.AdvanceOptions{}
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--change" && i+1 < len(args):
				opt.Slug = args[i+1]
				i++
			case args[i] == "--release" && i+1 < len(args):
				n, err := strconv.Atoi(args[i+1])
				if err != nil || n <= 0 {
					return fmt.Errorf("qrtx change advance: --release needs a phase number, got %q", args[i+1])
				}
				opt.Release = n
				i++
			case args[i] == "--keep":
				opt.Keep = true
			case args[i] == "--watch":
				opt.Watch = true
			case args[i] == "--json":
				opt.JSON = true
			default:
				return fmt.Errorf("qrtx change advance: unknown argument %q; pass %s", args[i], flags)
			}
		}
		slug, err := qrtx.PickChange(root, opt.Slug)
		if err != nil {
			return fmt.Errorf("qrtx change advance: %w", err)
		}
		opt.Slug = slug
		if err := qrtx.RunAdvance(root, opt, stdout); err != nil {
			return fmt.Errorf("qrtx change advance: %w", err)
		}
		return nil
	case "archive":
		slug := ""
		runValidate := false
		quickCheck := false
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--run-validate":
				runValidate = true
			case "--quick-check", "--quick-golden":
				quickCheck = true
			case "--change":
				i++
				if i < len(args) {
					slug = args[i]
				}
			default:
				if slug == "" && !strings.HasPrefix(args[i], "--") {
					slug = args[i]
				}
			}
		}
		if slug == "" {
			return fmt.Errorf("qrtx change archive: pass change slug")
		}
		if runValidate {
			if err := qrtx.RunValidateTasks(root, slug, stdout, stderr); err != nil {
				return err
			}
		}
		if quickCheck {
			if err := qrtx.RunQuickCheck(root, stdout, stderr); err != nil {
				return err
			}
		}
		if err := qrtx.CheckDomains(root); err != nil {
			return err
		}
		if w := qrtx.DomainWarning(root, strings.TrimSpace(slug)); w != "" {
			_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		linked := false
		if man, err := qrtx.ParseChangeFile(root, strings.TrimSpace(slug)); err == nil {
			linked = len(man.Issues) > 0
		}
		if err := qrtx.ArchiveChange(root, slug); err != nil {
			return err
		}
		// The session's next prompt hook asks for a fresh session.
		if who := qrtx.ResolveSession(root, "", ""); !who.Unattributed {
			state := readRotationState(root, who.ID)
			state.Archived = strings.TrimSpace(slug)
			writeRotationState(root, who.ID, state, time.Now())
		}
		_, _ = fmt.Fprintf(stdout, "archived sdd/changes/%s\n", strings.TrimSpace(slug))
		_, _ = fmt.Fprintln(stdout, "This change is done: start the next change in a new session, so it does not carry this one's context.")
		publishDocsAfterArchive(root, strings.TrimSpace(slug), stdout, stderr)
		if linked {
			t, err := qrtx.OpenTracker(root)
			if err != nil {
				fmt.Fprintf(stderr, "warning: tracker: %v; the writes stay queued (%s tracker outbox)\n", err, qrtx.CLIName)
				return nil
			}
			reportDrain(qrtx.DrainOutbox(root, t), stderr)
		}
		// This finishes what the queued writes could not: subtasks missing
		// before the archive. Without mirror: phases it does nothing.
		qrtx.MirrorAfterChange(root, strings.TrimSpace(slug), stderr)
		return nil
	default:
		fmt.Fprintf(stderr, changeUsage, qrtx.CLIName)
		return fmt.Errorf("unknown change subcommand: %s", args[0])
	}
}

// runChangeCleanup runs `change cleanup`. A dry run only plans: it sends no
// heartbeat, claims nothing and opens no tracker.
func runChangeCleanup(root string, args []string, stdout io.Writer) error {
	const usage = "cleanup <slug> [--branch <name>] [--dry-run]"
	slug, branch, dryRun := "", "", false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--branch" && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-"):
			branch = args[i+1]
			i++
		case args[i] == "--dry-run":
			dryRun = true
		case slug == "" && !strings.HasPrefix(args[i], "-"):
			slug = args[i]
		default:
			return fmt.Errorf("qrtx change cleanup: unknown argument %q; pass %s", args[i], usage)
		}
	}
	if slug == "" {
		return fmt.Errorf("qrtx change cleanup: pass %s", usage)
	}
	plan, err := qrtx.PlanCleanup(root, slug, branch, qrtx.ResolveSession(root, "", ""))
	if err != nil {
		return fmt.Errorf("qrtx change cleanup: %w", err)
	}
	for _, c := range plan.Checks {
		fmt.Fprintf(stdout, "check: %s\n", c)
	}
	for _, r := range plan.Refusals {
		fmt.Fprintf(stdout, "refused: %s\n", r)
	}
	if plan.Refused() {
		return fmt.Errorf("qrtx change cleanup %s: refused; nothing was changed", slug)
	}
	if dryRun {
		for _, s := range plan.Steps {
			fmt.Fprintf(stdout, "would %s\n", s)
		}
		return nil
	}
	return qrtx.RunCleanup(plan, stdout)
}

func slugFromArgs(args []string) string {
	slug := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--change" && i+1 < len(args) {
			return strings.TrimSpace(args[i+1])
		}
		if slug == "" && args[i] != "" && !strings.HasPrefix(args[i], "--") {
			slug = args[i]
		}
	}
	return strings.TrimSpace(slug)
}

// runSkills lists or installs the bundled agent skills.
func runSkills(args []string, stdout, stderr io.Writer) error {
	usage := func() { fmt.Fprintf(stderr, skillsUsage, qrtx.CLIName) }
	if len(args) == 0 {
		usage()
		return fmt.Errorf("missing skills subcommand")
	}
	switch args[0] {
	case "list":
		listSkills(stdout, stderr)
		return nil
	case "refresh":
		return runSkillsRefresh(args[1:], stdout)
	case "install":
		dir, force, hooks, shared, global := "", false, false, false, false
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--force":
				force = true
			case "--hooks":
				hooks = true
			case "--shared":
				shared = true
			case "--global":
				global = true
			case "--dir":
				i++
				if i >= len(args) {
					return fmt.Errorf("skills install: --dir needs a value")
				}
				dir = args[i]
			default:
				usage()
				return fmt.Errorf("unknown flag: %s", args[i])
			}
		}
		projectRoot := "" // the project the skills land in, when --dir is not given
		if global {
			switch {
			case !hooks:
				return fmt.Errorf("skills install: --global installs hooks only; pass --hooks --global")
			case shared:
				return fmt.Errorf("skills install: --global and --shared pick different settings files; pass one")
			case dir != "":
				return fmt.Errorf("skills install: --global installs hooks only and copies no skills; drop --dir")
			}
			return installGlobalHooks(stdout)
		}
		if dir == "" {
			root, err := qrtx.RepoRoot()
			if err != nil {
				return err
			}
			if isGlobalSkillsRoot(root) {
				return fmt.Errorf("skills install: %s is %s; name a directory with --dir, or run: %s install for the global skills", root, notProject, qrtx.CLIName)
			}
			dir = filepath.Join(root, ".claude", "skills")
			projectRoot = root
		}
		results, err := skills.Install(dir, force)
		for _, r := range results {
			_, _ = fmt.Fprintf(stdout, "%s %s\n", r.Action, r.Path)
		}
		if err == nil {
			err = skills.RecordStamp(dir, qrtx.CurrentVersion())
		}
		if err == nil && projectRoot != "" {
			rememberProject(projectRoot, stdout)
		}
		if err != nil || !hooks {
			return err
		}
		root, err := qrtx.RepoRoot()
		if err != nil {
			return err
		}
		name := "settings.local.json"
		if shared {
			name = "settings.json"
		}
		path := filepath.Join(root, ".claude", name)
		ensureHookShim(stdout)
		changed, err := skills.InstallHooks(path, hookCommand())
		if err != nil {
			return err
		}
		action := "unchanged"
		if changed {
			action = "updated"
		}
		_, _ = fmt.Fprintf(stdout, "%s %s (qrtx sync hooks)\n", action, path)
		if !shared {
			if added, err := ensureGitignored(root, ".claude/settings.local.json"); err != nil {
				return err
			} else if added {
				_, _ = fmt.Fprintf(stdout, "updated %s (ignores .claude/settings.local.json)\n", filepath.Join(root, ".gitignore"))
			}
			_, _ = fmt.Fprintf(stdout, "note: these hooks apply to this clone only; run with --shared to commit them in .claude/settings.json\n")
		}
		return nil
	default:
		usage()
		return fmt.Errorf("unknown skills subcommand: %s", args[0])
	}
}

// runConstitution shows the project's constitution or scaffolds one.
func runConstitution(args []string, stdout, stderr io.Writer) error {
	usage := func() { fmt.Fprintf(stderr, constitutionUsage, qrtx.CLIName) }
	if len(args) == 0 {
		usage()
		return fmt.Errorf("missing constitution subcommand")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	switch args[0] {
	case "show":
		asJSON := len(args) > 1 && args[1] == "--json"
		docs, err := qrtx.LoadConstitution(root)
		if err != nil {
			return err
		}
		warnWorkspaceLock(root, stderr)
		if asJSON {
			if docs == nil {
				docs = []qrtx.ConstitutionDoc{}
			}
			return json.NewEncoder(stdout).Encode(docs)
		}
		if len(docs) == 0 {
			_, _ = fmt.Fprintf(stdout, "no constitution (add %s or list files under `constitution:` in %s; `%s constitution init` writes a template)\n", qrtx.DefaultConstitutionFile, qrtx.RepoConfigFile, qrtx.CLIName)
			return nil
		}
		for _, d := range docs {
			if d.Scope != "" {
				_, _ = fmt.Fprintf(stdout, "%s (%s)\n", d.Path, d.Scope)
			} else {
				_, _ = fmt.Fprintln(stdout, d.Path)
			}
			for _, r := range d.Rules {
				_, _ = fmt.Fprintf(stdout, "  - %s\n", r)
			}
		}
		return nil
	case "init":
		force := len(args) > 1 && args[1] == "--force"
		path, err := qrtx.InitConstitution(root, force)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "wrote %s\n", path)
		return nil
	case "propose":
		pos := positionals(args[1:], "--body", "--evidence")
		if len(pos) != 1 {
			usage()
			return fmt.Errorf("constitution propose: pass one quoted rule title")
		}
		p, err := qrtx.ProposeRule(root, pos[0], flagValue(args, "--body"), flagValue(args, "--evidence"), time.Now())
		if err != nil {
			return err
		}
		if s := qrtx.ProposalSummary(p); s != "" {
			_, _ = fmt.Fprintf(stdout, "queued %s: %s — %s\n", p.ID, p.Title, s)
		} else {
			_, _ = fmt.Fprintf(stdout, "queued %s: %s\n", p.ID, p.Title)
		}
		return nil
	case "edit":
		pos := positionals(args[1:], "--title", "--body", "--evidence")
		if len(pos) != 1 {
			usage()
			return fmt.Errorf("constitution edit: pass one proposal id")
		}
		field := func(name string) *string {
			if !hasFlag(args, name) {
				return nil
			}
			v := flagValue(args, name)
			return &v
		}
		p, err := qrtx.EditProposal(root, pos[0], field("--title"), field("--body"), field("--evidence"))
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "edited %s [%s]\n", qrtx.ProposalLabel(p), p.Status)
		return nil
	case "list":
		list, err := qrtx.ListProposals(root, hasFlag(args, "--pending"))
		if err != nil {
			return err
		}
		if hasFlag(args, "--json") {
			if list == nil {
				list = []qrtx.ConstitutionProposal{}
			}
			return writeJSON(stdout, list)
		}
		if len(list) == 0 {
			_, _ = fmt.Fprintln(stdout, "no proposals")
			return nil
		}
		for _, p := range list {
			_, _ = fmt.Fprintf(stdout, "%s [%s] %s\n  evidence: %s\n", p.ID, p.Status, p.Title, p.Evidence)
			if body := strings.TrimSpace(p.Body); body != "" && body != p.Title {
				_, _ = fmt.Fprintf(stdout, "  body: %s\n", strings.ReplaceAll(body, "\n", "\n    "))
			}
			if p.Answer != "" {
				_, _ = fmt.Fprintf(stdout, "  answer: %s\n", p.Answer)
			}
			if p.Why != "" {
				_, _ = fmt.Fprintf(stdout, "  why: %s\n", p.Why)
			}
		}
		return nil
	case "accept":
		pos := positionals(args[1:], "--answer")
		if len(pos) != 1 {
			usage()
			return fmt.Errorf("constitution accept: pass one proposal id")
		}
		res, err := qrtx.AcceptProposal(root, pos[0], flagValue(args, "--answer"), time.Now())
		if err != nil {
			return err
		}
		if res.Already {
			_, _ = fmt.Fprintf(stdout, "%s is already accepted\n", res.ID)
			return nil
		}
		_, _ = fmt.Fprintf(stdout, "%s (%s) accepted as Rule %d in %s (not committed)\n", res.ID, res.Title, res.Rule, res.Path)
		if st, err := os.Stat(filepath.Join(root, "sdd", "changes")); err == nil && st.IsDir() {
			_, _ = fmt.Fprintln(stdout, "note: this edit must travel in an sdd plan (Rule 1); attach it to a change.")
		}
		return nil
	case "reject":
		pos := positionals(args[1:], "--why")
		if len(pos) != 1 {
			usage()
			return fmt.Errorf("constitution reject: pass one proposal id")
		}
		p, err := qrtx.RejectProposal(root, pos[0], flagValue(args, "--why"), time.Now())
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "%s (%s) rejected\n", p.ID, p.Title)
		return nil
	default:
		usage()
		return fmt.Errorf("unknown constitution subcommand: %s", args[0])
	}
}

// installGlobalHooks merges the sync hooks into the user-wide Claude Code
// settings, and notes project settings files that still run sync hooks of
// their own.
func installGlobalHooks(stdout io.Writer) error {
	cfg, err := claudeConfigDir()
	if err != nil {
		return err
	}
	ensureHookShim(stdout)
	command := hookCommand()
	if command != qrtx.CLIName && isTempBuild(strings.Trim(command, `"`)) {
		return fmt.Errorf("skills install --global: %s is not on PATH and this binary is a temporary build; install it first (go install github.com/millerscout/qrtx/src/qrtx@latest)", qrtx.CLIName)
	}
	path := filepath.Join(cfg, "settings.json")
	changed, err := skills.InstallHooks(path, command)
	if err != nil {
		return err
	}
	action := "unchanged"
	if changed {
		action = "updated"
	}
	_, _ = fmt.Fprintf(stdout, "%s %s (qrtx sync hooks)\n", action, path)
	root, err := qrtx.RepoRoot()
	if err != nil {
		return nil
	}
	for _, name := range []string{"settings.json", "settings.local.json"} {
		p := filepath.Join(root, ".claude", name)
		if same(p, path) {
			continue
		}
		if has, err := skills.HasSyncHooks(p); err == nil && has {
			_, _ = fmt.Fprintf(stdout, "note: %s also runs sync hooks; remove them so each hook runs once\n", p)
		}
	}
	return nil
}

// claudeConfigDir is where Claude Code keeps user settings:
// $CLAUDE_CONFIG_DIR, else ~/.claude.
func claudeConfigDir() (string, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Abs(d)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

// isTempBuild reports whether exe is a throwaway build (go run, go test):
// under the OS temp dir or a go-build directory.
func isTempBuild(exe string) bool {
	if strings.Contains(filepath.ToSlash(exe), "/go-build") {
		return true
	}
	return within(exe, os.TempDir())
}

func within(path, dir string) bool {
	p, d := canonical(path), canonical(dir)
	rel, err := filepath.Rel(d, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func same(a, b string) bool { return canonical(a) == canonical(b) }

func canonical(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(r, filepath.Base(p))
	}
	return p
}

// hookCommand is how installed hooks call qrtx: through the Windows launcher
// when it has been built, else by name when qrtx is on PATH, else by this
// binary's absolute path. It writes nothing: the commands that write hooks call
// ensureHookShim first.
func hookCommand() string {
	if shim := existingHookShim(); shim != "" {
		return fmt.Sprintf("%q", shim)
	}
	if p, err := exec.LookPath(qrtx.CLIName); err == nil && p != "" {
		return qrtx.CLIName
	}
	if exe, err := os.Executable(); err == nil {
		return fmt.Sprintf("%q", exe)
	}
	return qrtx.CLIName
}

// ensureGitignored appends entry to root/.gitignore unless git already
// ignores it. It reports whether it changed the file.
func ensureGitignored(root, entry string) (bool, error) {
	check := exec.Command("git", "check-ignore", "-q", entry)
	check.Dir = root
	if err := check.Run(); err == nil {
		return false, nil
	} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
		return false, nil // not a git repository, or no git
	}
	path := filepath.Join(root, ".gitignore")
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, entry+"\n"...)
	return true, os.WriteFile(path, b, 0o644)
}

// warnWorkspaceLock prints a warning for a missing, edited or stale workspace
// lock. It never fails the command.
func warnWorkspaceLock(root string, stderr io.Writer) {
	for _, w := range qrtx.WorkspaceLockWarnings(root, time.Now()) {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
	}
}
