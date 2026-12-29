package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// handoffOut runs `change handoff` for demo and returns what it printed.
func handoffOut(t *testing.T, extra ...string) string {
	t.Helper()
	out, _ := mustRun(t, append([]string{"change", "handoff", "--change", "demo", "--session", "s1"}, extra...)...)
	return out
}

// orca-launch-handoff S1: the key off, unset or odd leaves the Orca steps as
// orca-native-handoff prints them.
func TestHandoffOrcaStepsChainOff(t *testing.T) {
	var want string
	orcaHandoff(t, "handoff_in_app: true\n")
	for i, config := range []string{"handoff_in_app: true\n", "handoff_in_app: true\nhandoff_chain: off\n", "handoff_in_app: true\nhandoff_chain: yes\n"} {
		orcaHandoffConfig(t, config)
		got := handoffOut(t)
		if i == 0 {
			want = got
			if !strings.Contains(got, "agent launch --agent claude") || strings.Contains(got, "change chain") {
				t.Fatalf("the plain Orca steps changed:\n%s", got)
			}
			continue
		}
		if got != want {
			t.Errorf("%q changed the output:\n%s\nwant:\n%s", config, got, want)
		}
	}
}

// orca-launch-handoff S2: with the key on, a build handoff in Orca has the agent
// run the chain in the background in place of launching and naming a session.
func TestHandoffOrcaStepsChain(t *testing.T) {
	orcaHandoff(t, "handoff_in_app: true\nhandoff_chain: on\n")
	out := handoffOut(t)
	for _, want := range []string{
		"Steps for this session",
		"change chain --change demo as a background command",
		"names it demo · build",
		"starts and names the demo · validate session",
		"Do not start or name a session yourself",
		"say its last line in one line",
		"change chain --change demo --resume",
		"3. Only when the chain ended without stopping, close this chat: run qrtx orca close-self --change demo",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	steps := out[strings.Index(out, "Steps for this session"):]
	steps = steps[:strings.Index(steps, "Launch lines")]
	for _, banned := range []string{"agent launch", "chat rename"} {
		if strings.Contains(steps, banned) {
			t.Errorf("the chain steps still name %q:\n%s", banned, steps)
		}
	}
	// --delegate keeps its line that Orca has no parent.
	if d := handoffOut(t, "--delegate"); !strings.Contains(d, "has no parent") || !strings.Contains(d, "change chain") || strings.Contains(d, "does not relay") {
		t.Errorf("--delegate with the chain:\n%s", d)
	}
}

// orca-launch-handoff S3: the key changes nothing for a validate handoff, the
// desktop host or a machine with no Orca CLI.
func TestHandoffOrcaStepsChainElsewhere(t *testing.T) {
	cases := map[string]func(t *testing.T) []string{
		"validate role": func(t *testing.T) []string { return []string{"--role", "validate"} },
		"desktop host": func(t *testing.T) []string {
			t.Setenv("CLAUDE_CODE_ENTRYPOINT", "claude-desktop")
			return nil
		},
		"no Orca CLI": func(t *testing.T) []string {
			t.Setenv("PATH", t.TempDir())
			return nil
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			orcaHandoff(t, "handoff_in_app: true\n")
			args := setup(t)
			off := handoffOut(t, args...)
			orcaHandoffConfig(t, "handoff_in_app: true\nhandoff_chain: on\n")
			if on := handoffOut(t, args...); on != off {
				t.Errorf("the key changed the output:\n%s\nwant:\n%s", on, off)
			}
		})
	}
}

// orcaHandoffConfig rewrites .sdd.yaml of the project orcaHandoff made.
func orcaHandoffConfig(t *testing.T, config string) {
	t.Helper()
	write(t, filepath.Join(os.Getenv(qrtx.EnvRepo), qrtx.RepoConfigFile), config)
}

// orca-launch-handoff S18, S19: the command's refusals and its arguments.
func TestChainCmd(t *testing.T) {
	t.Run("the key off refuses in one line", func(t *testing.T) {
		orcaHandoff(t, "handoff_in_app: true\n")
		_, _, err := run(t, "change", "chain", "--change", "demo")
		if err == nil || !strings.Contains(err.Error(), "handoff_chain") || strings.Contains(err.Error(), "\n") {
			t.Fatalf("error %v", err)
		}
	})
	t.Run("bad arguments", func(t *testing.T) {
		orcaHandoff(t, "handoff_chain: on\n")
		for _, args := range [][]string{
			{"change", "chain", "--change", "demo", "--bogus"},
			{"change", "chain", "--change", "demo", "--quiet"},
			{"change", "chain", "--change", "demo", "--quiet", "0"},
			{"change", "chain", "--change", "demo", "--timeout", "soon"},
			{"change", "chain", "--change"},
		} {
			if _, _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "qrtx change chain") {
				t.Errorf("%v: error %v", args, err)
			}
		}
	})
	t.Run("an unknown change", func(t *testing.T) {
		orcaHandoff(t, "handoff_chain: on\n")
		if _, _, err := run(t, "change", "chain", "--change", "nope"); err == nil {
			t.Fatal("no error for an unknown change")
		}
	})
	t.Run("the usage names the command", func(t *testing.T) {
		if !strings.Contains(changeUsage, "chain --change <slug> [--resume]") {
			t.Errorf("usage: %s", changeUsage)
		}
	})
}
