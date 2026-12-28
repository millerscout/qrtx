package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Waits of a start; tests shorten them.
var (
	orcaCallTimeout   = 30 * time.Second
	orcaLaunchTimeout = 2 * time.Minute
	orcaReadyWait     = time.Minute
	orcaPoll          = 500 * time.Millisecond
)

// OrcaStart is what `workspace start` decided to do, before any Orca call.
type OrcaStart struct {
	Slug string
	// Main is the main checkout, the one Orca registers the project by.
	Main string
	// Checkout is where the agent starts, on Branch. It is "" when no checkout
	// holds the change: then a workspace is made on Branch, cut from Base.
	Checkout, Branch string
	Base             string
	Prompt, Model    string
	Warnings         []string
	// guard lists the checkouts where an agent at work refuses the start.
	guard []string
}

// PlanOrcaStart picks the checkout that holds change slug, the prompt and the
// model, and refuses when another live session claims the change. It makes no
// Orca call and writes nothing.
func PlanOrcaStart(repoRoot, slug, request string, who SessionInfo, now time.Time) (*OrcaStart, error) {
	if !ValidChangeSlug(slug) || slug == archiveDirName {
		return nil, fmt.Errorf("invalid change slug %q: use lowercase kebab-case", slug)
	}
	list, err := listWorktrees(repoRoot)
	if err != nil || len(list) == 0 {
		return nil, fmt.Errorf("%s is not in a git repository", repoRoot)
	}
	if top := gitToplevel(repoRoot); canonicalRoot(top) != canonicalRoot(repoRoot) {
		return nil, fmt.Errorf("the project root %s is not the repository root %s; workspace start needs them to be the same", repoRoot, top)
	}
	s := &OrcaStart{Slug: slug, Main: canonicalRoot(list[0].Path)}
	s.Base = defaultBranchRef(s.Main)
	archivedIn := []string{canonicalRoot(repoRoot)}
	for _, w := range list {
		if w.Branch == slug {
			archivedIn = append(archivedIn, canonicalRoot(w.Path))
		}
	}
	if err := s.checkArchived(archivedIn...); err != nil {
		return nil, err
	}
	if s.archivedOnBase() {
		return nil, fmt.Errorf("change %s is archived on %s; nothing to start", slug, s.Base)
	}
	if err := s.pickCheckout(list); err != nil {
		return nil, err
	}
	if s.Checkout != "" {
		if err := s.checkArchived(s.Checkout); err != nil {
			return nil, err
		}
	}
	if err := s.checkClaims(repoRoot, who, now); err != nil {
		return nil, err
	}
	if err := s.setPrompt(strings.TrimSpace(request)); err != nil {
		return nil, err
	}
	return s, nil
}

// checkArchived refuses when one of the checkouts holds the change archived.
func (s *OrcaStart) checkArchived(checkouts ...string) error {
	for _, c := range checkouts {
		done, err := archivedChangeDirs(c, s.Slug)
		if err != nil {
			return err
		}
		if len(done) > 0 {
			return fmt.Errorf("change %s is archived in %s; nothing to start", s.Slug, c)
		}
	}
	return nil
}

// archivedOnBase reports whether the default branch holds the change archived.
func (s *OrcaStart) archivedOnBase() bool {
	if s.Base == "" {
		return false
	}
	out, err := gitOut(s.Main, "ls-tree", "-d", "--name-only", s.Base, changesDirName+"/"+archiveDirName+"/")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if name, ok := archiveFolderSlug(filepath.Base(line)); ok && name == s.Slug {
			return true
		}
	}
	return false
}

// baseFile reads a file of the change as the default branch holds it.
func (s *OrcaStart) baseFile(name string) (string, bool) {
	if s.Base == "" {
		return "", false
	}
	out, err := gitOut(s.Main, "cat-file", "blob", s.Base+":"+changesDirName+"/"+s.Slug+"/"+name)
	return out, err == nil
}

// planFile reads a file of the change where the agent will find it.
func (s *OrcaStart) planFile(name string) (string, bool) {
	if s.Checkout == "" {
		return s.baseFile(name)
	}
	b, err := os.ReadFile(filepath.Join(changeDir(s.Checkout, s.Slug), name))
	return string(b), err == nil
}

