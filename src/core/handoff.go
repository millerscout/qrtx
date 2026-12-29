package qrtx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// HandoffFile is the working note a session leaves in its change folder for
// the session that continues the change. Archive removes it.
const HandoffFile = "handoff.md"

const (
	handoffNotesHeading = "## Notes"
	// The most open tasks and uncommitted files listed, and the most runes of
	// one task, its closing ellipsis included.
	handoffMaxLines = 10
	handoffMaxTask  = 120
	// HandoffMaxNotes is the number of non-blank Notes lines above which
	// `change handoff` warns. The Notes are never cut.
	HandoffMaxNotes = 20
)

// HandoffLaunch is one ready command that opens a fresh session.
type HandoffLaunch struct {
	Host    string `json:"host"`
	Command string `json:"command"`
}

// Handoff is the result of WriteHandoff.
type Handoff struct {
	Slug string `json:"slug"`
	// Path is the handoff file, relative to the project root.
	Path   string          `json:"path"`
	Prompt string          `json:"prompt"`
	Launch []HandoffLaunch `json:"launch"`
	// Model is the model named for the started session (handoff_model in
	// .sdd.yaml, DefaultHandoffModel when unset); empty when opted out.
	Model string `json:"model,omitempty"`
	// App is set only inside the Claude desktop app, and only when
	// handoff_in_app is true in .sdd.yaml: the steps by which the agent starts
	// the fresh session itself. It is nil everywhere else.
	App *HandoffApp `json:"app,omitempty"`
	// NoSteps says why App is nil, and what to change. It is empty when steps
	// are listed.
	NoSteps string `json:"no_steps,omitempty"`
	// NotesLines counts the non-blank lines of the Notes kept from the file.
	NotesLines int `json:"-"`
	// Held says the folder is busy (change-workspace): nothing is to be
	// launched from here, so Launch is empty and the steps say what to do.
	Held bool `json:"held,omitempty"`
	// Warnings are lines about checks that could not run.
	Warnings []string `json:"warnings,omitempty"`
}

// HandoffOptions are what only the `change handoff` command asks for.
type HandoffOptions struct {
	// Here builds in this folder although it is busy.
	Here bool
	// Record writes the build folder into handoff.md when steps that start a
	// build are listed. Rewrites after a compaction do not, and keep the line.
	Record bool
}

// HandoffApp carries the in-app steps of a handoff.
type HandoffApp struct {
	Host   string   `json:"host"`
	Folder string   `json:"folder"`
	Steps  []string `json:"steps"`
}

// Roles of the session a handoff starts.
const (
	HandoffRoleBuild    = "build"
	HandoffRoleValidate = "validate"
)

// HandoffRoles lists the roles --role accepts, the default first.
var HandoffRoles = []string{HandoffRoleBuild, HandoffRoleValidate}

// handoffHostDesktop is the CLAUDE_CODE_ENTRYPOINT value of the Claude desktop app.
const handoffHostDesktop = "claude-desktop"

// PickChange picks the change a command without a clear target means: flag
// when given, else the active change named like the branch, else the only
// active change. It fails, naming the active changes, when none applies.
func PickChange(repoRoot, flag string) (string, error) {
	active, err := ListChanges(repoRoot)
	if err != nil {
		return "", err
	}
	has := func(slug string) bool {
		for _, a := range active {
			if a == slug {
				return true
			}
		}
		return false
	}
	list := "none"
	if len(active) > 0 {
		list = strings.Join(active, ", ")
	}
	if flag = strings.TrimSpace(flag); flag != "" {
		if !has(flag) {
			return "", fmt.Errorf("no active change %q; active changes: %s", flag, list)
		}
		return flag, nil
	}
	if b := gitBranch(repoRoot); b != "" && has(b) {
		return b, nil
	}
	if len(active) == 1 {
		return active[0], nil
	}
	return "", fmt.Errorf("pass --change <slug>; active changes: %s", list)
}

// SessionChange picks the change the hooks mean for session who, with the root
// of the project that holds it. A claim of the session wins, held or released:
// the newest one that stands for a change, a task key or an issue ref that the
// change links. Its change counts in the claim's root; when it is no longer
// active there, only the branch of repoRoot may name another. When older
// claims stand for another active change (a different slug or root), the
// session has no single change and none is named. A session with no
// claim gets the change named like the branch, else the only active change,
// unless that one is archived under the same slug or claimed by another live
// session; one that claimed only a card no change links gets the branch's. changeRoot is repoRoot unless the claim was made in
// another project root. ok is false when no change can be named without
// guessing. It takes no lock and writes nothing.
func SessionChange(repoRoot string, who SessionInfo) (changeRoot, slug string, ok bool) {
	dir, _ := trackerStateDir(repoRoot)
	st := readSyncStateRO(dir)
	scope := syncScope(repoRoot)
	// byBranch is the change named like the branch, except not.
	byBranch := func(not string) (string, string, bool) {
		if b := gitBranch(repoRoot); b != not && activeChange(repoRoot, b) {
			return repoRoot, b, true
		}
		return "", "", false
	}
	unclear := false
	links := newLinker(repoRoot)
	seen := map[[2]string]bool{}
	// first is the first active change the claims resolve to. Later claims
	// that resolve to another active change make the pick ambiguous: a session
	// that worked on two changes has no single one (handoff-closes-old-chat).
	// A task key of the same change, or a claim that resolves to nothing active,
	// leaves it as it is.
	var first struct {
		root, slug, canon string
		have, many        bool
	}
	type sharedCard struct {
		canon  string
		linked []string
	}
	var shared []sharedCard
	see := func(root, slug string) {
		canon := canonicalRoot(root)
		switch {
		case !first.have:
			first.root, first.slug, first.canon, first.have = root, slug, canon, true
		case first.slug != slug || first.canon != canon:
			first.many = true
		}
	}
	for _, c := range sessionClaims(dir, st, scope, who.ID) {
		if first.many {
			break
		}
		root := c.root
		if root == canonicalRoot(repoRoot) {
			root = repoRoot
		}
		// A held claim comes again as its event.
		if seen[[2]string{c.key, root}] {
			continue
		}
		seen[[2]string{c.key, root}] = true
		if !isIssueKey(c.key) {
			s, _, task := strings.Cut(c.key, "/")
			if !task || !ValidChangeSlug(s) {
				continue
			}
			if activeChange(root, s) {
				see(root, s)
				continue
			}
			if first.have {
				continue
			}
			return byBranch(s)
		}
		var linked, paths []string
		active, _ := ListChanges(root)
		for _, s := range active {
			paths = append(paths, changeFilePath(root, s))
		}
		found, known := links.linking(root, c.key, paths)
		for _, i := range found {
			linked = append(linked, active[i])
		}
		// Which change holds the card cannot be told now, so an older claim
		// would be a guess.
		if len(linked) == 0 && !known {
			if first.have {
				continue
			}
			return byBranch("")
		}
		switch {
		case len(linked) == 1:
			see(root, linked[0])
		case len(linked) > 1:
			if b := gitBranch(root); slices.Contains(linked, b) {
				see(root, b)
				continue
			}
			// A card linked by several changes, none the branch's, says nothing
			// of which one the session worked on: it agrees with a change
			// found from another claim only when that change is one of them.
			shared = append(shared, sharedCard{canonicalRoot(root), linked})
			unclear = true
		default:
			// Once a change is found, a card that links none cannot change it:
			// the archive scan below would only set unclear.
			if first.have {
				continue
			}
			roots := []string{root}
			if canonicalRoot(repoRoot) != canonicalRoot(root) {
				roots = append(roots, repoRoot)
			}
			var archived []string
			for _, r := range roots {
				in, _ := filepath.Glob(filepath.Join(changesRoot(r), archiveDirName, "*", changeFileName))
				archived = append(archived, in...)
			}
			found, known = links.linking(root, c.key, archived)
			for _, i := range found {
				if s, named := archiveFolderSlug(filepath.Base(filepath.Dir(archived[i]))); named && !first.have {
					return byBranch(s)
				}
			}
			if !known && !first.have {
				return byBranch("")
			}
			// The card may be of a change this checkout does not hold, so
			// it says the only active change may not be the session's.
			unclear = true
		}
	}
	if first.have {
		for _, c := range shared {
			if c.canon != first.canon || !slices.Contains(c.linked, first.slug) {
				first.many = true
			}
		}
		if first.many {
			return "", "", false
		}
		return first.root, first.slug, true
	}
	if r, s, found := byBranch(""); found || unclear {
		return r, s, found
	}
	active, err := ListChanges(repoRoot)
	if err != nil || len(active) != 1 {
		return "", "", false
	}
	only := active[0]
	archived, _ := filepath.Glob(filepath.Join(changesRoot(repoRoot), archiveDirName, "*"))
	for _, folder := range archived {
		if s, named := archiveFolderSlug(filepath.Base(folder)); named && s == only {
			return "", "", false
		}
	}
	for full, c := range st.Claims {
		s, live := st.Sessions[c.Session]
		if !strings.HasPrefix(full, scope+"|") || c.Session == who.ID || !live || !s.LeaseUntil.After(time.Now()) {
			continue
		}
		if isIssueKey(c.Key) {
			// The card may be of the change when that cannot be told.
			if found, known := links.linking(repoRoot, c.Key, []string{changeFilePath(repoRoot, only)}); len(found) > 0 || !known {
				return "", "", false
			}
		} else if strings.HasPrefix(c.Key, only+"/") {
			return "", "", false
		}
	}
	return repoRoot, only, true
}

