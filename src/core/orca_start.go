package qrtx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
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
		// Every manifest here is one of this change, so owner stays all zeroes.
		held, known := changesHeld(links, s.root(), c.Key, []string{s.Slug}, manifests, make([]int, len(manifests)))
		if !known {
			s.Warnings = append(s.Warnings, fmt.Sprintf("cannot tell whether %s, claimed by session %s, is linked to %s", c.Key, c.Session, s.Slug))
		}
		if len(held) > 0 {
			return fmt.Errorf("session %s claims %s (worktree %s); not starting a second writer", c.Session, c.Key, c.Worktree)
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
	state, title, id, path string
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
		found := orcaAgent{state: a.State, title: a.Title, id: a.WorktreeID}
		// <repo id>::<path>, with ::workspace:<id> for a folder workspace.
		if _, path, ok := strings.Cut(a.WorktreeID, "::"); ok {
			path, _, _ = strings.Cut(path, "::workspace:")
			found.path = canonicalRoot(path)
		}
		busy = append(busy, found)
	}
	return busy, nil
}

// WorkspaceMove is what `workspace move` decided to do (change-workspace),
// before it changes anything.
type WorkspaceMove struct {
	Slug string
	// From is the folder the plan leaves, "" when the move is already done.
	From string
	// To is the checkout on branch Slug that takes the plan, "" when a
	// workspace has to be made from Base.
	To, Main, Base string
	// who asked, for the second look for a build before the plan is copied.
	who SessionInfo
}

// Waits of the move lock; tests shorten and watch them. The beat is under the
// 60s after which Windows takes a lock over.
var (
	moveLockBeat    = 20 * time.Second
	moveLockRefresh = refreshLock
)

// MoveWorkspace plans and runs `workspace move` while no other move of the
// change runs, so that each one judges the state as it is when it runs.
func MoveWorkspace(repoRoot, slug string, who SessionInfo, out, warn io.Writer) error {
	// Outside git there is no move to guard, and no folder should be made for
	// its lock: PlanWorkspaceMove says why.
	if ValidChangeSlug(slug) && gitCommonDir(repoRoot) != "" {
		release, err := lockWorkspaceMove(repoRoot, slug)
		if err != nil {
			return err
		}
		defer release()
	}
	m, err := PlanWorkspaceMove(repoRoot, slug, who, time.Now())
	if err != nil {
		return err
	}
	return m.Run(out, warn)
}

// lockWorkspaceMove takes the move lock of change slug without waiting, and
// keeps it fresh until release. The system frees it when the process dies.
func lockWorkspaceMove(repoRoot, slug string) (release func(), err error) {
	dir, err := ensureTrackerStateDir(repoRoot)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "move-"+slug+".lock")
	unlock, ok, err := tryLockFile(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("another `%s workspace move %s` is running; nothing was changed: wait for it to end, then run this again", CLIName, slug)
	}
	beat, refresh := moveLockBeat, moveLockRefresh
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(beat)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				refresh(path)
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		unlock()
	}, nil
}