// root is a checkout to read qrtx's own settings from.
func (s *OrcaStart) root() string {
	if s.Checkout == "" {
		return s.Main
	}
	return s.Checkout
}

// refuseExistingBranch refuses to make a workspace when branch slug already
// exists, because Orca would give the new one another name.
func (s *OrcaStart) refuseExistingBranch() error {
	path := shellQuote(filepath.Join(filepath.Dir(s.Main), filepath.Base(s.Main)+"-"+s.Slug))
	for _, b := range []struct{ ref, name, add string }{
		{"refs/heads/" + s.Slug, s.Slug, "git worktree add " + path + " " + s.Slug},
		{"refs/remotes/origin/" + s.Slug, "origin/" + s.Slug, "git worktree add --track -b " + s.Slug + " " + path + " origin/" + s.Slug},
	} {
		if _, err := gitOut(s.Main, "show-ref", "--verify", "--quiet", b.ref); err == nil {
			return fmt.Errorf("branch %s exists and no checkout is on it; give it one and run this again:\n  %s", b.name, b.add)
		}
	}
	return nil
}

// pickCheckout chooses, in order: the checkout on branch slug, the one with
// uncommitted plan files, and, when the default branch lacks the plan, the
// only one that holds it. With none, it leaves Checkout empty for a new
// workspace.
func (s *OrcaStart) pickCheckout(list []worktree) error {
	planDir := changesDirName + "/" + s.Slug
	var branch string
	var dirty, holders []string
	branches := map[string]string{}
	for _, w := range list {
		path := canonicalRoot(w.Path)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		branches[path] = w.Branch
		if w.Branch == s.Slug {
			branch = path
		}
		if activeChange(path, s.Slug) {
			holders = append(holders, path)
		}
		// Any uncommitted file of the change counts, not only the plan. A
		// removed folder is not one: its change was archived or dropped there.
		if _, err := os.Stat(changeDir(path, s.Slug)); err != nil {
			continue
		}
		out, err := gitOut(path, "status", "--porcelain", "--untracked-files=all", "--", planDir)
		if err != nil {
			return fmt.Errorf("git status in %s: %w", path, err)
		}
		if strings.TrimSpace(out) != "" {
			dirty = append(dirty, path)
		}
	}
	switch {
	case branch != "":
		others := slices.DeleteFunc(slices.Clone(dirty), func(p string) bool { return p == branch })
		if !activeChange(branch, s.Slug) && len(others) > 0 {
			return fmt.Errorf("%s is on branch %s without the plan, and %s has it uncommitted; move the plan or the branch so one checkout holds both", branch, s.Slug, strings.Join(others, " and "))
		}
		s.Checkout = branch
	case len(dirty) == 1:
		s.Checkout = dirty[0]
	case len(dirty) > 1:
		return fmt.Errorf("change %s is uncommitted in more than one checkout: %s", s.Slug, strings.Join(dirty, " and "))
	default:
		if _, held := s.baseFile(changeFileName); held {
			holders = nil
		}
		switch len(holders) {
		case 0:
			if err := s.refuseExistingBranch(); err != nil {
				return err
			}
			if s.Base == "" {
				return fmt.Errorf("no default branch (main or master) found to cut branch %s from", s.Slug)
			}
			s.Branch = s.Slug
			return nil
		case 1:
			s.Checkout = holders[0]
		default:
			return fmt.Errorf("change %s is held by more than one checkout: %s", s.Slug, strings.Join(holders, " and "))
		}
	}
	s.Branch = branches[s.Checkout]
	s.guard = []string{s.Checkout}
	for _, p := range append(dirty, branch) {
		if p != "" && !slices.Contains(s.guard, p) {
			s.guard = append(s.guard, p)
		}
	}
	return nil
}

// claimRefusal is the refusal of a start that another session's claim causes.
type claimRefusal struct{ msg string }

func (e *claimRefusal) Error() string { return e.msg }

