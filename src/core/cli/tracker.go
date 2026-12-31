package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const trackerUsage = "Usage: %s tracker list [--status <category>] [--change <slug>] [--all] [--json] | next [--count <n>] [--json] [--session <id>] | get <ref> [--json] | add <title> [--description <text>] [--priority <0-4>] [--label <name>]... [--parent <ref>] [--client-ref <ref>] | parent <ref> <parent-ref>|--none | domain <ref> <domain-id> | label add|remove <ref> <name>... | close <ref> [--canceled] | move <ref>... --to <status> | link <ref> <blocks|relates|duplicates> <ref> | unlink <ref> <type> <ref> | priority <ref> <0-4> | title <ref> <title> | retag [--yes] | relink [--dry-run] | start <ref> <slug> [--force] [--take] | card <slug> [--title <text>] | review <slug> | land [<slug>] | assign <ref> [--take] | unassign <ref> [--force] | from-deferred --change <slug> | mirror --change <slug> | outbox [--json] [--drop <seq>] | check [--backend <name>] [--read-only | --allow-writes] [--json] | init | setup [file|github|jira|planka|kaneo|plugin, a list on a terminal when left out] [flags] [--config key=value]... [--migrate copy|keep|none] [--migrate-scope open|all] | setup <backend> --global --match <host/owner/name*> [--url <url>] [--workspace <id>] | setup --global --forget <host/owner/name> | login <host> | logout <host> | secret set|clear <name> | merge-driver <base> <ours> <theirs>\n"

