package qrtx

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// orcaYAML is every key orca.yaml may hold in this repository. Decoding with
// KnownFields rejects anything else, as Orca ignores unknown keys silently.
type orcaYAML struct {
	Scripts struct {
		Setup   string `yaml:"setup"`
		Archive string `yaml:"archive"`
	} `yaml:"scripts"`
}

func loadOrcaYAML(t *testing.T) orcaYAML {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "orca.yaml"))
	if err != nil {
		t.Fatalf("orca.yaml: %v", err)
	}
	if len(data) > 256*1024 {
		t.Fatalf("orca.yaml is %d bytes; Orca rejects a file over 256 KiB", len(data))
	}
	var cfg orcaYAML
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		t.Fatalf("orca.yaml does not decode strictly (duplicate or unknown key?): %v", err)
	}
	return cfg
}

func needBash(t *testing.T) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	return bash
}

func bashSyntax(t *testing.T, bash, name, script string) {
	t.Helper()
	cmd := exec.Command(bash, "-n")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bash -n rejects scripts.%s: %v\n%s", name, err, out)
	}
}

func TestOrcaYAML(t *testing.T) {
	cfg := loadOrcaYAML(t)
	setup, archive := cfg.Scripts.Setup, cfg.Scripts.Archive
	if setup == "" || archive == "" {
		t.Fatalf("scripts.setup and scripts.archive must both be set")
	}
	iDownload, iBuild := -1, -1
	for i, line := range strings.Split(setup, "\n") {
		switch strings.TrimSpace(line) {
		case "go mod download":
			iDownload = i
		case "go build -o bin/qrtx ./src/qrtx":
			iBuild = i
		}
	}
	if iDownload < 0 || iBuild < 0 || iDownload > iBuild {
		t.Errorf("setup must run `go mod download` then `go build -o bin/qrtx ./src/qrtx`:\n%s", setup)
	}
	for _, bad := range []string{"go install", "GOBIN", "/go/bin", "/usr/local"} {
		if strings.Contains(setup, bad) {
			t.Errorf("setup must install nothing outside the worktree, but holds %q", bad)
		}
	}
	bash := needBash(t)
	bashSyntax(t, bash, "setup", setup)
	bashSyntax(t, bash, "archive", archive)

	// bin/ must be ignored and never tracked. A module download has no .git.
	if _, err := exec.LookPath("git"); err != nil {
		return
	}
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return
	}
	if err := exec.Command("git", "-C", root, "check-ignore", "-q", "bin/qrtx").Run(); err != nil {
		t.Errorf("git check-ignore bin/qrtx: %v (add /bin/ to .gitignore)", err)
	}
	out, err := exec.Command("git", "-C", root, "ls-files", "bin").Output()
	if err != nil || len(bytes.TrimSpace(out)) != 0 {
		t.Errorf("git ls-files bin = %q, %v; want nothing", out, err)
	}
}

// runScript runs a script with bash in dir with exactly the given environment.
func runScript(t *testing.T, bash, dir, script string, env []string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(bash, "-c", "set -e\n"+script)
	cmd.Dir = dir
	cmd.Env = env
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	return o.String(), e.String(), err
}