// checkClaims refuses when a live session other than who claims a task of the
// change or an issue it links, and warns about other live sessions in the
// chosen checkout.
func (s *OrcaStart) checkClaims(repoRoot string, who SessionInfo, now time.Time) error {
	dir, _ := trackerStateDir(repoRoot)
	st := readSyncStateRO(dir)
	scope := syncScope(repoRoot)
	live := func(id string) bool {
		sess, ok := st.Sessions[id]
		return id != who.ID && ok && sess.LeaseUntil.After(now)
	}
	var manifests []string
	for _, c := range s.guard {
		raw, _ := os.ReadFile(changeFilePath(c, s.Slug))
		manifests = append(manifests, string(raw))
	}
	if s.Checkout == "" {
		if raw, ok := s.baseFile(changeFileName); ok {
			manifests = append(manifests, raw)
		}
	}
	links := newLinker(s.root())
	keys := []string{}
	for full := range st.Claims {
		keys = append(keys, full)
	}
	sort.Strings(keys)
	for _, full := range keys {
		c := st.Claims[full]
		if !strings.HasPrefix(full, scope+"|") || !live(c.Session) {
			continue
		}
		held := strings.HasPrefix(c.Key, s.Slug+"/")
		if isIssueKey(c.Key) {
			found, known := links.linkingDocs(s.root(), c.Key, manifests)
			held = len(found) > 0
			if !held && !known {
				s.Warnings = append(s.Warnings, fmt.Sprintf("cannot tell whether %s, claimed by session %s, is linked to %s", c.Key, c.Session, s.Slug))
			}
		}
		if held {
			return &claimRefusal{fmt.Sprintf("session %s claims %s (worktree %s); not starting a second writer", c.Session, c.Key, c.Worktree)}
		}
	}
	var others []string
	for id, sess := range st.Sessions {
		if s.Checkout != "" && live(id) && canonicalRoot(sess.Worktree) == s.Checkout {
			others = append(others, id)
		}
	}
	sort.Strings(others)
	for _, id := range others {
		s.Warnings = append(s.Warnings, fmt.Sprintf("session %s is live in %s", id, s.Checkout))
	}
	return nil
}

// setPrompt sets the prompt and model from the state of the change in the
// chosen checkout, or on the default branch for a new workspace. request is used
// only when there is no plan.
func (s *OrcaStart) setPrompt(request string) error {
	raw, planned := s.planFile(changeFileName)
	if !planned {
		s.Prompt = fmt.Sprintf("Run /sdd-propose %s to plan change %s.", s.Slug, s.Slug)
		if request != "" {
			s.Prompt += " " + request
		}
		return nil
	}
	if request != "" {
		s.Warnings = append(s.Warnings, "--request is used only when the change has no plan yet")
	}
	dir := changesDirName + "/" + s.Slug + "/"
	man, err := ParseChangeMarkdown(raw, dir+changeFileName)
	if err != nil {
		return err
	}
	_, handoff := s.planFile(HandoffFile)
	if man.Status != "complete" {
		read := dir + changeFileName
		if handoff {
			read += " and " + dir + HandoffFile
		}
		s.Prompt = fmt.Sprintf("Continue change %s: read %s first, then run /sdd-apply %s if the plan is accepted, else /sdd-propose %s.", s.Slug, read, s.Slug, s.Slug)
	} else {
		if s.Prompt, err = HandoffPromptFor(s.Slug, HandoffRoleValidate); err != nil {
			return err
		}
		if !handoff {
			s.Prompt = strings.Replace(s.Prompt, ": read "+dir+HandoffFile+" first.", ".", 1)
		}
	}
	if man.Status != "planning" {
		s.Model = DefaultHandoffModel
		if cfg, err := LoadRepoConfig(s.root()); err == nil {
			s.Model = cfg.HandoffModelID()
		}
	}
	return nil
}

func (s *OrcaStart) repoAddArgs() []string { return orcaRepoAddArgs(s.Main) }

// orcaRepoAddArgs adds the git repository at main to Orca.
func orcaRepoAddArgs(main string) []string {
	return []string{"repo", "add", "--path", main, "--kind", "git"}
}

// repoShowArgs makes the checkouts qrtx or the user made outside Orca show in
// the sidebar of a project the command itself added.
func (s *OrcaStart) repoShowArgs() []string { return orcaRepoShowArgs(s.Main) }

func orcaRepoShowArgs(main string) []string {
	return []string{"repo", "set", "--repo", "path:" + main, "--external-worktree-visibility", "show"}
}