func runTracker(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, trackerUsage, qrtx.CLIName)
		return fmt.Errorf("missing tracker subcommand")
	}
	// merge-driver runs inside git merge; it needs no repository config.
	if args[0] == "merge-driver" {
		return trackerMergeDriver(args[1:])
	}
	// login and logout need no repository: the login belongs to the person and host.
	switch args[0] {
	case "login":
		return trackerLogin(args[1:], stdout)
	case "logout":
		return trackerLogout(args[1:], stdout)
	case "secret":
		return trackerSecret(args[1:], stdout)
	}
	// A rule is the person's own, so writing one needs no repository.
	if args[0] == "setup" && hasFlag(args, "--global") {
		return trackerSetupGlobal(args[1:], stdout)
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	if args[0] == "outbox" {
		return trackerOutbox(root, args[1:], stdout, stderr)
	}
	if args[0] == "init" {
		return trackerInit(root, stdout)
	}
	if args[0] == "setup" {
		_, err := trackerSetup(root, args[1:], stdout)
		return err
	}
	t, err := qrtx.OpenTracker(root)
	if err != nil {
		return err
	}
	for _, w := range t.Warnings() {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	drain := func() { reportDrain(qrtx.DrainOutbox(root, t), stderr) }
	drain()
	defer drain()
	asJSON := hasFlag(args, "--json")
	switch args[0] {
	case "list":
		f := qrtx.IssueFilter{Change: flagValue(args, "--change")}
		if st := flagValue(args, "--status"); st != "" {
			f.Categories = []string{st}
		} else if !hasFlag(args, "--all") {
			f.Categories = []string{qrtx.CategoryBacklog, qrtx.CategoryUnstarted, qrtx.CategoryStarted}
		}
		list, err := t.ListIssues(f)
		if err != nil {
			return err
		}
		// The listing above asked the plugin for its capabilities, so its scope
		// costs no further call.
		list = qrtx.WithRecentCreates(root, t.Backend, t.Scope(), f, list, t.GetIssue)
		qrtx.SortByPriority(list)
		// Phase subtasks are left out of the listing unless asked for; blocker
		// checks still see every open issue.
		shown := list
		if !hasFlag(args, "--all") && f.Change == "" {
			shown = qrtx.WithoutPhases(list)
		}
		// Domain parents have no change; only --all lists them.
		if !hasFlag(args, "--all") {
			shown = qrtx.WithoutDomains(shown)
		}
		if asJSON {
			return writeJSON(stdout, shown)
		}
		blockers := listBlockers(t, f, list, stderr)
		for _, is := range shown {
			fmt.Fprintf(stdout, "%s\t%s\t%s", t.Ref("", "", is.ID), is.Status.Category, is.Title)
			if is.Priority != nil && *is.Priority > 0 {
				fmt.Fprintf(stdout, "\tP%d", *is.Priority)
			}
			if len(is.Labels) > 0 {
				fmt.Fprintf(stdout, "\tlabels %s", strings.Join(is.Labels, ", "))
			}
			if who := qrtx.AssigneeLabel(is); who != "" {
				fmt.Fprintf(stdout, "\tassignee %s", who)
			}
			if by := blockers[t.Ref("", "", is.ID)]; len(by) > 0 && qrtx.OpenCategory(is.Status.Category) {
				fmt.Fprintf(stdout, "\tblocked by %s", strings.Join(by, ", "))
			}
			fmt.Fprintln(stdout)
		}
		return nil
	case "next":
		count := 1
		if v := flagValue(args, "--count"); v != "" {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || n < 1 {
				return fmt.Errorf("tracker next: --count %q is not a number of 1 or more", v)
			}
			count = n
		} else if hasFlag(args, "--count") {
			return fmt.Errorf("tracker next: --count needs a number of 1 or more")
		}
		who := qrtx.ResolveSession(root, flagValue(args, "--session"), "")
		next, warns, err := qrtx.NextIssues(t, root, who, time.Now(), count)
		for _, w := range warns {
			fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(stdout, next)
		}
		if len(next) == 0 {
			fmt.Fprintln(stderr, "no ready task")
			return nil
		}
		for _, is := range next {
			fmt.Fprintf(stdout, "%s\t%s\t%s", t.Ref("", "", is.ID), is.Status.Category, is.Title)
			if is.Priority != nil && *is.Priority > 0 {
				fmt.Fprintf(stdout, "\tP%d", *is.Priority)
			}
			if len(is.Labels) > 0 {
				fmt.Fprintf(stdout, "\tlabels %s", strings.Join(is.Labels, ", "))
			}
			fmt.Fprintln(stdout)
		}
		return nil
	case "get":
		ref := firstPositional(args[1:])
		if ref == "" {
			return fmt.Errorf("tracker get: pass an issue ref")
		}
		r, err := t.ResolveRef(ref)
		if err != nil {
			return err
		}
		impl, err := t.For(r.Backend, r.Scope)
		if err != nil {
			return err
		}
		is, err := impl.GetIssue(r.ID)
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(stdout, is)
		}
		fmt.Fprintf(stdout, "%s  [%s] %s\n", t.Ref(r.Backend, r.Scope, is.ID), is.Status.Category, is.Title)
		if is.Description != "" {
			fmt.Fprintf(stdout, "\n%s\n", is.Description)
		}
		if is.Priority != nil && *is.Priority > 0 {
			fmt.Fprintf(stdout, "  priority: %d\n", *is.Priority)
		}
		if len(is.Labels) > 0 {
			fmt.Fprintf(stdout, "  labels: %s\n", strings.Join(is.Labels, ", "))
		}
		if who := qrtx.AssigneeLabel(is); who != "" {
			fmt.Fprintf(stdout, "  assignee: %s\n", who)
		}
		if is.Parent != "" {
			fmt.Fprintf(stdout, "  parent: %s\n", t.Ref(r.Backend, r.Scope, is.Parent))
		}
		for _, l := range is.Links {
			fmt.Fprintf(stdout, "  %s %s\n", l.Type, t.Ref(r.Backend, r.Scope, l.ID))
		}
		for _, r := range displayRefs(is.Refs) {
			fields := []string{}
			for _, f := range []string{r.Repo, r.Project, r.Change, r.Role, r.Phase} {
				if f != "" {
					fields = append(fields, f)
				}
			}
			fmt.Fprintf(stdout, "  sdd: %s\n", strings.Join(fields, " "))
		}
		return nil
	case "add":
		title := firstPositional(args[1:], "--description", "--client-ref")
		if title == "" {
			return fmt.Errorf("tracker add: pass a title")
		}
		var priority *int
		if v := flagValue(args, "--priority"); v != "" {
			n, err := parsePriority(v)
			if err != nil {
				return fmt.Errorf("tracker add: %w", err)
			}
			priority = &n
		}
		// A new client_ref has never been sent, so the provider can skip its
		// duplicate lookup; --client-ref retries an earlier add safely.
		cref := flagValue(args, "--client-ref")
		fresh := cref == ""
		if fresh {
			cref = qrtx.NewClientRef(qrtx.RepoName(root), "", title, qrtx.NewNonce())
		}
		labels := flagValues(args, "--label")
		for _, l := range labels {
			if strings.TrimSpace(l) == "" {
				return fmt.Errorf("tracker add: a label name is empty")
			}
		}
		parent := ""
		if hasFlag(args, "--parent") {
			ref := flagValue(args, "--parent")
			if ref == "" {
				return fmt.Errorf("tracker add: --parent needs an issue ref")
			}
			retry := ""
			if !fresh {
				retry = cref
			}
			var err error
			if parent, err = qrtx.ParentForCreate(t, ref, retry); err != nil {
				return err
			}
		}
		is, err := t.CreateIssue(qrtx.CreateIssueInput{
			Parent:      parent,
			Title:       title,
			Labels:      labels,
			Description: flagValue(args, "--description"),
			Refs:        []qrtx.SDDRef{{Repo: qrtx.RepoName(root), Project: t.Project()}},
			Priority:    priority,
			ClientRef:   cref,
			Fresh:       fresh,
		})
		if err != nil {
			if qrtx.IsUnavailable(err) {
				extra := ""
				for _, l := range labels {
					extra += " --label " + shQuote(l)
				}
				if priority != nil {
					extra += fmt.Sprintf(" --priority %d", *priority)
				}
				if parent != "" {
					extra += " --parent " + shQuote(t.Ref("", "", parent))
				}
				fmt.Fprintf(stderr, "the issue may or may not have been created; to retry without a duplicate run:\n  %s tracker add %s --description %s%s --client-ref %s\n", qrtx.CLIName, shQuote(title), shQuote(flagValue(args, "--description")), extra, shQuote(cref))
			}
			return err
		}
		qrtx.RecordCreated(root, t.Backend, t.Scope(), is)
		fmt.Fprintf(stdout, "added %s\n", t.Ref("", "", is.ID))
		if missing := qrtx.MissingLabels(is.Labels, labels); len(missing) > 0 {
			return fmt.Errorf("tracker %s did not store label %q on %s (create_issue ignored labels)", t.Backend, missing[0], t.Ref("", "", is.ID))
		}
		if parent != "" {
			return qrtx.CheckParent(t, is, parent)
		}
		return nil
	case "close":
		ref := firstPositional(args[1:])
		if ref == "" {
			return fmt.Errorf("tracker close: pass an issue ref")
		}
		r, err := t.ResolveRef(ref)
		if err != nil {
			return err
		}
		impl, err := t.For(r.Backend, r.Scope)
		if err != nil {
			return err
		}
		cat := qrtx.CategoryCompleted
		if hasFlag(args, "--canceled") {
			cat = qrtx.CategoryCanceled
		}
		is, err := impl.TransitionIssue(r.ID, cat, t.Native(cat))
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s %s\n", t.Ref(r.Backend, r.Scope, is.ID), is.Status.Category)
		return nil
	case "move":
		return trackerMove(root, t, args[1:], stdout, stderr)
	case "link", "unlink":
		pos := positionals(args[1:])
		if len(pos) != 3 {
			return fmt.Errorf("tracker %s: pass <ref> <%s> <ref>", args[0], strings.Join(qrtx.LinkTypes, "|"))
		}
		remove := args[0] == "unlink"
		is, err := qrtx.SetLink(t, pos[0], pos[1], pos[2], remove)
		if err != nil {
			return err
		}
		a, err := t.ResolveRef(pos[0])
		if err != nil {
			return err
		}
		verb := "linked"
		if remove {
			verb = "unlinked"
		}
		b, err := t.ResolveRef(pos[2])
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s %s %s %s\n", verb, t.Ref(a.Backend, a.Scope, is.ID), pos[1], t.Ref(b.Backend, b.Scope, b.ID))
		return nil
	case "label":
		pos := positionals(args[1:])
		if len(pos) < 3 || pos[0] != "add" && pos[0] != "remove" {
			return fmt.Errorf("tracker label: pass add|remove <ref> <name>...")
		}
		var add, remove []string
		if pos[0] == "add" {
			add = pos[2:]
		} else {
			remove = pos[2:]
		}
		is, err := qrtx.SetLabels(t, pos[1], add, remove)
		if err != nil {
			return err
		}
		r, err := t.ResolveRef(pos[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s labels: %s\n", t.Ref(r.Backend, r.Scope, is.ID), strings.Join(is.Labels, ", "))
		return nil
	case "parent":
		pos := positionals(args[1:])
		none := hasFlag(args, "--none")
		if none && len(pos) != 1 || !none && len(pos) != 2 {
			return fmt.Errorf("tracker parent: pass <ref> <parent-ref>, or <ref> --none")
		}
		parent := ""
		if !none {
			parent = pos[1]
		}
		is, err := qrtx.SetParent(t, pos[0], parent)
		if err != nil {
			return err
		}
		r, err := t.ResolveRef(pos[0])
		if err != nil {
			return err
		}
		if is.Parent == "" {
			fmt.Fprintf(stdout, "%s has no parent\n", t.Ref(r.Backend, r.Scope, is.ID))
		} else {
			fmt.Fprintf(stdout, "%s parent %s\n", t.Ref(r.Backend, r.Scope, is.ID), t.Ref(r.Backend, r.Scope, is.Parent))
		}
		return nil
	case "domain":
		pos := positionals(args[1:])
		if len(pos) != 2 {
			return fmt.Errorf("tracker domain: pass <ref> <domain-id>")
		}
		res, err := qrtx.AssignDomain(t, pos[0], pos[1])
		if err != nil {
			return err
		}
		switch {
		case res.Already:
			fmt.Fprintf(stdout, "%s already under domain %s (%s)\n", res.Ref, pos[1], res.Parent)
		case res.ParentCreated:
			fmt.Fprintf(stdout, "%s under domain %s (created %s)\n", res.Ref, pos[1], res.Parent)
		default:
			fmt.Fprintf(stdout, "%s under domain %s (%s)\n", res.Ref, pos[1], res.Parent)
		}
		return nil
	case "title":
		pos := positionals(args[1:])
		if len(pos) != 2 {
			return fmt.Errorf("tracker title: pass <ref> <title>, with the title quoted")
		}
		is, err := qrtx.SetTitle(t, pos[0], pos[1])
		if err != nil {
			return err
		}
		r, err := t.ResolveRef(pos[0])
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s %s\n", t.Ref(r.Backend, r.Scope, is.ID), is.Title)
		return nil
	case "retag":
		write := hasFlag(args, "--yes")
		for _, a := range args[1:] {
			if a != "--yes" {
				return fmt.Errorf("tracker retag: unknown argument %q (only --yes)", a)
			}
		}
		res, err := qrtx.Retag(t, qrtx.RetagOptions{Write: write, Out: stdout})
		if err != nil {
			return err
		}
		for _, s := range res.Skipped {
			fmt.Fprintf(stdout, "skipped %s\n", s)
		}
		for _, s := range res.Failed {
			fmt.Fprintf(stderr, "failed %s\n", s)
		}
		verb := "retagged"
		if !write {
			verb = "would retag"
		}
		fmt.Fprintf(stdout, "%s %d issues; %d skipped, %d failed\n", verb, res.Issues, len(res.Skipped), len(res.Failed))
		if !write && res.Issues > 0 {
			fmt.Fprintln(stdout, "nothing was written; run with --yes to apply")
		}
		if res.Truncated {
			return fmt.Errorf("tracker retag: the listing stopped at the page limit, so more issues may remain")
		}
		if n := len(res.Skipped) + len(res.Failed); n > 0 && (write || len(res.Failed) > 0) {
			return fmt.Errorf("tracker retag: %d issues kept their titles", n)
		}
		return nil
	case "relink":
		dry := hasFlag(args, "--dry-run")
		res, err := qrtx.Relink(t, qrtx.RelinkOptions{DryRun: dry, Out: stdout})
		if err != nil {
			return err
		}
		for _, s := range res.Skipped {
			fmt.Fprintf(stdout, "skipped %s\n", s)
		}
		for _, s := range res.Failed {
			fmt.Fprintf(stderr, "failed %s\n", s)
		}
		verb := "relinked"
		if dry {
			verb = "would relink"
		}
		fmt.Fprintf(stdout, "%s %d links on %d issues; %d skipped, %d failed\n", verb, res.Links, res.Issues, len(res.Skipped), len(res.Failed))
		if len(res.Failed) > 0 {
			return fmt.Errorf("tracker relink: %d links failed; run it again", len(res.Failed))
		}
		return nil
	case "priority":
		pos := positionals(args[1:])
		if len(pos) != 2 {
			return fmt.Errorf("tracker priority: pass <ref> <0-4>")
		}
		n, err := parsePriority(pos[1])
		if err != nil {
			return fmt.Errorf("tracker priority: %w", err)
		}
		is, err := qrtx.SetPriority(t, pos[0], n)
		if err != nil {
			return err
		}
		r, err := t.ResolveRef(pos[0])
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s priority %d\n", t.Ref(r.Backend, r.Scope, is.ID), n)
		return nil
	case "start":
		pos := positionals(args[1:])
		if len(pos) != 2 {
			return fmt.Errorf("tracker start: pass <ref> <slug>")
		}
		res, err := qrtx.StartFromIssueWith(root, t, pos[0], pos[1], qrtx.StartOptions{Force: hasFlag(args, "--force"), Take: hasFlag(args, "--take")})
		if err != nil {
			return err
		}
		for _, w := range res.Warnings {
			fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		if res.Created {
			fmt.Fprintf(stdout, "created sdd/changes/%s/\n", res.Slug)
		}
		if res.Forced {
			if len(res.Blockers) > 0 {
				fmt.Fprintf(stdout, "forced: %s is blocked by %s\n", res.Ref, strings.Join(res.Blockers, ", "))
			} else {
				fmt.Fprintf(stdout, "forced: could not check whether %s is blocked\n", res.Ref)
			}
		}
		if res.LeftAssigned != "" {
			fmt.Fprintf(stdout, "forced: %s is assigned to %s, left as it is\n", res.Ref, res.LeftAssigned)
		}
		if res.Taken {
			fmt.Fprintf(stdout, "taking %s: you will replace its assignee\n", res.Ref)
		}
		fmt.Fprintf(stdout, "linked %s to %s\n", res.Ref, res.Slug)
		for _, a := range res.AlsoActive {
			where := ""
			if a.Worktree != "" {
				where = " (worktree " + a.Worktree + ")"
			}
			fmt.Fprintf(stderr, "warning: %s is also linked to active change %s%s\n", res.Ref, a.Slug, where)
		}
		return nil
	case "card":
		slug := firstPositional(args[1:], "--title")
		if slug == "" {
			return fmt.Errorf("tracker card: pass <slug>")
		}
		pos := []string{slug}
		res, err := qrtx.EnsureCard(root, t, pos[0], flagValue(args, "--title"))
		// A tracker that fails never blocks the change: report and carry on.
		if err != nil {
			fmt.Fprintf(stderr, "warning: no card for %s: %v\n", pos[0], err)
			fmt.Fprintf(stdout, "no card; carry on with `%s change new %s` and run `%s tracker card %s` later\n", qrtx.CLIName, pos[0], qrtx.CLIName, pos[0])
			return nil
		}
		if res.Ref == "" {
			fmt.Fprintf(stdout, "no card: %s\n", res.Skipped)
			return nil
		}
		for _, w := range res.Start.Warnings {
			fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		fmt.Fprintf(stdout, "card %s started for %s\n", res.Ref, pos[0])
		return nil
	case "review":
		pos := positionals(args[1:])
		if len(pos) != 1 {
			return fmt.Errorf("tracker review: pass <slug>")
		}
		if t.ReviewStatus() == "" {
			fmt.Fprintf(stdout, "tracker.review_status is not set; nothing to move\n")
			return nil
		}
		n, err := qrtx.QueueReview(root, pos[0])
		if err != nil {
			return err
		}
		drain()
		fmt.Fprintf(stdout, "queued %d move(s) to %s\n", n, t.ReviewStatus())
		return nil
	case "land":
		pos := positionals(args[1:])
		if len(pos) > 1 {
			return fmt.Errorf("tracker land: pass at most one <slug>")
		}
		slug := ""
		if len(pos) == 1 {
			slug = pos[0]
		}
		if w := qrtx.LandWarning(root); w != "" {
			fmt.Fprintf(stderr, "warning: %s\n", w)
		}
		res, err := qrtx.QueueLand(root, slug)
		if err != nil {
			return err
		}
		drain()
		for _, ref := range res.Refs {
			fmt.Fprintf(stdout, "landed %s\n", ref)
		}
		if len(res.Refs) == 0 {
			fmt.Fprintf(stdout, "nothing to land\n")
		}
		return nil
	case "assign", "unassign":
		pos := positionals(args[1:])
		if len(pos) != 1 {
			return fmt.Errorf("tracker %s: pass an issue ref", args[0])
		}
		assign := args[0] == "assign"
		override := hasFlag(args, "--take")
		if !assign {
			override = hasFlag(args, "--force")
		}
		is, err := qrtx.SetAssignee(t, pos[0], assign, override)
		if err != nil {
			return err
		}
		r, err := t.ResolveRef(pos[0])
		if err != nil {
			return err
		}
		if who := qrtx.AssigneeLabel(is); who != "" {
			fmt.Fprintf(stdout, "%s assignee %s\n", t.Ref(r.Backend, r.Scope, is.ID), who)
		} else {
			fmt.Fprintf(stdout, "%s unassigned\n", t.Ref(r.Backend, r.Scope, is.ID))
		}
		return nil
	case "from-deferred":
		slug := flagValue(args, "--change")
		if slug == "" {
			return fmt.Errorf("tracker from-deferred: pass --change <slug>")
		}
		n, err := qrtx.QueueDeferredIssues(root, t, slug)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "queued %d deferred issue(s) for %s\n", n, slug)
		return nil
	case "mirror":
		slug := strings.TrimSpace(flagValue(args, "--change"))
		if slug == "" {
			return fmt.Errorf("tracker mirror: pass --change <slug>")
		}
		if err := qrtx.CheckMirrorChange(root, slug); err != nil {
			return fmt.Errorf("tracker mirror: %w", err)
		}
		qrtx.ReportMirror(root, slug, stderr)
		return nil
	case "check":
		var results []qrtx.CheckResult
		var err error
		switch {
		case hasFlag(args, "--read-only") && hasFlag(args, "--allow-writes"):
			return fmt.Errorf("tracker check: --read-only and --allow-writes cannot be combined")
		case hasFlag(args, "--read-only"):
			results, err = qrtx.CheckTrackerReadOnly(root, flagValue(args, "--backend"))
		default:
			results, err = qrtx.CheckTracker(root, flagValue(args, "--backend"), hasFlag(args, "--allow-writes"))
		}
		if err != nil {
			return err
		}
		if b := flagValue(args, "--backend"); b == "" || b == t.Backend {
			results = append(results, placeResult(root)...)
		}
		if asJSON {
			if err := writeJSON(stdout, results); err != nil {
				return err
			}
		}
		failed := 0
		for _, r := range results {
			mark := "pass"
			if !r.OK {
				mark = "FAIL"
				failed++
			}
			if !asJSON {
				fmt.Fprintf(stdout, "%s  %s  %s\n", mark, r.Op, r.Detail)
			}
		}
		// Advisory lines never change the result; JSON output keeps its shape,
		// so there they go to stderr.
		for _, w := range qrtx.CredentialWarnings(time.Now()) {
			if asJSON {
				fmt.Fprintf(stderr, "WARN  %s\n", w)
			} else {
				fmt.Fprintf(stdout, "WARN  %s\n", w)
			}
		}
		if failed > 0 {
			return fmt.Errorf("tracker check: %d operation(s) failed", failed)
		}
		return nil
	default:
		fmt.Fprintf(stderr, trackerUsage, qrtx.CLIName)
		return fmt.Errorf("unknown tracker subcommand: %s", args[0])
	}
}

// trackerMove runs tracker move: every card is printed, moved or not.
func trackerMove(root string, t *qrtx.Tracker, args []string, stdout, stderr io.Writer) error {
	to, flags := "", 0
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--to":
			flags++
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				to = strings.TrimSpace(args[i+1])
				i++
			}
		case strings.HasPrefix(a, "--"):
			// An ignored --dry-run would write what the caller did not ask for.
			return fmt.Errorf("tracker move: unknown flag %s; use move <ref>... --to <status>", a)
		}
	}
	refs := positionals(args, "--to")
	if flags != 1 || to == "" || len(refs) == 0 {
		return fmt.Errorf("tracker move: pass <ref>... --to <status>")
	}
	results, err := qrtx.MoveIssues(root, t, refs, to)
	if err != nil {
		return fmt.Errorf("tracker move: %w", err)
	}
	failed := 0
	for _, r := range results {
		if r.Err != nil {
			failed++
			var ae *qrtx.AdapterError
			switch {
			case r.Unknown:
				fmt.Fprintf(stderr, "%s: outcome unknown: %v\n", r.Ref, r.Err)
			default:
				fmt.Fprintf(stderr, "%s: %v; it reads back as %s\n", r.Ref, r.Err, qrtx.StatusLabel(r.To))
			}
			if errors.As(r.Err, &ae) && ae.Code == qrtx.ErrCodeInvalidTransition && len(ae.Allowed) > 0 {
				fmt.Fprintf(stderr, "  allowed: %s\n", strings.Join(ae.Allowed, ", "))
			}
			continue
		}
		if r.From == r.To {
			fmt.Fprintf(stdout, "%s stays %s\n", r.Ref, qrtx.StatusLabel(r.To))
		} else {
			fmt.Fprintf(stdout, "%s %s -> %s\n", r.Ref, qrtx.StatusLabel(r.From), qrtx.StatusLabel(r.To))
		}
		if r.Warn != nil {
			fmt.Fprintf(stderr, "%s: the card changed, but the write reported an error: %v\n", r.Ref, r.Warn)
		}
		if to == qrtx.CategoryBacklog && r.To.Category == qrtx.CategoryUnstarted {
			fmt.Fprintf(stderr, "%s: this backend reads backlog as unstarted\n", r.Ref)
		}
		if r.Assignee != "" && (r.To.Category == qrtx.CategoryBacklog || r.To.Category == qrtx.CategoryUnstarted) {
			fmt.Fprintf(stderr, "%s is still assigned to %s, so tracker next skips it; run `%s tracker unassign %s` to free it\n", r.Ref, r.Assignee, qrtx.CLIName, r.Ref)
		}
	}
	if failed > 0 {
		return fmt.Errorf("tracker move: %d of %d cards failed", failed, len(results))
	}
	return nil
}