func activeChange(root, slug string) bool {
	if !ValidChangeSlug(slug) || slug == archiveDirName {
		return false
	}
	_, err := os.Stat(changeFilePath(root, slug))
	return err == nil
}

type sessionClaim struct {
	key, root string
	at        time.Time
	seq       int64
}

// sessionClaims is what session claimed in scope, newest first: the claims it
// holds and the claim events, which also name the released ones. The log is
// trimmed, so neither holds them all.
func sessionClaims(dir string, st *syncState, scope, session string) []sessionClaim {
	var out []sessionClaim
	for full, c := range st.Claims {
		if c.Session == session && strings.HasPrefix(full, scope+"|") {
			out = append(out, sessionClaim{key: c.Key, root: c.Root, at: c.At})
		}
	}
	// An unreadable log leaves the held claims.
	events, _ := readEvents(dir)
	for _, e := range events {
		// A planning claim counts only while held: a session that planned one
		// change and builds another is on the one it builds (D8).
		if e.Kind != EventClaim || e.Session != session || strings.HasSuffix(e.Key, "/plan") {
			continue
		}
		// git cannot place a root that was removed, so its scope comes
		// from the paths the event holds.
		in := ""
		if _, err := os.Stat(e.Root); err == nil {
			in = syncScope(e.Root)
		} else if rel, err := filepath.Rel(e.Worktree, e.Root); err == nil {
			in = "repo:" + filepath.ToSlash(rel)
		}
		if in == scope {
			out = append(out, sessionClaim{key: e.Key, root: e.Root, at: e.At, seq: e.Seq})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.at.Equal(b.at) {
			return a.at.After(b.at)
		}
		if a.seq != b.seq {
			return a.seq > b.seq
		}
		return a.key < b.key
	})
	return out
}

// HandoffPrompt is the prompt that starts the session continuing slug.
func HandoffPrompt(slug string) string {
	return fmt.Sprintf("Continue change %s: read sdd/changes/%s/%s first, then run /sdd-apply %s.", slug, slug, HandoffFile, slug)
}

// HandoffPromptFor is the prompt of the session in role. The validate prompt
// holds no backtick or quote, so it reads as one argument in a launch line.
func HandoffPromptFor(slug, role string) (string, error) {
	switch role {
	case HandoffRoleBuild:
		return HandoffPrompt(slug), nil
	case HandoffRoleValidate:
		return fmt.Sprintf("Validate and archive change %s: read sdd/changes/%s/%s first. Its tasks are built. Run qrtx change finish-apply --change %s, fix what it finds, then run /sdd-archive %s.", slug, slug, HandoffFile, slug, slug), nil
	}
	return "", fmt.Errorf("unknown role %q; pass %s", role, strings.Join(HandoffRoles, " or "))
}

// handoffChildSteps comes first in both kinds of steps: only the root of a
// change starts sessions, and the agent tells from its own first message
// whether it is a child. It names no session tool, so that the numbered steps
// stay the first mention of each.
func handoffChildSteps(slug string) []string {
	return []string{
		"First: when another session started this one to build or validate change " + slug + ", this session is a child, whatever words its background uses. A child starts, moves and archives no session and skips the numbered steps, the lines after them and any launch lines. A session started to plan the change is the root, not a child, even when another session started it, and so is one whose background says it replaces the root.",
		"A child stops and reports to the root, the parent its background names, when its phase is done, at any context size and whatever its brief says, when its context is full, when every task is built or when the PR is open. In a child, answer a user's continue or request for the next phase with the report to the root and one line saying that the root starts the next phase. A child asked to validate does not stop for built tasks and reports only CONTEXT FULL or the PR link.",
		"Before the report, in this order: run " + CLIName + " change handoff --change " + slug + ", fill its Notes and release this session's claims; once the change is archived, only release the claims. The child's last message starts with one of these lines: PHASE DONE: " + slug + " <phase>; CONTEXT FULL: " + slug + " <next task>; BUILT: " + slug + " (instead of PHASE DONE when no task is open); or the PR link. Then list the ticked tasks, the checks run with their results, the uncommitted files and what is left. When the user wrote in the child during that turn, send the same report with SendMessage as well.",
	}
}

// handoffAppSteps is the block the agent follows inside the desktop app to
// start the fresh session itself. It is plain text so the skills need no host
// words: they say only to follow what the command prints.
func handoffAppSteps(slug, folder, prompt, model string) []string {
	// Only a session that is no child reaches the numbered steps, so its
	// replacement is told that it is the root; without that it would read
	// itself as a child of the session it replaces.
	replaces := ", and says: You replace session <id> as the root of this change; you are not a child (replace <id> with this session's own id, read with mcp__ccd_session_mgmt__get_session and session_id self)"
	return append(handoffChildSteps(slug),
		"A root whose child is still working on this change does not hand off: it waits for the child's report instead.",
		"1. "+handoffStartStep(slug, folder, prompt, model, replaces)+", and do not archive.",
		"2. Move the new session to top level with mcp__ccd_session_mgmt__detach_session and its session id.",
		"3. Archive this session with mcp__ccd_session_mgmt__archive_session and session_id self, only after steps 1 and 2 both succeeded and the user's go-ahead named archiving.",
		"If the move to top level is refused, do not archive: the new session works in this folder.",
		handoffRefusedStep,
		"If the user denies the archive's approval or does not answer, this session stays open.",
		handoffNotStartedStep,
		"If this session is continued after the handoff, do no work and say in one line that the change continues in the other session.",
	)
}