func (s *OrcaStart) launchArgs() []string {
	args := []string{"agent", "launch", "--agent", "claude", "--worktree", "path:" + s.Checkout}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	return append(args, "--surface", "chat", "--prompt", s.Prompt, "--focus")
}

func (s *OrcaStart) createArgs() []string {
	args := []string{"worktree", "create", "--repo", "path:" + s.Main, "--name", s.Slug, "--branch", s.Slug,
		"--base-branch", s.Base, "--setup", "run", "--no-parent", "--agent", "claude"}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	return append(args, "--surface", "chat", "--prompt", s.Prompt)
}

// Target says where Run would start the agent.
func (s *OrcaStart) Target() string {
	if s.Checkout == "" {
		return fmt.Sprintf("new Orca workspace on branch %s from %s; the repository's orca.yaml setup will run", s.Branch, s.Base)
	}
	return fmt.Sprintf("%s (branch %s)", s.Checkout, s.Branch)
}

// Commands lists the Orca commands Run would make, for a dry run.
func (s *OrcaStart) Commands() []string {
	cli, _ := findOrcaCLI()
	if cli == "" {
		cli = "orca"
	}
	line := func(args []string, note string) string {
		words := []string{shellQuote(cli)}
		for _, a := range args {
			words = append(words, shellQuote(a))
		}
		out := strings.Join(append(words, "--json"), " ")
		if note != "" {
			out += "  # " + note
		}
		return out
	}
	cmds := []string{
		line([]string{"status"}, ""),
		line([]string{"open"}, "when the runtime is not ready"),
	}
	if s.Checkout != "" {
		cmds = append(cmds, line([]string{"agent", "list"}, ""))
	}
	cmds = append(cmds,
		line([]string{"repo", "list"}, ""),
		line(s.repoAddArgs(), "when the main checkout is not registered"),
		line(s.repoShowArgs(), "after repo add"))
	if s.Checkout == "" {
		return append(cmds, line(s.createArgs(), ""))
	}
	return append(cmds, line(s.launchArgs(), ""))
}

// Run opens Orca, registers the repository when needed and launches one agent:
// in the chosen checkout, refusing when an agent is at work there, or with a new
// workspace. A launch is never repeated.
func (s *OrcaStart) Run(out, warn io.Writer) error {
	cli, looked := findOrcaCLI()
	if cli == "" {
		where := s.Checkout
		if where == "" {
			where = fmt.Sprintf("a new checkout of branch %s (git worktree add -b %s <dir> %s)", s.Branch, s.Branch, s.Base)
		}
		return fmt.Errorf("no Orca CLI found (looked for %s); start the agent in %s with this prompt:\n%s", strings.Join(looked, ", "), where, s.Prompt)
	}
	if err := orcaReady(cli); err != nil {
		return err
	}
	// Before register, so that a refused start changes nothing in Orca.
	if s.Checkout != "" {
		if err := s.checkAgents(cli); err != nil {
			return err
		}
	}
	if err := s.register(cli, out, warn); err != nil {
		return err
	}
	if s.Checkout == "" {
		return s.create(cli, out)
	}
	return s.launch(cli, out)
}

// launch starts one agent in the chosen checkout, once, and checks the answer.
func (s *OrcaStart) launch(cli string, out io.Writer) error {
	const check = "the agent may have started: check `orca agent list` before running this again"
	raw, err := runOrca(cli, orcaLaunchTimeout, s.launchArgs()...)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, check)
	}
	var answer orcaLaunched
	if err := json.Unmarshal(raw, &answer); err != nil || !answer.started() {
		return fmt.Errorf("orca agent launch: the answer reports no agent: %s\n%s", raw, check)
	}
	fmt.Fprintf(out, "started Claude in %s (branch %s)\n", s.Checkout, s.Branch)
	answer.noteTerminal(out)
	return nil
}

// orcaLaunched is what a launch answers: a structured chat or a terminal.
type orcaLaunched struct {
	Outcome struct {
		Kind string `json:"kind"`
	} `json:"outcome"`
}

func (l orcaLaunched) started() bool {
	return l.Outcome.Kind == "structured" || l.Outcome.Kind == "terminal"
}