// listBlockers maps each open issue of the configured backend to the open
// issues that block it. The listing itself is used when it holds every open
// issue; a filter (--status, --change) gets a second listing of open issues,
// so a blocker the filter hides still shows. A failed or cut-off second
// listing warns and shows what it found.
func listBlockers(t *qrtx.Tracker, f qrtx.IssueFilter, list []qrtx.Issue, stderr io.Writer) map[string][]string {
	open := list
	if !coversOpen(f) {
		all, complete, err := qrtx.ListOpenIssues(t.IssueTracker)
		if err != nil {
			fmt.Fprintf(stderr, "warning: blockers not shown: %v\n", err)
			return nil
		}
		if !complete {
			fmt.Fprintf(stderr, "warning: the open-issue listing was incomplete; some blockers may not show\n")
		}
		open = all
	}
	return qrtx.BlockerIndex(t.Backend, open)
}

// coversOpen reports whether a listing with filter f holds every open issue.
func coversOpen(f qrtx.IssueFilter) bool {
	if f.Change != "" {
		return false
	}
	if len(f.Categories) == 0 {
		return true
	}
	for _, c := range []string{qrtx.CategoryBacklog, qrtx.CategoryUnstarted, qrtx.CategoryStarted} {
		if !containsArg(f.Categories, c) {
			return false
		}
	}
	return true
}