const (
	handoffRefusedStep    = "If any step is refused or a tool is missing, say which step and why in one line; do not retry and do not work around it."
	handoffNotStartedStep = "If the session could not be started, give the user the prompt and the launch lines below, when there are any."
)

// handoffChildBrief is what a delegating handoff puts in the new session's
// background; the starting session replaces <parent> with its own id. It holds
// no double quote, because the step quotes it. Its opening words stay, so that
// children started by an earlier version still match.
func handoffChildBrief(slug, role string) string {
	// A validate child has no phase to report: the root would answer BUILT by
	// starting a second validate session.
	scope := "Build only the next open phase of change " + slug + ", then stop. "
	ends := "PHASE DONE, CONTEXT FULL, BUILT, the PR link"
	report := "PHASE DONE: " + slug + " <phase> (BUILT: " + slug + " instead when no task is open) or CONTEXT FULL: " + slug + " <next task>"
	if role == HandoffRoleValidate {
		scope = "Your only work is to validate and archive change " + slug + " and open its PR. "
		report = "CONTEXT FULL: " + slug + " <next task> or, once the PR is open, the PR link"
		ends = "CONTEXT FULL, the PR link"
	}
	return "You are a child of session <parent>, which stays open as your parent and is the root of change " + slug + ". " +
		"Before anything else read it with mcp__ccd_session_mgmt__get_session; if your own parentSessionId differs, use that one. " +
		"When the parent is archived or missing, or you cannot read it, say so in one line in your first message and put your questions to the user instead of messaging it; otherwise send your questions to it with SendMessage. " +
		scope +
		"Start no session and move none. " +
		"Do not end your turn to wait for a long run or a reviewer: keep it in the background, work on, and once nothing else is left wait for it in the same turn, at most 10 minutes per wait, again while it still runs. " +
		"End your turn only with " + ends + " or a question. " +
		"When your work is done or your context is full, run " + CLIName + " change handoff --change " + slug + ", fill its Notes and release your claims (once the change is archived, only release your claims), then end with a last message whose first line is " + report + ", followed by the ticked tasks, the checks run with their results, the uncommitted files and what is left. " +
		"Once the change's PR is open, your last message starts with the PR link and then lists the follow-ups left; the app relays it to the parent. " +
		"When the user wrote to you during that turn, send the same report with SendMessage as well. " +
		"Archive nothing, yourself included."
}

// handoffStartStep is the step that starts the new session, up to where the
// two kinds of handoff differ. extra follows the files the background names.
func handoffStartStep(slug, folder, prompt, model, extra string) string {
	modelArg := ""
	if model != "" {
		modelArg = "model " + model + ", "
	}
	return "Start the session with mcp__ccd_session__start_session: use_worktree false (this checkout, not a new worktree; the session starts in this session's own folder, " + folder + ", so pass no cwd, target, host, environment or preset), context fresh, " + modelArg + "prompt \"" + prompt + "\", and a background that names change " + slug + ", its plan sdd/changes/" + slug + "/change.sdd.md and " + HandoffFile + extra + ". Use initiation user_asked only when the user's go-ahead for this change named starting its sessions; otherwise use own_initiative, which shows the user a card"
}

// handoffDelegateSteps is handoffAppSteps for a handoff that keeps the starting
// session open as the parent of the new one. The new session is not moved to
// top level: the app relays its reports only while it is nested.
func handoffDelegateSteps(slug, folder, prompt, model, role string) []string {
	handoff := CLIName + " change handoff --change " + slug
	return append(handoffChildSteps(slug),
		"1. Read this session's id with mcp__ccd_session_mgmt__get_session and session_id self; do not copy an id from notes or "+HandoffFile+".",
		"2. "+handoffStartStep(slug, folder, prompt, model, ", and holds this text with <parent> replaced by the id from step 1: \""+handoffChildBrief(slug, role)+"\"")+".",
		"3. Keep this session open as the parent: do not move the new session to top level and do not archive this session.",
		"4. Wait for the child's report: until then do no work on the change and only answer its questions. Have at most one session working on the change at a time.",
		"5. When a report starts with PHASE DONE, CONTEXT FULL or BUILT, check "+CLIName+" change status, git status --short and the verify: commands of the tasks ticked since the last report, and tell the user the result before anything starts. When the check fails, send what failed to the same child with SendMessage and start nothing. When it passes, and only once the reporting child has ended its turn, start one session: run "+handoff+" --delegate while a task is open, or "+handoff+" --role validate --delegate when none is, and follow its steps; when the app refuses to start it on that turn, show it as a card with initiation own_initiative, which is not a retry. Once the change is archived, skip those checks and that command: check git status --short and start the reporting child's replacement with the same background and a prompt to commit, push and open the PR of change "+slug+". Once the next session has started, not when the start only showed a card, archive the reporting child, a child that was replaced included, with mcp__ccd_session_mgmt__archive_session, passing that child's session id, only when the user's go-ahead named archiving. Never archive a child whose check failed. Before archiving, read its state with mcp__ccd_session_mgmt__list_sessions and leave one that is working or waits for input. A child left open because it was working or waiting, because the start only showed a card, or because the app will not archive it yet (working, or open on screen) is archived the next time you act on a report, which is not a retry. If the user denies the archive's approval or does not answer, leave that child open and do not ask for that child again.",
		"6. When a report starts with the PR link: with tasks still open (pr_mode: phase) go on as for a finished phase, but leave open the child that handed back the PR. With none open, check CI and fix what fails or send it to the child. After the merge, archive each child still open with mcp__ccd_session_mgmt__archive_session and its session id, except one whose archive the user denied or left unanswered, never one whose check failed, and read each child's state with mcp__ccd_session_mgmt__list_sessions first, leaving one that is working or waits for input and telling the user it stays open; archive only after that report and only when the user's go-ahead named archiving; if the archive is denied or unanswered, leave the child open. Last, once the children have ended their turns, run "+CLIName+" change cleanup "+slug+" from the main checkout: it lands the card, releases the claims and removes the merged worktree and local branch. When it refuses or a step fails, read the reason and tell the user; do not work around it by hand.",
		handoffRefusedStep,
		handoffNotStartedStep,
	)
}

// handoffModelEffort is the model and effort a handoff names for the session
// it starts. The model is the default when the config cannot be read: only an
// explicit off or inherit removes it. The effort needs a model.
func handoffModelEffort(cfg RepoConfig, cfgErr error) (model, effort string) {
	model = DefaultHandoffModel
	if cfgErr == nil {
		model = cfg.HandoffModelID()
	}
	if cfgErr == nil && model != "" {
		effort = cfg.HandoffEffortValue()
	}
	return model, effort
}