// noteTerminal says so when Orca fell back to a terminal although a chat was
// asked for, so a shell tab is not mistaken for a failed start.
func (l orcaLaunched) noteTerminal(out io.Writer) {
	if l.Outcome.Kind == "terminal" {
		fmt.Fprintln(out, "Orca opened it in a terminal, not a chat")
	}
}

// create makes the workspace with its agent, once, and checks the answer.
func (s *OrcaStart) create(cli string, out io.Writer) error {
	const check = "check `orca agent list` before running this again"
	fmt.Fprintf(out, "making an Orca workspace on branch %s from %s; the repository's orca.yaml setup will run\n", s.Branch, s.Base)
	raw, err := runOrca(cli, orcaLaunchTimeout, s.createArgs()...)
	if err != nil {
		return fmt.Errorf("%w\nthe workspace and its agent may exist: %s", err, check)
	}
	var made struct {
		Worktree struct {
			Path   string `json:"path"`
			Branch string `json:"branch"`
		} `json:"worktree"`
		Launch *orcaLaunched `json:"launch"`
		// What an Orca host older than launch answers.
		AgentTerminalHandle string `json:"agentTerminalHandle"`
	}
	if err := json.Unmarshal(raw, &made); err != nil || made.Worktree.Path == "" || made.Worktree.Branch == "" {
		return fmt.Errorf("orca worktree create: unreadable answer: %s\nthe workspace and its agent may exist: %s", raw, check)
	}
	path, branch := made.Worktree.Path, strings.TrimPrefix(made.Worktree.Branch, "refs/heads/")
	started := made.AgentTerminalHandle != "" || made.Launch != nil && made.Launch.started()
	if !started {
		return fmt.Errorf("made %s (branch %s), but Orca's answer reports no agent: %s\n%s", path, branch, raw, check)
	}
	if branch != s.Branch {
		return fmt.Errorf("made %s on branch %s, not %s, and the agent is already running there; rename it with:\n  git -C %s branch -m %s %s",
			path, branch, s.Branch, shellQuote(path), shellQuote(branch), s.Branch)
	}
	fmt.Fprintf(out, "started Claude in %s (branch %s)\n", path, branch)
	if made.Launch != nil {
		made.Launch.noteTerminal(out)
	}
	return nil
}

// orcaReady opens Orca when its runtime is not ready and waits for it.
func orcaReady(cli string) error {
	deadline := time.Now().Add(orcaReadyWait)
	state := func() (string, error) {
		return orcaState(cli, min(orcaCallTimeout, max(time.Until(deadline), time.Second)))
	}
	if got, err := state(); err == nil && got == "ready" {
		return nil
	}
	// open may answer before the runtime is ready, or not at all; the status
	// polled below decides.
	_, openErr := runOrca(cli, max(time.Until(deadline), time.Second), "open")
	for {
		got, err := state()
		if err == nil && got == "ready" {
			return nil
		}
		if time.Now().After(deadline) {
			said := "runtime state " + got
			if err != nil {
				said = err.Error()
			}
			if openErr != nil {
				said += "; " + openErr.Error()
			}
			return fmt.Errorf("Orca is not ready after %s: %s", orcaReadyWait, said)
		}
		time.Sleep(orcaPoll)
	}
}

// register adds the main checkout to Orca when it is not there.
func (s *OrcaStart) register(cli string, out, warn io.Writer) error {
	_, err := OrcaRegister(cli, s.Main, orcaCallTimeout, out, warn)
	return err
}