func reportDrain(rep qrtx.DrainReport, stderr io.Writer) {
	for _, w := range rep.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	if rep.Pending > 0 {
		fmt.Fprintf(stderr, "tracker: %d pending (%s tracker outbox)\n", rep.Pending, qrtx.CLIName)
	}
}

func trackerOutbox(root string, args []string, stdout, stderr io.Writer) error {
	if seq := flagValue(args, "--drop"); seq != "" {
		var n int
		if _, err := fmt.Sscanf(seq, "%d", &n); err != nil {
			return fmt.Errorf("tracker outbox --drop: %q is not a sequence number", seq)
		}
		if err := qrtx.DropOutboxEntry(root, n); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "dropped %d\n", n)
		return nil
	}
	entries, err := qrtx.ListOutbox(root)
	if err != nil {
		return err
	}
	if hasFlag(args, "--json") {
		return writeJSON(stdout, entries)
	}
	if len(entries) == 0 {
		fmt.Fprintln(stdout, "outbox empty")
		return nil
	}
	// An entry for a place other than the current one shows its scope; only a
	// scoped entry needs the plugin to tell.
	t, err := qrtx.OpenTracker(root)
	if err != nil {
		t = nil
	}
	for _, e := range entries {
		ref := qrtx.IssueRef{Backend: e.Backend, ID: e.IssueID}.String()
		if t != nil && e.Scope != "" {
			ref = t.Ref(e.Backend, e.Scope, e.IssueID)
		}
		fmt.Fprintf(stdout, "%d\t%s\t%s\tattempts=%d\t%s\n", e.Seq, e.Op, ref, e.Attempts, e.LastError)
	}
	return nil
}