// WriteHandoff writes sdd/changes/<slug>/handoff.md: the facts a fresh
// session needs (open tasks, branch, commit, worktree, uncommitted files) and
// a Notes section whose text it keeps from the file already there. A file
// without that heading is kept whole under it, and one that cannot be read
// fails the call and is left as it is. The file is replaced atomically. It starts nothing: Launch only names commands.
func WriteHandoff(repoRoot, slug, session string, now time.Time) (Handoff, error) {
	return WriteHandoffRole(repoRoot, slug, session, HandoffRoleBuild, false, false, now)
}

// WriteHandoffRole is WriteHandoff for the session in role (build or
// validate). With delegate the in-app steps keep the starting session open as
// the parent of the new one. fromChain says that a validation chat the chain
// started is being replaced: the new one closes as that one would have. An
// unknown role, or fromChain with a delegation or another role, fails before
// the file is read or written.
func WriteHandoffRole(repoRoot, slug, session, role string, delegate, fromChain bool, now time.Time, options ...HandoffOptions) (Handoff, error) {
	var opt HandoffOptions
	if len(options) > 0 {
		opt = options[0]
	}
	prompt, err := HandoffPromptFor(strings.TrimSpace(slug), role)
	if err != nil {
		return Handoff{}, err
	}
	if fromChain && (delegate || role != HandoffRoleValidate) {
		return Handoff{}, errors.New("--from-chain goes with --role validate and without --delegate")
	}
	slug = strings.TrimSpace(slug)
	if !ValidChangeSlug(slug) {
		return Handoff{}, fmt.Errorf("invalid change slug %q", slug)
	}
	if _, err := os.Stat(changeFilePath(repoRoot, slug)); err != nil {
		return Handoff{}, fmt.Errorf("no active change %q", slug)
	}
	rel := filepath.ToSlash(filepath.Join(changesDirName, slug, HandoffFile))
	path := filepath.Join(changeDir(repoRoot, slug), HandoffFile)
	worktree := gitToplevel(repoRoot)
	branch := gitBranch(repoRoot)
	if branch == "" {
		branch = "(detached)"
	}
	commit := gitOutput(repoRoot, "rev-parse", "--short", "HEAD")
	if commit == "" {
		commit = "(none)"
	}
	self := strings.TrimSpace(session)
	if self == "" {
		session = "(unknown)"
	}
	cfg, cfgErr := LoadRepoConfig(repoRoot)

	// What can be launched is decided before the file is written, because the
	// file records the folder the build starts in. The in-app steps are opt-in:
	// handoff_in_app in .sdd.yaml, inside the desktop app, or inside Orca (its
	// session id is set, the entrypoint is not the desktop app, and its CLI is
	// found). An unreadable config reads as off.
	inApp := cfgErr == nil && cfg.HandoffInAppOn()
	desktop := os.Getenv("CLAUDE_CODE_ENTRYPOINT") == handoffHostDesktop
	chat := strings.TrimSpace(os.Getenv(orcaSessionEnv))
	var cli string
	var looked []string
	if inApp && !desktop && chat != "" {
		cli, looked = findOrcaCLI()
	}
	// Without a worktree the steps would name no folder.
	orca := cli != "" && worktree != ""
	building := role == HandoffRoleBuild
	buildFolder := handoffBuildFolderOf(repoRoot, slug)
	var busy, warnings []string
	var stuck error
	chain := inApp && cfg.HandoffChainOn()
	if orca && delegate && building && buildFolder == "" {
		switch {
		case !opt.Here:
			busy, warnings = handoffBusy(cli, repoRoot, slug, self, chat, now)
			if len(busy) > 0 {
				_, stuck = PlanWorkspaceMove(repoRoot, slug, SessionInfo{ID: self, OrcaChat: chat}, now)
			}
		case chain:
			// The chain refuses a folder with an agent at work, so --here
			// starts the session by hand there.
			if reason, _ := handoffBusyAgents(cli, worktree, chat); len(reason) > 0 {
				chain = false
				warnings = append(warnings, "the chain does not start beside an agent at work, so these steps start the session without it")
			}
		}
	}
	held := len(busy) > 0
	// A handoff without --delegate is also how a planning chat hands off for a
	// full context, so it names a build folder only once a phase is accepted.
	if opt.Record && buildFolder == "" && building && !held && inApp && (desktop || orca) && (delegate || handoffPlanAccepted(repoRoot, slug)) {
		buildFolder = worktree
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Handoff: %s\n\n", slug)
	fmt.Fprintf(&b, "Written by `%s change handoff` on %s for the session that continues this change. The facts below are regenerated on each run; the agent writes under Notes what the plan does not hold: what was decided or tried outside it, what failed, and the next step.\n\n", CLIName, now.Format("2006-01-02"))
	fmt.Fprintf(&b, "- Session: %s\n- Branch: %s\n- Commit: %s\n- Worktree: %s\n", session, branch, commit, worktree)
	if buildFolder != "" {
		fmt.Fprintf(&b, "%s%s\n", handoffBuildFolderPrefix, buildFolder)
	}
	b.WriteString("\n")
	b.WriteString("## Open tasks\n\n")
	// A change without phases keeps its tasks in the manifest.
	rest := "in change.sdd.md"
	if phases, _ := filepath.Glob(filepath.Join(changeDir(repoRoot, slug), "phases", "*.md")); len(phases) > 0 {
		rest = "in the phase files"
	}
	b.WriteString(handoffList(handoffOpenTasks(repoRoot, slug), rest))
	b.WriteString("\n## Uncommitted files\n\n")
	b.WriteString(handoffList(handoffUncommitted(repoRoot, rel), ": run git status"))
	b.WriteString("\n" + handoffNotesHeading + "\n")
	// Read after the git commands above and right before the write, so that
	// Notes written meanwhile are kept. A file that is there but cannot be
	// read is not replaced: its Notes would be lost.
	notes := ""
	switch old, err := os.ReadFile(path); {
	case err == nil:
		notes = handoffNotes(string(old))
	case !errors.Is(err, fs.ErrNotExist):
		return Handoff{}, err
	}
	b.WriteString(notes)

	if err := writeFileAtomic(path, []byte(b.String())); err != nil {
		return Handoff{}, err
	}
	model, effort := handoffModelEffort(cfg, cfgErr)
	// Before the launch lines, so that they hold it with handoff_in_app off.
	if fromChain {
		prompt += handoffChainCloseSentence(slug, role, cfg.HandoffCloseMode())
	}
	h := Handoff{Slug: slug, Path: rel, Prompt: prompt, Model: model, Launch: handoffLaunch(worktree, prompt, model, effort)}
	for _, line := range strings.Split(notes, "\n") {
		if strings.TrimSpace(line) != "" {
			h.NotesLines++
		}
	}
	h.Warnings = warnings
	switch {
	case held:
		h.Held, h.Launch = true, []HandoffLaunch{}
		h.App = &HandoffApp{Host: handoffHostOrca, Folder: worktree, Steps: handoffBusySteps(slug, worktree, busy, stuck)}
	case orca:
		h.App = &HandoffApp{Host: handoffHostOrca, Folder: worktree, Steps: handoffOrcaSteps(cli, slug, worktree, prompt, model, effort, role, delegate, chain, fromChain, cfg.HandoffCloseMode(), chat)}
	case inApp && !desktop && chat != "" && cli == "":
		h.NoSteps = "the Orca CLI was not found (looked: " + strings.Join(looked, ", ") + "); put it on PATH, see docs/orca.md"
	}
	if inApp && desktop {
		var steps []string
		if delegate {
			steps = handoffDelegateSteps(slug, worktree, prompt, model, role)
		} else {
			steps = handoffAppSteps(slug, worktree, prompt, model)
		}
		h.App = &HandoffApp{Host: handoffHostDesktop, Folder: worktree, Steps: steps}
	}
	if h.App == nil && h.NoSteps == "" {
		switch {
		case cfgErr != nil:
			h.NoSteps = "the config could not be read (" + cfgErr.Error() + "), so handoff_in_app reads as off"
		case !cfg.HandoffInAppOn():
			h.NoSteps = "handoff_in_app is off in " + RepoConfigFile + "; run `" + CLIName + " config set handoff_in_app true` to get steps that start the session"
		default:
			h.NoSteps = "this session is not inside Orca (" + orcaSessionEnv + " is unset) or the Claude desktop app, so there is no host to start a session in"
		}
	}
	return h, nil
}

// handoffBuildFolderPrefix opens the line of handoff.md that names the folder a
// build was started in.
const handoffBuildFolderPrefix = "- Build folder: "

// handoffBuildFolderOf reads that line from the facts of the handoff file of
// slug, never from its Notes; "" when there is none.
func handoffBuildFolderOf(root, slug string) string {
	raw, err := os.ReadFile(filepath.Join(changeDir(root, slug), HandoffFile))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if folder, ok := strings.CutPrefix(line, handoffBuildFolderPrefix); ok {
			return strings.TrimSpace(folder)
		}
	}
	return ""
}