// OrcaListed says whether Orca lists main as a project, asking with a limit of
// timeout. An answer it cannot read is an error, not "not listed".
func OrcaListed(cli, main string, timeout time.Duration) (bool, error) {
	raw, err := runOrca(cli, timeout, "repo", "list")
	if err != nil {
		return false, err
	}
	var list struct {
		Repos []struct {
			Path string `json:"path"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(raw, &list); err != nil || list.Repos == nil {
		return false, fmt.Errorf("orca repo list: unreadable answer: %s", raw)
	}
	want := canonicalRoot(main)
	for _, r := range list.Repos {
		if canonicalRoot(r.Path) == want {
			return true, nil
		}
	}
	return false, nil
}

// orcaState is the runtime state `orca status` reports; "ready" means the app
// can take calls. Asking does not open the app.
func orcaState(cli string, timeout time.Duration) (string, error) {
	raw, err := runOrca(cli, timeout, "status")
	if err != nil {
		return "", err
	}
	var st struct {
		Runtime struct {
			State string `json:"state"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return "", fmt.Errorf("orca status: unreadable answer: %w", err)
	}
	return st.Runtime.State, nil
}

// OrcaUnlisted says whether there is a project to offer Orca: root is the top
// level of a git repository, the Orca CLI is found, reports ready and does not
// list the main checkout. Each question has a limit of timeout. It writes
// nothing.
func OrcaUnlisted(root string, timeout time.Duration) (cli, main string, ok bool) {
	list, err := listWorktrees(root)
	if err != nil || len(list) == 0 || canonicalRoot(gitToplevel(root)) != canonicalRoot(root) {
		return "", "", false
	}
	cli, _ = findOrcaCLI()
	if cli == "" {
		return "", "", false
	}
	main = canonicalRoot(list[0].Path)
	// A bare repository or a submodule is listed by its git directory, which
	// is no checkout to add.
	if _, err := os.Stat(filepath.Join(main, ".git")); err != nil {
		return "", "", false
	}
	if state, err := orcaState(cli, timeout); err != nil || state != "ready" {
		return "", "", false
	}
	listed, err := OrcaListed(cli, main, timeout)
	if err != nil || listed {
		return "", "", false
	}
	return cli, main, true
}

// OrcaRegister adds main to Orca when it is not there and reports whether it
// did. The list is asked with the limit probe; the add and the visibility call
// take orcaCallTimeout. A visibility call that fails is only a warning.
func OrcaRegister(cli, main string, probe time.Duration, out, warn io.Writer) (bool, error) {
	listed, err := OrcaListed(cli, main, probe)
	if err != nil || listed {
		return false, err
	}
	if _, err := runOrca(cli, orcaCallTimeout, orcaRepoAddArgs(main)...); err != nil {
		return false, err
	}
	fmt.Fprintf(out, "added %s to Orca\n", main)
	if _, err := runOrca(cli, orcaCallTimeout, orcaRepoShowArgs(main)...); err != nil {
		fmt.Fprintf(warn, "warning: checkouts made outside Orca may stay hidden there: %v\n", err)
	}
	return true, nil
}

// checkAgents refuses when Orca lists an agent at work in a guarded checkout.
func (s *OrcaStart) checkAgents(cli string) error {
	busy, err := orcaBusyAgent(cli)
	if err != nil {
		return err
	}
	for _, a := range busy {
		if a.path == "" {
			return fmt.Errorf("orca agent list: unreadable worktreeId %q", a.id)
		}
		if slices.Contains(s.guard, a.path) {
			return fmt.Errorf("an agent is %s in %s (%s); not starting a second writer", a.state, a.path, a.title)
		}
	}
	return nil
}

// orcaAgent is an agent Orca lists as working, blocked or waiting. path is its
// checkout, "" when the worktreeId id cannot be read.
type orcaAgent struct {
	state, title, id, path, session string
}

// orcaBusyAgent asks Orca which agents are at work, in any checkout.
func orcaBusyAgent(cli string) ([]orcaAgent, error) {
	raw, err := runOrca(cli, orcaCallTimeout, "agent", "list")
	if err != nil {
		return nil, err
	}
	var list struct {
		Agents []struct {
			State      string `json:"state"`
			Title      string `json:"title"`
			WorktreeID string `json:"worktreeId"`
			Session    string `json:"orcaSessionId"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &list); err != nil || list.Agents == nil {
		return nil, fmt.Errorf("orca agent list: unreadable answer: %s", raw)
	}
	var busy []orcaAgent
	for _, a := range list.Agents {
		if a.State != "working" && a.State != "blocked" && a.State != "waiting" {
			continue
		}
		found := orcaAgent{state: a.State, title: a.Title, id: a.WorktreeID, session: a.Session}
		// <repo id>::<path>, with ::workspace:<id> for a folder workspace.
		if _, path, ok := strings.Cut(a.WorktreeID, "::"); ok {
			path, _, _ = strings.Cut(path, "::workspace:")
			found.path = canonicalRoot(path)
		}
		busy = append(busy, found)
	}
	return busy, nil
}