// displayRefs drops a ref that names no change when another ref for the
// same repo and project names one: `add` records the first, `start` the
// second, and both stay in the backend. JSON output keeps every ref.
func displayRefs(refs []qrtx.SDDRef) []qrtx.SDDRef {
	hasChange := map[[2]string]bool{}
	for _, r := range refs {
		if r.Change != "" {
			hasChange[[2]string{r.Repo, r.Project}] = true
		}
	}
	out := make([]qrtx.SDDRef, 0, len(refs))
	for _, r := range refs {
		if r.Change == "" && hasChange[[2]string{r.Repo, r.Project}] {
			continue
		}
		out = append(out, r)
	}
	return out
}

func trackerInit(root string, stdout io.Writer) error {
	action, driver, warn, err := registerMergeDriver(root)
	if err != nil {
		return err
	}
	if action == "unchanged" {
		fmt.Fprintf(stdout, "unchanged merge driver sdd-issues: %s\n", driver)
	} else {
		fmt.Fprintf(stdout, "registered merge driver sdd-issues: %s\n", driver)
	}
	if warn != "" {
		fmt.Fprintf(stdout, "warning: %s\n", warn)
	}
	return nil
}

// mergeDriverArgs is what follows the command in the issues merge driver.
const mergeDriverArgs = " tracker merge-driver %O %A %B"