// handoffPlanAccepted reports whether the roadmap of slug holds an accepted
// phase.
func handoffPlanAccepted(root, slug string) bool {
	raw, err := os.ReadFile(changeFilePath(root, slug))
	if err != nil {
		return false
	}
	tasks := sectionMarkdown(string(raw), "Tasks")
	return roadmapMarked(tasks) && slices.ContainsFunc(parseRoadmap(tasks), func(p roadmapPhase) bool { return p.Status == "accepted" })
}

// handoffBusy says what else works in the folder of repoRoot, one reason each,
// and which of the checks could not run. self and chat are the caller's
// session and Orca chat ids.
func handoffBusy(cli, repoRoot, slug, self, chat string, now time.Time) (reasons, warnings []string) {
	folder := canonicalRoot(gitToplevel(repoRoot))
	reasons, err := handoffBusyAgents(cli, gitToplevel(repoRoot), chat)
	if err != nil {
		warnings = append(warnings, "agents could not be checked: "+strings.Join(strings.Fields(err.Error()), " "))
	}

	claims, err := ReadScopedClaims(repoRoot, now)
	if err != nil {
		warnings = append(warnings, "claims could not be checked: "+strings.Join(strings.Fields(err.Error()), " "))
	}
	sort.Slice(claims, func(i, j int) bool { return claims[i].Key < claims[j].Key })
	manifest, _ := os.ReadFile(changeFilePath(repoRoot, slug))
	links := newLinker(repoRoot)
	own := strings.TrimPrefix(chat, "orca_session_id:")
	seen := map[string]bool{}
	for _, c := range claims {
		if !c.Live || c.Session == self || seen[c.Session] || c.Worktree == "" || canonicalRoot(c.Worktree) != folder {
			continue
		}
		if own != "" && strings.TrimPrefix(c.OrcaChat, "orca_session_id:") == own {
			continue
		}
		if held, _ := changesHeld(links, repoRoot, c.Key, []string{slug}, []string{string(manifest)}, []int{0}); len(held) > 0 {
			continue
		}
		seen[c.Session] = true
		reasons = append(reasons, fmt.Sprintf("session %s claims %s here", c.Session, c.Key))
	}

	active, _ := ListChanges(repoRoot)
	for _, other := range active {
		if built := handoffBuildFolderOf(repoRoot, other); other != slug && built != "" && canonicalRoot(built) == folder {
			reasons = append(reasons, "change "+other+" is built here")
		}
	}

	if base := defaultBranchRef(repoRoot); base != "" {
		branch := gitBranch(repoRoot)
		if branch != slug && branch != strings.TrimPrefix(base, "origin/") && unmergedCommits(repoRoot, base) {
			if branch == "" {
				branch = "(detached)"
			}
			reasons = append(reasons, "branch "+branch+" has commits that are not merged into "+base)
		}
	}
	return reasons, warnings
}

// handoffBusyAgents names the agents at work in folder, the caller aside.
func handoffBusyAgents(cli, folder, chat string) ([]string, error) {
	sessions, err := chainSessions(cli, folder, chat)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range sessions {
		if chainBusy(s) {
			out = append(out, fmt.Sprintf("an agent is %s here (%q)", s.State, s.Title))
		}
	}
	return out, nil
}

// unmergedCommits reports whether HEAD holds work that base, or its copy on
// origin, lacks. A branch whose merge into base changes nothing was squashed or
// rebased there, so it counts as merged.
func unmergedCommits(root, base string) bool {
	refs := []string{base}
	if !strings.HasPrefix(base, "origin/") {
		refs = append(refs, "origin/"+base)
	}
	for _, ref := range refs {
		count, err := gitOut(root, "rev-list", "--count", ref+"..HEAD")
		if err != nil {
			continue
		}
		if strings.TrimSpace(count) == "0" {
			return false
		}
		merged, err := gitOut(root, "merge-tree", "--write-tree", ref, "HEAD")
		if err != nil {
			continue
		}
		tree, err := gitOut(root, "rev-parse", ref+"^{tree}")
		first, _, _ := strings.Cut(merged, "\n")
		if err == nil && strings.TrimSpace(first) == strings.TrimSpace(tree) {
			return false
		}
	}
	return true
}

// handoffBusySteps are the steps of a build handoff from a busy folder: move
// the change first, or, when it cannot move (stuck), start nothing.
func handoffBusySteps(slug, folder string, reasons []string, stuck error) []string {
	cd := "cd " + shellQuote(folder) + " && "
	again := CLIName + " change handoff --change " + slug + " --delegate"
	steps := []string{
		handoffOrcaChildSteps(slug),
		"This folder is busy: " + strings.Join(reasons, "; ") + ". Start no session from here.",
	}
	if stuck != nil {
		return append(steps,
			"The change cannot move to a workspace of its own: "+strings.Join(strings.Fields(stuck.Error()), " "),
			"1. Start nothing. Tell the user both lines above. Only on their word to build in this folder anyway, run "+cd+again+" --here and follow the steps it prints.")
	}
	return append(steps,
		"1. Run "+cd+CLIName+" workspace move "+slug+". It makes a workspace on branch "+slug+" and moves sdd/changes/"+slug+"/ there, with your Notes. When it exits non-zero, say its output in one line and stop: the plan is whole, and only on the user's word "+cd+again+" --here builds in this folder.",
		"2. Run the handoff from the new folder, as the last line of step 1 gives it (cd <new folder> && "+again+"), and follow the steps it prints instead of these.",
		handoffRefusedStep,
	)
}