func TestOrcaSetupScript(t *testing.T) {
	bash := needBash(t)
	setup := loadOrcaYAML(t).Scripts.Setup

	t.Run("builds with go into the worktree", func(t *testing.T) {
		work, home, fake := t.TempDir(), t.TempDir(), t.TempDir()
		logFile := filepath.Join(t.TempDir(), "go.log")
		stub := "#!/bin/sh\necho \"$PWD: $*\" >> \"$GO_LOG\"\n"
		if err := os.WriteFile(filepath.Join(fake, "go"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
		env := []string{"PATH=" + fake + ":/usr/bin:/bin", "HOME=" + home, "GO_LOG=" + logFile, "ORCA_WORKTREE_PATH=" + work}
		if _, stderr, err := runScript(t, bash, work, setup, env); err != nil {
			t.Fatalf("setup failed: %v\n%s", err, stderr)
		}
		data, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		wd, _ := filepath.EvalSymlinks(work)
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) != 2 ||
			!strings.HasSuffix(lines[0], ": mod download") ||
			!strings.HasSuffix(lines[1], ": build -o bin/qrtx ./src/qrtx") {
			t.Fatalf("go calls = %q", lines)
		}
		for _, l := range lines {
			if got, _ := filepath.EvalSymlinks(strings.SplitN(l, ": ", 2)[0]); got != wd {
				t.Errorf("go ran in %q, want the worktree %q", got, wd)
			}
		}
		if entries, _ := os.ReadDir(home); len(entries) != 0 {
			t.Errorf("setup wrote into HOME: %v", entries)
		}
	})

	t.Run("stops when go is missing", func(t *testing.T) {
		work, home, empty := t.TempDir(), t.TempDir(), t.TempDir()
		env := []string{"PATH=" + empty, "HOME=" + home}
		_, stderr, err := runScript(t, bash, work, setup, env)
		if err == nil {
			t.Fatal("setup exited 0 without go")
		}
		if !strings.Contains(stderr, "go") {
			t.Errorf("stderr does not name go: %q", stderr)
		}
		if _, err := os.Stat(filepath.Join(work, "bin")); err == nil {
			t.Error("setup created bin/ without go")
		}
	})
}

func TestOrcaArchiveScript(t *testing.T) {
	bash := needBash(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	archive := loadOrcaYAML(t).Scripts.Archive
	env := func() []string {
		return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	}
	newRepo := func(t *testing.T) string {
		dir := t.TempDir()
		gitIn(t, dir, "init", "-q")
		writeFile(t, dir, "sdd/changes/a/change.sdd.md", "one\n")
		writeFile(t, dir, ".gitignore", ".env\n")
		gitIn(t, dir, "add", "-A")
		gitIn(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base")
		return dir
	}

	t.Run("warns for each uncommitted plan file", func(t *testing.T) {
		dir := newRepo(t)
		writeFile(t, dir, "sdd/changes/a/change.sdd.md", "two\n")
		writeFile(t, dir, "sdd/changes/b/change.sdd.md", "new\n")
		_, stderr, err := runScript(t, bash, dir, archive, env())
		if err != nil {
			t.Fatalf("archive failed: %v\n%s", err, stderr)
		}
		lines := strings.Split(strings.TrimSpace(stderr), "\n")
		if len(lines) != 2 {
			t.Fatalf("want 2 warnings, got %q", lines)
		}
		for i, want := range []string{"sdd/changes/a/change.sdd.md", "sdd/changes/b/change.sdd.md"} {
			if !strings.HasPrefix(lines[i], "qrtx:") || !strings.HasSuffix(lines[i], want) {
				t.Errorf("warning %d = %q, want a qrtx: line ending %q", i, lines[i], want)
			}
		}
	})

	t.Run("silent when clean", func(t *testing.T) {
		dir := newRepo(t)
		stdout, stderr, err := runScript(t, bash, dir, archive, env())
		if err != nil || stdout != "" || stderr != "" {
			t.Fatalf("err=%v stdout=%q stderr=%q", err, stdout, stderr)
		}
	})

	t.Run("silent outside a git repository", func(t *testing.T) {
		stdout, stderr, err := runScript(t, bash, t.TempDir(), archive, env())
		if err != nil || stdout != "" || stderr != "" {
			t.Fatalf("err=%v stdout=%q stderr=%q", err, stdout, stderr)
		}
	})

	t.Run("removes only bin", func(t *testing.T) {
		dir := newRepo(t)
		writeFile(t, dir, "bin/qrtx", "binary")
		writeFile(t, dir, ".env", "KEY=fake-value\n")
		writeFile(t, dir, "notes.txt", "keep\n")
		if _, stderr, err := runScript(t, bash, dir, archive, env()); err != nil {
			t.Fatalf("archive failed: %v\n%s", err, stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "bin")); err == nil {
			t.Error("bin/ is still there")
		}
		for _, keep := range []string{".env", "notes.txt", "sdd/changes/a/change.sdd.md", ".git"} {
			if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
				t.Errorf("%s was removed: %v", keep, err)
			}
		}
	})
}