// pathMergeDriver is the driver that runs the CLI by name, through PATH.
func pathMergeDriver() string { return qrtx.CLIName + mergeDriverArgs }

// mergeDriverFor picks the merge driver this binary should register: the
// CLI name when PATH resolves it to this very binary (so upgrades behind that
// name keep working), else this binary's absolute path. Embedded hosts set
// CLIName to "host qrtx"; the first word is looked up and the rest is kept.
func mergeDriverFor() (driver string, onPath bool, exe string, err error) {
	exe, err = os.Executable()
	if err != nil {
		return "", false, "", err
	}
	words := strings.Fields(qrtx.CLIName)
	if len(words) > 0 {
		if found, lerr := exec.LookPath(words[0]); lerr == nil && sameFile(found, exe) {
			return pathMergeDriver(), true, exe, nil
		}
	}
	rest := ""
	if len(words) > 1 {
		rest = " " + strings.Join(words[1:], " ")
	}
	return fmt.Sprintf("%q", exe) + rest + mergeDriverArgs, false, exe, nil
}

// sameFile reports whether a and b are the same file after resolving links.
func sameFile(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(sa, sb)
}

// registerMergeDriver writes the .gitattributes line and the git config for
// the issues.jsonl merge driver. It reports "unchanged" when both are in
// place. It never replaces a PATH-form driver with an absolute path: a
// go run or temporary build would otherwise break merges once it is gone.
// warn is non-empty when the driver depends on a binary not found on PATH.
func registerMergeDriver(root string) (action, driver, warn string, err error) {
	want, onPath, exe, err := mergeDriverFor()
	if err != nil {
		return "", "", "", err
	}
	attr := filepath.Join(root, ".gitattributes")
	line := qrtx.IssuesFile + " merge=sdd-issues"
	raw, err := os.ReadFile(attr)
	if err != nil && !os.IsNotExist(err) {
		return "", "", "", err
	}
	action = "unchanged"
	if !strings.Contains(string(raw), line) {
		text := string(raw)
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if err := os.WriteFile(attr, []byte(text+line+"\n"), 0o644); err != nil {
			return "", "", "", err
		}
		action = "created"
	}
	get := exec.Command("git", "config", "--get", "merge.sdd-issues.driver")
	get.Dir = root
	current := ""
	if out, gerr := get.Output(); gerr == nil {
		current = strings.TrimSpace(string(out))
	}
	if !onPath {
		if current == pathMergeDriver() {
			return action, current, fmt.Sprintf("this %s (%s) is not the one on PATH; kept the merge driver that runs %s from PATH", qrtx.CLIName, exe, qrtx.CLIName), nil
		}
		warn = fmt.Sprintf("the merge driver runs %s, which is not on PATH; if that file goes away, merges of %s fail. Install %s on PATH and re-run `%s tracker init`", exe, qrtx.IssuesFile, qrtx.CLIName, qrtx.CLIName)
	}
	if current == want {
		return action, want, warn, nil
	}
	for _, kv := range [][2]string{{"merge.sdd-issues.name", "sdd issues.jsonl merge"}, {"merge.sdd-issues.driver", want}} {
		cmd := exec.Command("git", "config", kv[0], kv[1])
		cmd.Dir = root
		if out, cerr := cmd.CombinedOutput(); cerr != nil {
			return "", "", "", fmt.Errorf("git config %s: %v: %s", kv[0], cerr, strings.TrimSpace(string(out)))
		}
	}
	return "created", want, warn, nil
}