// handoffNotes returns what follows the Notes heading of an earlier handoff
// file, byte for byte. A file without the heading is all notes.
//
// The heading is the first "## Notes" line after the "## Uncommitted files"
// section qrtx writes (or the first one at all in a file without that
// section), so a "## Notes" line inside the notes themselves stays notes.
// Trailing spaces and a CR on the heading line are ignored.
func handoffNotes(old string) string {
	isHeading := func(line, heading string) bool {
		return strings.TrimRight(line, " \t\r") == heading
	}
	from := 0
	for pos := 0; pos < len(old); {
		end := strings.IndexByte(old[pos:], '\n')
		next := len(old)
		line := old[pos:]
		if end >= 0 {
			line, next = old[pos:pos+end], pos+end+1
		}
		if isHeading(line, "## Uncommitted files") {
			from = next
			break
		}
		pos = next
	}
	for pos := from; pos < len(old); {
		end := strings.IndexByte(old[pos:], '\n')
		next := len(old)
		line := old[pos:]
		if end >= 0 {
			line, next = old[pos:pos+end], pos+end+1
		}
		if isHeading(line, handoffNotesHeading) {
			return old[next:]
		}
		pos = next
	}
	if strings.TrimSpace(old) == "" {
		return ""
	}
	if !strings.HasSuffix(old, "\n") {
		old += "\n"
	}
	return "\n" + old
}

func handoffOpenTasks(repoRoot, slug string) []string {
	var out []string
	for _, it := range ChangeProgress(repoRoot, slug).Items {
		if it.Done || it.Prose {
			continue
		}
		text := strings.Join(strings.Fields(it.Text), " ")
		if r := []rune(text); len(r) > handoffMaxTask {
			text = string(r[:handoffMaxTask-1]) + "…"
		}
		out = append(out, "- "+text)
	}
	return out
}

// handoffUncommitted lists `git status --short` without the handoff file
// itself (rel, relative to the project root).
func handoffUncommitted(repoRoot, rel string) []string {
	cmd := exec.Command("git", "status", "--short")
	cmd.Dir = repoRoot
	hideWindow(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return []string{"(not a git repository)"}
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasSuffix(strings.Trim(strings.TrimSpace(line), `"`), rel) {
			continue
		}
		out = append(out, "    "+line)
	}
	return out
}

// handoffList cuts lines to handoffMaxLines; where says how to read the rest.
func handoffList(lines []string, where string) string {
	if len(lines) == 0 {
		return "(none)\n"
	}
	more := 0
	if len(lines) > handoffMaxLines {
		more = len(lines) - handoffMaxLines
		lines = lines[:handoffMaxLines]
	}
	out := strings.Join(lines, "\n") + "\n"
	if more > 0 {
		sep := " "
		if strings.HasPrefix(where, ":") {
			sep = ""
		}
		out += fmt.Sprintf("… and %d more%s%s\n", more, sep, where)
	}
	return out
}

// handoffLaunch names one command per agent CLI found on this machine.
func handoffLaunch(worktree, prompt, model, effort string) []HandoffLaunch {
	out := []HandoffLaunch{}
	if orca, _ := findOrcaCLI(); orca != "" {
		out = append(out, HandoffLaunch{Host: "orca", Command: orcaLaunchCmd(orca, worktree, prompt, model, effort) + " --focus"})
	}
	if _, err := exec.LookPath("claude"); err == nil {
		cmd := "claude "
		if model != "" {
			cmd += "--model " + shellQuote(model) + " "
			if effort != "" {
				cmd += "--effort " + shellQuote(effort) + " "
			}
		}
		cmd += handoffQuote(prompt)
		if worktree != "" {
			cmd = "cd " + shellQuote(worktree) + " && " + cmd
		}
		out = append(out, HandoffLaunch{Host: "claude", Command: cmd})
	}
	return out
}

// The Orca host of a handoff: App.Host, and the variable Orca sets in the
// sessions it runs.
const (
	handoffHostOrca = "orca"
	orcaSessionEnv  = "ORCA_AGENT_SESSION_ID"
)

// orcaLaunchCmd is the Orca line that starts a Claude chat in worktree. The
// chat is pinned because renaming it takes a chat session id. The effort
// follows the model, because Orca refuses one without the other.
func orcaLaunchCmd(cli, worktree, prompt, model, effort string) string {
	args := orcaLaunchArgs(worktree, prompt, model, effort)
	cmd := shellQuote(cli)
	for i, a := range args {
		if i > 0 && args[i-1] == "--prompt" {
			cmd += " " + handoffQuote(a)
			continue
		}
		cmd += " " + shellQuote(a)
	}
	return cmd
}

// orcaLaunchArgs are the words after the Orca CLI of that line, without
// --json: the printed line and the chain command start a session with the
// same flags.
func orcaLaunchArgs(worktree, prompt, model, effort string) []string {
	args := []string{"agent", "launch", "--agent", "claude"}
	if worktree != "" {
		args = append(args, "--worktree", "path:"+worktree)
	}
	args = append(args, "--surface", "chat")
	if model != "" {
		args = append(args, "--model", model)
		if effort != "" {
			args = append(args, "--effort", effort)
		}
	}
	return append(args, "--prompt", prompt)
}

// The two forms of close-self (finish-before-close): a chat whose change goes
// on in another session, and a chat that finished the change, which closes
// only once it is merged.
func handoffHandedOffCmd() string { return CLIName + " orca close-self --handed-off" }

func handoffFinishedCmd(slug string) string {
	return CLIName + " orca close-self --change " + slug + " --wait"
}

// handoffPendingClose says what to do when the finishing close names something.
const handoffPendingClose = "do the pending archive, commit or push that the go-ahead covers and run the command again. When it says it is waiting, open the PR if there is none and the go-ahead covers it, and end your turn: the chat closes after the merge"

// handoffOrcaClose is how a chat that a replacement took over from closes
// itself. Run in the background, the command closes after the last message is
// sent.
func handoffOrcaClose() string {
	return "run " + handoffHandedOffCmd() + " as a background command, as your last tool call, then write your final message and end your turn. When it cannot close the chat, it says so in one line and the chat stays open."
}

// handoffCloseStep is the numbered step that closes this replaced chat, by
// handoff_close mode: always closes once when holds, ask also needs the
// go-ahead to have named archiving, never leaves the chat open. when is the
// condition the step shares with every mode, such as "steps 1 and 2 succeeded".
func handoffCloseStep(num int, mode, when string) string {
	switch mode {
	case HandoffCloseNever:
		return fmt.Sprintf("%d. handoff_close is never: leave this chat open and say so in one line.", num)
	case HandoffCloseAsk:
		return fmt.Sprintf("%d. Only when %s and the user's go-ahead named archiving, close this chat: %s Otherwise leave it open and say so in one line.", num, when, handoffOrcaClose())
	}
	return fmt.Sprintf("%d. Only when %s, close this chat: %s Otherwise leave it open and say so in one line.", num, when, handoffOrcaClose())
}

// handoffRootSentence ends the prompt of a session that takes over as the root:
// only the user closes the root. It holds no quote or backtick, like the
// prompts it follows.
const handoffRootSentence = " You are the root of this change, and only the user closes this chat: do not close it when your work is done. Printed handoff steps that replace this chat still apply."