// PlanWorkspaceMove checks that the folder of change slug can move from
// repoRoot to a workspace on branch slug. It changes nothing and makes no Orca
// call; a refusal says why.
func PlanWorkspaceMove(repoRoot, slug string, who SessionInfo, now time.Time) (*WorkspaceMove, error) {
	if !ValidChangeSlug(slug) || slug == archiveDirName {
		return nil, fmt.Errorf("invalid change slug %q: use lowercase kebab-case", slug)
	}
	list, err := listWorktrees(repoRoot)
	if err != nil || len(list) == 0 {
		return nil, fmt.Errorf("%s is not in a git repository", repoRoot)
	}
	here := canonicalRoot(repoRoot)
	if top := canonicalRoot(gitToplevel(repoRoot)); top != here {
		return nil, fmt.Errorf("the project root %s is not the repository root %s; the move needs them to be the same", repoRoot, top)
	}
	m := &WorkspaceMove{Slug: slug, Main: canonicalRoot(list[0].Path), who: who}
	m.Base = defaultBranchRef(m.Main)
	for _, w := range list {
		path := canonicalRoot(w.Path)
		if _, err := os.Stat(path); err == nil && w.Branch == slug && path != here && path != m.Main {
			m.To = path
		}
	}
	source := changeDir(here, slug)
	if _, err := os.Stat(source); err != nil {
		if m.To == "" && gitBranch(here) == slug && activeChange(here, slug) {
			m.To = here
		}
		aside := moveAside(here, slug)
		if m.To != "" && activeChange(m.To, slug) {
			// What an earlier move renamed aside and could not delete.
			_ = os.RemoveAll(aside)
			return m, nil
		}
		if _, err := os.Stat(aside); err == nil {
			return nil, fmt.Errorf("no active change %q here or in a workspace on branch %s; an earlier move left a copy of its folder in %s", slug, slug, aside)
		}
		return nil, fmt.Errorf("no active change %q here or in a workspace on branch %s", slug, slug)
	}
	m.From = here
	if !activeChange(here, slug) {
		return nil, fmt.Errorf("no active change %q here: %s has no %s", slug, source, changeFileName)
	}
	planDir := changesDirName + "/" + slug
	tracked, err := gitOut(here, "ls-files", "--", planDir)
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	if strings.TrimSpace(tracked) != "" {
		return nil, fmt.Errorf("git already tracks %s/ here; nothing was changed: build in this folder, or move its commits to another branch first", planDir)
	}
	if err := buildUnderWay(here, slug, m.Base, who, now); err != nil {
		return nil, err
	}
	if m.To != "" {
		return m, m.checkTarget(m.To)
	}
	if gitBranch(here) == slug {
		return nil, fmt.Errorf("this folder is on branch %s, so no workspace can take that name; switch it to another branch first", slug)
	}
	path := shellQuote(filepath.Join(filepath.Dir(m.Main), filepath.Base(m.Main)+"-"+slug))
	if _, err := gitOut(m.Main, "show-ref", "--verify", "--quiet", "refs/heads/"+slug); err == nil {
		return nil, fmt.Errorf("branch %s exists and no checkout on it can be reused; nothing was changed. Free the name with `git branch -m %s %s-old`, or give the branch a checkout with `git worktree add %s %s`, and run this again", slug, slug, slug, path, slug)
	}
	if _, err := gitOut(m.Main, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+slug); err == nil {
		return nil, fmt.Errorf("branch origin/%s exists and no checkout on it can be reused; nothing was changed. Free the name by deleting the branch on origin, or give it a checkout with `git worktree add --track -b %s %s origin/%s`, and run this again", slug, slug, path, slug)
	}
	if m.Base == "" {
		return nil, fmt.Errorf("no default branch (main or master) found to cut branch %s from", slug)
	}
	if out, err := gitOut(m.Main, "ls-tree", "--name-only", m.Base, planDir+"/"); err == nil && strings.TrimSpace(out) != "" {
		return nil, fmt.Errorf("%s already holds %s/, so the new workspace would hold another plan; nothing was changed", m.Base, planDir)
	}
	return m, nil
}