// trackerMergeDriver is git's merge driver: it merges into ours (%A) and
// exits non-zero when conflict markers were written.
func trackerMergeDriver(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("tracker merge-driver: pass <base> <ours> <theirs>")
	}
	read := func(p string) ([]byte, error) {
		b, err := os.ReadFile(p)
		if os.IsNotExist(err) {
			return nil, nil
		}
		return b, err
	}
	base, err := read(args[0])
	if err != nil {
		return err
	}
	ours, err := read(args[1])
	if err != nil {
		return err
	}
	theirs, err := read(args[2])
	if err != nil {
		return err
	}
	merged, conflict, err := qrtx.MergeIssues(base, ours, theirs)
	if err != nil {
		return err
	}
	if err := os.WriteFile(args[1], merged, 0o644); err != nil {
		return err
	}
	if conflict {
		return fmt.Errorf("conflicting edits in %s; resolve the marked issues", qrtx.IssuesFile)
	}
	return nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// flagValues returns every value of a repeatable flag.
func flagValues(args []string, flag string) []string {
	var out []string
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
			i++
		}
	}
	return out
}

func flagValue(args []string, flag string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

// parsePriority reads a priority: 0 (none) to 4 (low), 1 being urgent.
func parsePriority(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || !qrtx.ValidPriority(n) {
		return 0, fmt.Errorf("priority %q is not a number from 0 (none) to 4 (low); 1 is urgent", s)
	}
	return n, nil
}

var valueFlags = map[string]bool{"--priority": true, "--status": true, "--change": true, "--description": true, "--backend": true, "--drop": true,
	"--repo": true, "--api-url": true, "--url": true, "--board": true, "--project": true, "--issue-type": true, "--token-env": true, "--email-env": true, "--token-command": true, "--token-keychain": true, "--tracker": true, "--session": true, "--config": true, "--migrate": true, "--migrate-scope": true, "--label": true, "--parent": true,
	"--oidc-helper": true, "--oidc-token": true, "--audience": true, "--login-issuer": true, "--login-client-id": true, "--login-client-secret-env": true, "--login-scope": true,
	"--login-as": true, "--login-exchange-audience": true, "--login-exchange-resource": true, "--oauth-client": true, "--oauth-client-command": true, "--match": true, "--workspace": true, "--forget": true}

// positionals returns the arguments that are neither flags nor flag values.
func positionals(args []string, extraValueFlags ...string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(out, args[i+1:]...)
		}
		if strings.HasPrefix(a, "--") {
			if valueFlags[a] || containsArg(extraValueFlags, a) {
				i++
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func firstPositional(args []string, extraValueFlags ...string) string {
	p := positionals(args, extraValueFlags...)
	if len(p) == 0 {
		return ""
	}
	return p[0]
}

func containsArg(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// shQuote quotes s for a POSIX shell.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