// handoffChainCloseSentence ends the prompt of a session the chain starts,
// which closes itself by the handoff_close mode once it finished the change;
// never adds nothing. A validation session is also told to say that it came
// from a chain when it is replaced. It holds no quote or backtick.
func handoffChainCloseSentence(slug, role, mode string) string {
	when := "Once you have archived the change and nothing is left for you to do"
	switch mode {
	case HandoffCloseNever:
		return ""
	case HandoffCloseAsk:
		when = "Once you have archived the change, nothing is left for you to do and the go-ahead of the user named archiving"
	}
	sentence := " " + when + ", close this chat: run " + handoffFinishedCmd(slug) + " as a background command, as your last tool call. When it says something is pending, " + handoffPendingClose + ". Printed handoff steps take precedence over this."
	if role == HandoffRoleValidate {
		sentence += " When you hand this change off to another session, add --from-chain to the change handoff --role validate command."
	}
	return sentence
}

// handoffOrcaRootID is the form `orca agent send` takes for the session id that
// Orca sets in the sessions it runs.
func handoffOrcaRootID(id string) string {
	const prefix = "orca_session_id:"
	return prefix + strings.TrimPrefix(strings.TrimSpace(id), prefix)
}

// handoffOrcaChildSteps comes first in the Orca steps, so that a child session
// which runs the handoff starts nothing.
func handoffOrcaChildSteps(slug string) string {
	return "First: when your first message says you are a child of a root session, you are a child, whatever words it uses: start no session and skip the numbered steps, the lines after them and any launch lines, and report to the root as that message says. A session started to plan the change, or to replace the root, is not a child."
}

// handoffOrcaSend is the command that sends a message of several lines to the
// session id names. The quoted heredoc keeps the shell from running anything a
// report or a failure text holds, and needs its REPORT line unindented. It goes
// to a file first: bash 3.2, the sh of macOS, cannot parse a heredoc with an
// unpaired quote inside $(...). The exit code is the send's.
func handoffOrcaSend(cli, id, body string) string {
	return "f=$(mktemp) && cat > \"$f\" <<'REPORT'\n" + body + "\nREPORT\n" + cli + " agent send " + id + " \"$(cat \"$f\")\" --json"
}

// handoffOrcaChildBrief ends the prompt of a session that a delegating Orca
// handoff starts: it reports to rootID and closes only when the root says so.
func handoffOrcaChildBrief(cli, slug, role, rootID string) string {
	// A validate child has no phase to report: the root would answer BUILT by
	// starting a second validate session.
	scope := "Build only the next open phase of change " + slug + ", then report. "
	first := "PHASE DONE: " + slug + " <phase> (BUILT: " + slug + " instead when no task is open), CONTEXT FULL: " + slug + " <next task>, or the PR link once the PR is open"
	if role == HandoffRoleValidate {
		scope = "Your only work is to validate and archive change " + slug + " and open its PR. "
		first = "CONTEXT FULL: " + slug + " <next task> or, once the PR is open, the PR link"
	}
	return "You are a child of the root session " + rootID + ", which waits for your report on change " + slug + ". " +
		scope +
		"Start no session. Put your questions to the user in this chat. " +
		"Do not end your turn to wait for a long run or a reviewer: keep it in the background, work on, and once nothing else is left wait for it in the same turn, at most 10 minutes per wait, again while it still runs. " +
		"When your work is done or your context is full, run " + CLIName + " change handoff --change " + slug + ", fill its Notes and release your claims (once the change is archived, only release your claims). " +
		"Then send one report to the root. Its first line is " + first + ". Its next line is your own session ID, orca_session_id: followed by the value of " + orcaSessionEnv + " (read it first: the shell expands nothing inside the report). Then list the ticked tasks, the checks run with their results, the uncommitted files and what is left. Send it with this command, the report between the two REPORT lines:\n" +
		handoffOrcaSend(cli, shellQuote(rootID), "<your report>") + "\n" +
		"Write the same report as your last message and keep this chat open. When the root sends what failed, fix it and report again. " +
		"Close this chat only when the root sends CLOSE: " + slug + ", with " + handoffHandedOffCmd() + " as a background command, as your last tool call. " +
		"When the send exits non-zero, keep this chat open, end with the report and say in one line that it was not delivered. " +
		"This overrides any printed handoff step or self-close instruction."
}

// handoffOrcaStartStep and handoffOrcaRenameStep are the two steps every Orca
// handoff without the chain opens with.
func handoffOrcaStartStep(folder, launch string) string {
	return "1. Start the session in the change's folder, " + folder + ", as a chat: run " + launch + " --json. It starts no new worktree."
}

func handoffOrcaRenameStep(cli, slug, role string) string {
	return "2. Read the kind from result.outcome.kind and the session id from result.outcome.sessionId in the answer. When the kind is structured (a chat) and there is a sessionId, name it: run " + cli + " chat rename --session <the sessionId from step 1> --name \"" + slug + " · " + role + "\". When the kind is terminal, is any other kind, or there is no sessionId, skip this step and say why in one line: the rename takes a chat session id, and without --session it would rename this chat."
}

// handoffOrcaLinkPR says how to link the worktree of folder to the PR.
func handoffOrcaLinkPR(cli, folder, slug string) string {
	return "run " + cli + " worktree set --worktree " + shellQuote("path:"+folder) + " --pr <number> --display-name " + slug + " --comment \"change " + slug + ": <card url>\". Take the card URL from " + CLIName + " tracker get <ref> for the card under issues: in change.sdd.md, and leave out the colon and the URL when the change links none. Do not run orca reference add."
}

// handoffOrcaRelease is how the root releases a child that passed, by the
// handoff_close mode.
func handoffOrcaRelease(cli, slug, mode string) string {
	send := cli + " agent send orca_session_id:<its id> \"CLOSE: " + slug + "\" --json"
	switch mode {
	case HandoffCloseNever:
		return "handoff_close is never: send it no CLOSE, leave it open and say so in one line."
	case HandoffCloseAsk:
		return "Only when the user's go-ahead named archiving, release it: run " + send + ". Otherwise leave it open and say so in one line."
	}
	return "Release it: run " + send + "."
}