// buildUnderWay refuses when change slug shows a build in folder here: the
// build folder line of its handoff, a live task claim of any session, another
// session's claim, or edits to a file its tasks name. base is the default
// branch, "" when there is none.
func buildUnderWay(here, slug, base string, who SessionInfo, now time.Time) error {
	anyway := "`" + CLIName + " change handoff --change " + slug + " --delegate --here`"
	refuse := func(sign string) error {
		return fmt.Errorf("%s; a build under way is not moved. To build in this folder instead, run %s", sign, anyway)
	}
	if folder := handoffBuildFolderOf(here, slug); folder != "" {
		return refuse(fmt.Sprintf("%s of %s says the build runs in %s", HandoffFile, slug, folder))
	}
	claims, err := ReadScopedClaims(here, now)
	if err != nil {
		return err
	}
	manifest, _ := os.ReadFile(changeFilePath(here, slug))
	links := newLinker(here)
	chat := strings.TrimPrefix(who.OrcaChat, "orca_session_id:")
	for _, c := range claims {
		if !c.Live || strings.HasSuffix(c.Key, "/plan") {
			continue
		}
		// A task claim counts whoever holds it, the caller included.
		if !strings.HasPrefix(c.Key, slug+"/") {
			if c.Session == who.ID || (chat != "" && strings.TrimPrefix(c.OrcaChat, "orca_session_id:") == chat) {
				continue
			}
			if held, _ := changesHeld(links, here, c.Key, []string{slug}, []string{string(manifest)}, []int{0}); len(held) == 0 {
				continue
			}
		}
		return refuse(fmt.Sprintf("session %s claims %s", c.Session, c.Key))
	}
	uncommitted, removed, unmerged, committed, err := namedEdits(here, slug, base)
	if err != nil {
		return fmt.Errorf("could not look for edits to the files the tasks of %s name: %w", slug, err)
	}
	var signs []string
	if len(uncommitted) > 0 {
		quoted := func(files []string) string {
			out := make([]string, len(files))
			for i, f := range files {
				out[i] = shellQuote(f)
			}
			return strings.Join(out, " ")
		}
		// `git stash push` of a path fails on a conflict and on a staged
		// deletion. Unstaging is offered for the latter only: elsewhere the
		// index may hold the one copy of an edit.
		var way string
		switch {
		case len(unmerged) > 0:
			way = "resolve or abort the merge or rebase that left conflicts, then run this again"
		case len(removed) > 0:
			way = fmt.Sprintf("if that is other work, unstage the deletion with `git restore --staged -- %s` and run this again", quoted(removed))
		default:
			way = fmt.Sprintf("if that is other work, stash only those with `git stash push -u -- %s` and run this again", quoted(uncommitted))
		}
		signs = append(signs, fmt.Sprintf("files the tasks name have uncommitted changes here: %s (%s)",
			strings.Join(uncommitted, ", "), way))
	}
	if len(committed) > 0 {
		signs = append(signs, fmt.Sprintf("files the tasks name have commits here that are not merged into %s: %s (merge them there first and run this again)",
			base, strings.Join(committed, ", ")))
	}
	if len(signs) > 0 {
		return refuse(strings.Join(signs, "; "))
	}
	return nil
}

