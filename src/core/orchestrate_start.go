package qrtx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/millerscout/qrtx/src/core/skills"
)

// OrchestratorOptions are the flags of `orchestrate start`. With no Level the
// run keeps the one it has.
type OrchestratorOptions struct {
	Level string
	Cap   int
}

// orchestratorPrompt is what the chat is started with: `orca agent launch`
// cannot pass `claude --agent`, so the chat is told to read the agent file.
func orchestratorPrompt(file string) string {
	return fmt.Sprintf("Read %s and follow it: you are the %s agent of this project.", file, skills.OrchestratorName)
}

// orchestratorFile is the installed agent file, as the prompt names it.
func orchestratorFile() (string, error) {
	dir, short := os.Getenv("CLAUDE_CONFIG_DIR"), ""
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir, short = filepath.Join(home, ".claude"), "~/.claude"
	}
	path := skills.AgentPathOf(dir, skills.OrchestratorName)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("the agent file %s is not there: run `%s install` first", path, CLIName)
	}
	if short != "" {
		return filepath.ToSlash(skills.AgentPathOf(short, skills.OrchestratorName)), nil
	}
	return path, nil
}

// StartOrchestrator opens the qrtx-orchestrator chat in Orca on the main
// checkout. The user runs it: it is their consent to what the run may launch.
func StartOrchestrator(repoRoot string, opt OrchestratorOptions, out io.Writer) error {
	if err := RequireOrchestrator(repoRoot); err != nil {
		return err
	}
	// The options are checked before anything is asked of Orca. --cap alone
	// changes the cap of a run that is already auto.
	if opt.Level == "" && opt.Cap != 0 {
		run, err := ReadOrchestrateRun(repoRoot)
		if err != nil {
			return err
		}
		opt.Level = run.Level
	}
	switch {
	case opt.Level != "" && opt.Level != OrchestrateAsk && opt.Level != OrchestrateAuto:
		return fmt.Errorf("start takes --level ask or auto")
	case opt.Level == OrchestrateAuto && opt.Cap <= 0:
		return fmt.Errorf("level auto needs --cap N, a whole number above 0")
	case opt.Level != OrchestrateAuto && opt.Cap != 0:
		return fmt.Errorf("--cap goes with level auto only")
	}
	file, err := orchestratorFile()
	if err != nil {
		return err
	}
	list, err := listWorktrees(repoRoot)
	if err != nil || len(list) == 0 {
		return fmt.Errorf("%s is not in a git repository", repoRoot)
	}
	main := canonicalRoot(list[0].Path)
	byHand := fmt.Sprintf("start it by hand:\n  cd %s && claude --agent %s", shellQuote(main), skills.OrchestratorName)
	cli, looked := findOrcaCLI()
	if cli == "" {
		return fmt.Errorf("no Orca CLI found (looked for %s); %s", strings.Join(looked, ", "), byHand)
	}
	if err := orcaReady(cli); err != nil {
		return fmt.Errorf("%w; %s", err, byHand)
	}
	if _, err := OrcaRegister(cli, main, orcaCallTimeout, out, out); err != nil {
		return err
	}
	// Only now, so that a start that fails leaves the level as it was.
	if opt.Level != "" {
		if _, err := SetOrchestrateLevel(repoRoot, opt.Level, opt.Cap); err != nil {
			return err
		}
	} else if _, err := updateOrchestrateRun(repoRoot, func(*OrchestrateRun) error { return nil }); err != nil {
		return err
	}
	cfg, cfgErr := LoadRepoConfig(repoRoot)
	model, effort := handoffModelEffort(cfg, cfgErr)
	const check = "the orchestrator may have started: check `orca agent list` before running this again"
	raw, err := runOrca(cli, orcaLaunchTimeout, orcaLaunchArgs(main, orchestratorPrompt(file), model, effort)...)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, check)
	}
	id, kind, ok := orcaLaunchAnswer(raw)
	if !ok {
		return fmt.Errorf("orca agent launch: the answer reports no session: %s\n%s", raw, check)
	}
	fmt.Fprintf(out, "started %s in %s\n", skills.OrchestratorName, main)
	if kind == "structured" && id != "" {
		if _, err := runOrca(cli, orcaCallTimeout, "chat", "rename", "--session", id, "--name", skills.OrchestratorName); err != nil {
			fmt.Fprintf(out, "could not rename the chat: %v\n", err)
		}
	}
	return nil
}