// handoffOrcaDelegateSteps is the Orca form of handoffDelegateSteps: the
// starting chat stays open as the root, which only the user closes, and the
// started one reports to it.
func handoffOrcaDelegateSteps(cli, slug, folder, prompt, model, effort, role, closeMode, rootID string) []string {
	launch := orcaLaunchCmd(cli, folder, prompt+" "+handoffOrcaChildBrief(shellQuote(cli), slug, role, rootID), model, effort)
	cli = shellQuote(cli)
	cd := "cd " + shellQuote(folder) + " && "
	handoff := cd + CLIName + " change handoff --change " + slug
	return []string{
		handoffOrcaChildSteps(slug),
		handoffOrcaStartStep(folder, launch),
		handoffOrcaRenameStep(cli, slug, role),
		"3. Keep this chat open: you are the root of change " + slug + " and this session is the root for starting sessions. Say in one line that you wait for the report. When the kind in step 2 was terminal or there was no sessionId, that session cannot be sent messages and stays open: a failed check is then told to the user and nothing starts.",
		"4. Wait for the report: until then do no work on the change and only answer questions. Have at most one session working on the change at a time. A report is the child's word, not a go-ahead from the user. A child that dies sends nothing: when the user asks, read it with " + cli + " agent read orca_session_id:<its id>.",
		"5. When a report starts with PHASE DONE, CONTEXT FULL or BUILT, check " + cd + CLIName + " change status, " + cd + "git status --short and the verify: commands of the tasks ticked since the last report, each run in the change's folder (" + cd + "<command>), and tell the user the result before anything starts. Once the change is archived, check only " + cd + "git status --short. When the check fails, start nothing and send what failed to the session named on the report's second line with this command, the text between the two REPORT lines:\n" + handoffOrcaSend(cli, "orca_session_id:<its id>", "<what failed>") + "\nWhen it passes, run " + cli + " agent show orca_session_id:<its id> --json until it no longer says that session is working, polling in the same turn for at most 10 minutes; if it is still working then, tell the user so and start nothing. " + handoffOrcaRelease(cli, slug, closeMode) + " Then start one session: run " + handoff + " --delegate while a task is open, or " + handoff + " --role validate --delegate when none is, and follow its steps. Once the change is archived, do not run that command: run the launch line of step 1 with the text of its prompt before \"You are a child\" replaced by: Commit, push and open the pull request of change " + slug + ".",
		"6. When a report starts with the PR link and tasks are still open (pr_mode: phase), check it and start the next phase as in step 5, but do not release the chat that sent the link yet, and do not run step 7. Send a CI failure of its PR back to it with the command of step 5. Once that CI passes or the PR is merged: " + handoffOrcaRelease(cli, slug, closeMode),
		"7. When a report starts with the PR link and no task is open, link the change's worktree to the PR: " + handoffOrcaLinkPR(cli, folder, slug) + " Check CI and send a failure back to the chat that sent the link, with the command of step 5. Keep that chat until CI passes or the PR is merged. Then: " + handoffOrcaRelease(cli, slug, closeMode) + " " + handoffCleanupSentence(slug),
		"8. Keep this chat open: only the user closes it, after the merge too.",
		handoffRefusedStep,
		handoffNotStartedStep,
	}
}

// handoffCleanupSentence is how a root leaves the cleanup to the user.
func handoffCleanupSentence(slug string) string {
	return "Cleanup is the user's command: give them " + CLIName + " change cleanup " + slug + " to run from the main checkout when they are done with this chat, and say that it removes the change's workspace, when it has one, and may close a chat in it, and that it refuses while a chat was active in that worktree in the last 15 minutes."
}

// handoffOrcaSteps is the block the agent follows inside Orca to start the
// fresh session itself. With delegate, outside a chain build, this chat stays
// open as the root of the session it starts (rootID is this chat's id);
// otherwise the new session replaces this one, which closes itself by the
// handoff_close mode, and the new one is the root. A chain build keeps this
// chat open. With fromChain the new session is no root: its prompt says when
// it closes, and this chat closes right after the launch, because nothing
// would wake it to link the PR.
func handoffOrcaSteps(cli, slug, folder, prompt, model, effort, role string, delegate, chain, fromChain bool, closeMode, rootID string) []string {
	chained := chain && role == HandoffRoleBuild
	if delegate && !chained {
		return handoffOrcaDelegateSteps(cli, slug, folder, prompt, model, effort, role, closeMode, handoffOrcaRootID(rootID))
	}
	// The chain's sessions get their own sentence, in chainStartWorker.
	if !chained && !fromChain {
		prompt += handoffRootSentence
	}
	launch := orcaLaunchCmd(cli, folder, prompt, model, effort)
	cli = shellQuote(cli)
	steps := []string{
		handoffOrcaStartStep(folder, launch),
		handoffOrcaRenameStep(cli, slug, role),
		handoffCloseStep(3, closeMode, "step 1 succeeded and step 2 succeeded or was skipped"),
		"If a command exits non-zero or Orca refuses it, say which step and why in one line; do not retry, do not run the later steps and do not work around it.",
		handoffNotStartedStep,
		"If this session is continued after the handoff, do no work and say in one line that the change continues in the other session.",
	}
	// handoff_chain: one command starts the build session, waits for it and
	// starts the validate session, so the steps that launch and name a session
	// by hand give way to it. It applies to a build handoff only.
	if chained {
		steps = []string{
			"1. Run cd " + shellQuote(folder) + " && " + CLIName + " change chain --change " + slug + " as a background command (not in the foreground and not with a sleep). It starts the build session in the change's folder, " + folder + ", as a chat, names it " + slug + " · build, waits until every task is done and no other session is at work, then starts and names the " + slug + " · validate session. It starts no new worktree. Where Orca runs them as workers, it releases each chat once its work is verified, and the chat that finished the change only once it is merged (--keep leaves them open); it never closes this one. Do not start or name a session yourself.",
			"2. When the command ends, say its last line in one line. When it stopped, that line says why and how to go on (cd " + shellQuote(folder) + " && " + CLIName + " change chain --change " + slug + " --resume): do not retry it, and do not run it again unless that line says to.",
			"3. Keep this chat open: only the user closes it, after the chain ends too. Run any check of the change in its folder (cd " + shellQuote(folder) + " && <command>). Once its PR is merged: " + handoffCleanupSentence(slug),
			"If a command exits non-zero or Orca refuses it, say which step and why in one line; do not retry and do not work around it.",
			"If the chain could not start, give the user the prompt and the launch lines below, when there are any.",
			"If this session is continued after the handoff, do no work and say in one line that the change continues in the other session.",
		}
	}
	// Without a delegation the started session reports to nobody.
	switch {
	case chained:
		steps = append(steps, "The chain watches its sessions itself, so they send no report to this one and this handoff has no parent: this session is the root for starting sessions, the rule that a child starts none does not apply to it, and a root's wait for a child's report does not apply.")
	case fromChain:
		steps = append(steps, "The session these steps start carries on the validation of change "+slug+" for the chain and closes as its prompt says, and this handoff has no parent: the rule that a child starts none does not apply to it, and a root's wait for a child's report does not apply.")
	default:
		steps = append(steps, "The session these steps start takes over as the root of change "+slug+", which only the user closes, and this handoff has no parent: the rule that a child starts none does not apply to it, and a root's wait for a child's report does not apply.")
	}
	if role == HandoffRoleValidate && !fromChain {
		// The PR does not exist until the new session opens it, so the link and
		// then the close come last.
		steps[2] = "3. Do not close this chat yet: step 4 still needs it. Say in one line that it stays open until the PR is linked."
		steps = append(steps, "4. When the PR of this change is open (the session you started opens it; read its number from that chat or from gh pr view), "+handoffOrcaLinkPR(cli, folder, slug),
			handoffCloseStep(5, closeMode, "step 4 is done and steps 1 and 2 succeeded"))
	}
	if chained {
		return steps
	}
	return append([]string{handoffOrcaChildSteps(slug), "A root whose child on this change has not finished does not hand off: it waits for that report instead."}, steps...)
}

// handoffQuote always quotes, so a prompt reads as one argument at a glance.
func handoffQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func gitOutput(repoRoot string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = repoRoot
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