// namedEdits lists the files named by the tasks of change slug, nodiff tasks
// left out, that are edited in folder here and not on the default branch:
// uncommitted, or committed and different from base and from its copy on
// origin, so that a squash merge counts as delivered. Change folders are left
// out. removed and unmerged are the uncommitted ones whose deletion is staged
// or that are in conflict.
func namedEdits(here, slug, base string) (uncommitted, removed, unmerged, committed []string, err error) {
	claims, err := taskClaims(here, slug)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var names []string
	for _, c := range claims {
		if !c.NoDiff {
			names = append(names, c.Paths...)
		}
	}
	if len(names) == 0 {
		return nil, nil, nil, nil, nil
	}
	list := func(args ...string) ([]string, error) {
		out, err := gitOut(here, args...)
		if err != nil {
			return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
		return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
	}
	named := func(files []string) []string {
		var out []string
		for _, name := range names {
			for _, f := range matchTouched(name, files) {
				if !strings.HasPrefix(f, changesDirName+"/") {
					out = append(out, f)
				}
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	diff := []string{"diff", "--name-only", "-z", "--no-renames"}
	var edited []string
	for _, args := range [][]string{
		append(slices.Clone(diff), "HEAD", "--"),
		append(slices.Clone(diff), "--cached", "HEAD", "--"),
		{"ls-files", "--others", "--exclude-standard", "-z"},
	} {
		files, err := list(args...)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		edited = append(edited, files...)
	}
	uncommitted = named(edited)
	deleted, err := list(append(slices.Clone(diff), "--cached", "--diff-filter=D", "HEAD", "--")...)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	conflicts, err := list(append(slices.Clone(diff), "--diff-filter=U", "--")...)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	removed, unmerged = named(deleted), named(conflicts)
	if base == "" || !unmergedCommits(here, base) {
		return uncommitted, removed, unmerged, nil, nil
	}
	refs := []string{base}
	if !strings.HasPrefix(base, "origin/") {
		refs = append(refs, "origin/"+base)
	}
	var ahead []string
	compared := false
	for _, ref := range refs {
		if _, err := gitOut(here, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
			continue
		}
		// Changed on this branch, and still not what ref holds.
		since, err := list(append(slices.Clone(diff), ref+"...HEAD", "--")...)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		differ, err := list(append(slices.Clone(diff), ref, "HEAD", "--")...)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		lacking := slices.DeleteFunc(since, func(f string) bool { return !slices.Contains(differ, f) })
		if !compared {
			ahead, compared = lacking, true
			continue
		}
		// Matching either ref means the file was delivered.
		ahead = slices.DeleteFunc(ahead, func(f string) bool { return !slices.Contains(lacking, f) })
	}
	return uncommitted, removed, unmerged, named(ahead), nil
}

// checkTarget refuses when checkout to holds another plan of the change.
func (m *WorkspaceMove) checkTarget(to string) error {
	target := changeDir(to, m.Slug)
	if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	have, err := planSnapshot(target)
	if err != nil {
		return err
	}
	want, err := planSnapshot(changeDir(m.From, m.Slug))
	if err != nil {
		return err
	}
	delete(have, HandoffFile)
	delete(want, HandoffFile)
	if !maps.Equal(have, want) {
		return fmt.Errorf("%s holds a different plan than %s; nothing was changed: keep the right one and remove the other", target, changeDir(m.From, m.Slug))
	}
	return nil
}

// Run makes the workspace when none is there, without an agent, carries the
// plan to it and removes it from the old folder. After any failure the plan is
// whole in the old folder or in the new one.
func (m *WorkspaceMove) Run(out, warn io.Writer) error {
	if m.From == "" {
		fmt.Fprintf(out, "change %s is already in its workspace\n", m.Slug)
		m.next(out)
		return nil
	}
	reused := m.To != ""
	if !reused {
		if err := m.create(out, warn); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "reusing %s, on branch %s\n", m.To, m.Slug)
	}
	// Making the workspace takes long: a build may have started meanwhile.
	err := buildUnderWay(m.From, m.Slug, m.Base, m.who, time.Now())
	if err == nil {
		err = m.carry(warn)
	}
	if err != nil {
		return fmt.Errorf("%w\nthe plan stays in %s; the workspace %s is left behind, and running this again reuses it", err, changeDir(m.From, m.Slug), m.To)
	}
	old, _ := os.ReadFile(filepath.Join(m.From, RepoConfigFile))
	moved, _ := os.ReadFile(filepath.Join(m.To, RepoConfigFile))
	if !bytes.Equal(old, moved) {
		fmt.Fprintf(warn, "warning: %s differs between %s and %s; the settings of this folder do not follow\n", RepoConfigFile, m.From, m.To)
	}
	fmt.Fprintf(out, "moved %s/%s out of %s\n", changesDirName, m.Slug, m.From)
	m.next(out)
	return nil
}

// next is the last line of a move: the folder and the command to run there.
func (m *WorkspaceMove) next(out io.Writer) {
	fmt.Fprintf(out, "next, in %s: cd %s && %s change handoff --change %s --delegate\n", m.To, shellQuote(m.To), CLIName, m.Slug)
}

// create makes the workspace on branch Slug and sets To.
func (m *WorkspaceMove) create(out, warn io.Writer) error {
	cli, looked := findOrcaCLI()
	if cli == "" {
		return fmt.Errorf("no Orca CLI found (looked for %s); nothing was changed", strings.Join(looked, ", "))
	}
	if err := orcaReady(cli); err != nil {
		return err
	}
	if _, err := OrcaRegister(cli, m.Main, orcaCallTimeout, out, warn); err != nil {
		return err
	}
	before := map[string]bool{}
	if list, err := listWorktrees(m.Main); err == nil {
		for _, w := range list {
			before[canonicalRoot(w.Path)] = true
		}
	}
	// What a failed call left behind, to be named.
	left := func() string {
		list, err := listWorktrees(m.Main)
		if err != nil {
			return "check `git worktree list` for a workspace left behind"
		}
		var made []string
		for _, w := range list {
			if p := canonicalRoot(w.Path); !before[p] {
				made = append(made, fmt.Sprintf("%s (branch %s)", p, w.Branch))
			}
		}
		if len(made) == 0 {
			return "no workspace was made"
		}
		return "left behind: " + strings.Join(made, ", ")
	}
	fmt.Fprintf(out, "making an Orca workspace on branch %s from %s; the repository's orca.yaml setup will run\n", m.Slug, m.Base)
	raw, err := runOrca(cli, orcaLaunchTimeout, "worktree", "create", "--repo", "path:"+m.Main, "--name", m.Slug, "--branch", m.Slug,
		"--base-branch", m.Base, "--setup", "run", "--no-parent")
	if err != nil {
		return fmt.Errorf("%w\nthe plan stays in %s; %s", err, m.From, left())
	}
	var made struct {
		Worktree struct {
			Path   string `json:"path"`
			Branch string `json:"branch"`
		} `json:"worktree"`
	}
	if err := json.Unmarshal(raw, &made); err != nil || made.Worktree.Path == "" || made.Worktree.Branch == "" {
		return fmt.Errorf("orca worktree create: unreadable answer: %s\nthe plan stays in %s; %s", raw, m.From, left())
	}
	path, branch := canonicalRoot(made.Worktree.Path), strings.TrimPrefix(made.Worktree.Branch, "refs/heads/")
	if branch != m.Slug {
		return fmt.Errorf("orca made %s on branch %s, not %s; the plan stays in %s: remove that workspace, or rename its branch with `git -C %s branch -m %s %s` and run this again",
			path, branch, m.Slug, m.From, shellQuote(path), shellQuote(branch), m.Slug)
	}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() || path == m.From {
		return fmt.Errorf("orca worktree create answered %s, which is not a new folder; the plan stays in %s; %s", path, m.From, left())
	}
	m.To = path
	return nil
}

// carry copies the folder of the change to To, compares, puts it in place and
// removes it from From.
func (m *WorkspaceMove) carry(warn io.Writer) error {
	source, target := changeDir(m.From, m.Slug), changeDir(m.To, m.Slug)
	want, err := planSnapshot(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	placed := false
	if _, err := os.Lstat(target); err == nil {
		if err := m.checkTarget(m.To); err != nil {
			return err
		}
		// An earlier move got this far. Its handoff note is the newer one only
		// while no build was started there.
		if note, ok := want[HandoffFile]; ok && handoffBuildFolderOf(m.To, m.Slug) == "" {
			if err := writeFileAtomic(filepath.Join(target, HandoffFile), []byte(note.body)); err != nil {
				return err
			}
		}
	} else {
		temp := moveAside(m.To, m.Slug)
		if err := os.RemoveAll(temp); err != nil {
			return err
		}
		defer os.RemoveAll(temp)
		if err := copyPlan(source, temp); err != nil {
			return fmt.Errorf("copy the plan: %w", err)
		}
		got, err := planSnapshot(temp)
		if err != nil {
			return err
		}
		if !maps.Equal(got, want) {
			return fmt.Errorf("the copy of %s does not match it", source)
		}
		if err := os.Rename(temp, target); err != nil {
			return err
		}
		placed = true
	}
	// Gone since it was copied: another move took it, and target may hold the
	// only copy.
	if _, err := os.Lstat(source); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if now, err := planSnapshot(source); err != nil || !maps.Equal(now, want) {
		if placed {
			_ = os.RemoveAll(target)
		}
		return fmt.Errorf("%s changed while it was copied; run this again", source)
	}
	// Renamed aside first, so that a removal that stops half way leaves no
	// partial plan in the old folder.
	gone := moveAside(m.From, m.Slug)
	if err := os.RemoveAll(gone); err != nil {
		return err
	}
	if err := os.Rename(source, gone); err != nil {
		return err
	}
	// The plan is in the new folder now, so this does not fail the move.
	if err := os.RemoveAll(gone); err != nil {
		fmt.Fprintf(warn, "warning: the move is done, but %s could not be deleted: %v\n", gone, err)
	}
	return nil
}

// moveAside is where a move keeps a plan folder of slug in the checkout root
// while it copies or removes it: beside sdd/changes, so that it is never read
// as a change.
func moveAside(root, slug string) string {
	return filepath.Join(filepath.Dir(changesRoot(root)), ".move-"+slug)
}

// planEntry is one file, folder or link of a change folder.
type planEntry struct {
	mode fs.FileMode
	body string
}

// planSnapshot reads a change folder, keyed by slash-separated relative path.
func planSnapshot(dir string) (map[string]planEntry, error) {
	out := map[string]planEntry{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		e := planEntry{mode: info.Mode() & (fs.ModeType | 0o100)}
		switch {
		case d.IsDir():
		case info.Mode()&fs.ModeSymlink != 0:
			if e.body, err = os.Readlink(path); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			e.body = string(b)
		default:
			return fmt.Errorf("%s is not a file, folder or link", path)
		}
		out[filepath.ToSlash(rel)] = e
		return nil
	})
	return out, err
}

// copyPlan copies the change folder from to the new folder to.
func copyPlan(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o755)
		case info.Mode()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, dst)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, info.Mode().Perm())
	})
}
