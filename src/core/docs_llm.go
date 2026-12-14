package qrtx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// An optional, user-supplied command adds prose to generated wiki pages and
// names a package for scenarios no task maps. Nothing here runs unless
// docs.llm.command is set, and a failure never fails `docs gen`.

// DocsLLMConfig is the `docs.llm:` block of .sdd.yaml.
type DocsLLMConfig struct {
	// Command is the program and its arguments, run without a shell.
	Command any `yaml:"command"`
	// Timeout is seconds per call, default 60. Decoded loosely so a bad value
	// can name its key.
	Timeout any `yaml:"timeout"`
}

const (
	// DefaultLLMTimeout is docs.llm.timeout when it is unset.
	DefaultLLMTimeout = 60 * time.Second
	// MaxLLMReply caps the prose one call may return, in bytes.
	MaxLLMReply = 8 << 10
	// llmStdoutCap stops a runaway command from filling memory.
	llmStdoutCap = 1 << 20
)

// LLMSettings reads docs.llm from .sdd.yaml. An empty command means the
// feature is off. An invalid value is an error naming its key.
func LLMSettings(repoRoot string) (command []string, timeout time.Duration, err error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return nil, 0, err
	}
	c := cfg.Docs.LLM
	timeout = DefaultLLMTimeout
	if c.Timeout != nil {
		n, ok := c.Timeout.(int)
		if !ok || n < 1 || n > 3600 {
			return nil, 0, fmt.Errorf("%s: docs.llm.timeout %v must be a whole number of seconds from 1 to 3600", RepoConfigFile, c.Timeout)
		}
		timeout = time.Duration(n) * time.Second
	}
	if c.Command == nil {
		return nil, timeout, nil
	}
	list, ok := c.Command.([]any)
	if !ok || len(list) == 0 {
		return nil, 0, fmt.Errorf("%s: docs.llm.command must be a list: the program, then its arguments", RepoConfigFile)
	}
	for _, v := range list {
		str, ok := v.(string)
		if !ok || (len(command) == 0 && strings.TrimSpace(str) == "") {
			return nil, 0, fmt.Errorf("%s: docs.llm.command must be a list of strings starting with the program", RepoConfigFile)
		}
		command = append(command, str)
	}
	return command, timeout, nil
}

// DocsOption tunes one generation.
type DocsOption func(*docsOpts)

type docsOpts struct {
	noLLM, animateLocal, animateWiki bool
	// anim lists the animated image formats asked for, in the order given, and
	// animMaxKB is the size limit of one image (0 means DefaultAnimMaxKB).
	anim      []string
	animMaxKB int
}

// WithAnimateLocal makes the local HTML pages animate their flow arrows. It is
// off by default: a local page stays still unless this is asked for.
func WithAnimateLocal() DocsOption { return func(o *docsOpts) { o.animateLocal = true } }

// WithAnimateWiki makes the Mermaid block of each flow animate its edges. The
// text needs Mermaid 11 or later; without the option it is valid for any version.
func WithAnimateWiki() DocsOption { return func(o *docsOpts) { o.animateWiki = true } }

// WithoutLLM skips the LLM command for this generation.
func WithoutLLM() DocsOption { return func(o *docsOpts) { o.noLLM = true } }

type limitWriter struct {
	buf    bytes.Buffer
	n      int
	capped bool
}

var errLLMOutputCap = errors.New("output over the 1 MiB cap")

// llmUnavailable marks a failure of the command itself (it did not start, ran
// out of time, exited non-zero or printed too much), which would repeat for
// every view, as opposed to a bad reply for one request.
type llmUnavailable struct{ msg string }

func (e llmUnavailable) Error() string { return e.msg }

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.n {
		w.capped = true
		return 0, errLLMOutputCap
	}
	return w.buf.Write(p)
}

// askLLM runs command once with req as JSON on stdin and returns the reply's
// "text". The reply must be one JSON object with a non-empty text of at most
// MaxLLMReply bytes that holds no chunk marker.
func askLLM(command []string, timeout time.Duration, req []byte) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin = bytes.NewReader(req)
	out := &limitWriter{n: llmStdoutCap}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	killGroupOnCancel(cmd)
	err := cmd.Run()
	if out.capped {
		return "", llmUnavailable{errLLMOutputCap.Error()}
	}
	if ctx.Err() == context.DeadlineExceeded {
		return "", llmUnavailable{fmt.Sprintf("timed out after %s", timeout)}
	}
	if err != nil {
		return "", llmUnavailable{fmt.Sprintf("command failed: %v", err)}
	}
	var reply struct {
		Text *string `json:"text"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.buf.Bytes()), &reply); err != nil || reply.Text == nil {
		return "", errors.New(`reply is not JSON of the form {"text": "..."}`)
	}
	text := strings.TrimSpace(*reply.Text)
	switch {
	case text == "":
		return "", errors.New("reply text is empty")
	case len(text) > MaxLLMReply:
		return "", fmt.Errorf("reply text is %d bytes, over the %d byte cap", len(text), MaxLLMReply)
	case strings.Contains(text, "<!-- qrtx:"):
		return "", errors.New("reply text holds a qrtx chunk marker")
	}
	return text, nil
}

type llmCacheEntry struct {
	Hash string `json:"hash"`
	Text string `json:"text"`
}

func llmCachePath(repoRoot string) string {
	dir, _ := trackerStateDir(repoRoot)
	return filepath.Join(dir, "docs-llm-cache.json")
}

func loadLLMCache(repoRoot string) map[string]llmCacheEntry {
	c := map[string]llmCacheEntry{}
	if raw, err := os.ReadFile(llmCachePath(repoRoot)); err == nil {
		if json.Unmarshal(raw, &c) != nil || c == nil {
			c = map[string]llmCacheEntry{}
		}
	}
	return c
}

func saveLLMCache(repoRoot string, c map[string]llmCacheEntry) error {
	if _, err := ensureTrackerStateDir(repoRoot); err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(c, "", "  ")
	tmp := llmCachePath(repoRoot) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, llmCachePath(repoRoot))
}

type llmEnricher struct {
	command []string
	timeout time.Duration
	cache   map[string]llmCacheEntry
	dirty   bool
}

// text answers key's request from the cache when the command and request are
// unchanged, and calls the command otherwise.
func (e *llmEnricher) text(key string, req any) (string, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(strings.Join(e.command, "\x00") + "\x00\x00" + string(raw)))
	hash := hex.EncodeToString(sum[:])
	if hit, ok := e.cache[key]; ok && hit.Hash == hash {
		return hit.Text, nil
	}
	text, err := askLLM(e.command, e.timeout, raw)
	if err != nil {
		return "", err
	}
	e.cache[key] = llmCacheEntry{Hash: hash, Text: text}
	e.dirty = true
	return text, nil
}

// llmView is one generated page the command may add prose to.
type llmView struct {
	page, name string
	specs      []DocSpec
	unmapped   []BDDScenario
}

type llmProseRequest struct {
	Task  string    `json:"task"`
	View  string    `json:"view"`
	Specs []DocSpec `json:"specs"`
}

type llmComponentRequest struct {
	Task     string `json:"task"`
	View     string `json:"view"`
	Scenario struct {
		ID   string `json:"id"`
		When string `json:"when"`
		Then string `json:"then"`
	} `json:"scenario"`
	Packages []string `json:"packages"`
}

// enrichLLM fills out.Prose for each view. A view whose call fails is left out,
// so its page keeps whatever prose it has, and a warning goes to out.LLMWarnings.
func enrichLLM(repoRoot string, out *DocsOutput, views []llmView) error {
	command, timeout, err := LLMSettings(repoRoot)
	if err != nil {
		return err
	}
	if len(command) == 0 {
		return nil
	}
	e := &llmEnricher{command: command, timeout: timeout, cache: loadLLMCache(repoRoot)}
	var dirs map[string]bool
	var dirList []string
	for _, v := range views {
		prose, err := e.text("prose:"+v.name, llmProseRequest{Task: "prose", View: v.name, Specs: v.specs})
		if err != nil {
			var un llmUnavailable
			if errors.As(err, &un) {
				out.LLMWarnings = append(out.LLMWarnings, fmt.Sprintf("llm: %v; no view was changed and the rest of this run skips the command", err))
				break
			}
			out.LLMWarnings = append(out.LLMWarnings, fmt.Sprintf("llm: view %s: %v; its prose chunk is left as it is", v.name, err))
			continue
		}
		var lines []string
		failed, stop := false, false
		for _, sc := range v.unmapped {
			if dirs == nil {
				pkgs, perr := ScanGoPackages(repoRoot)
				if perr != nil {
					return perr
				}
				dirs = map[string]bool{}
				for _, p := range pkgs {
					dirs[p.Dir] = true
					dirList = append(dirList, p.Dir)
				}
				sort.Strings(dirList)
			}
			req := llmComponentRequest{Task: "name_component", View: v.name, Packages: dirList}
			req.Scenario.ID, req.Scenario.When, req.Scenario.Then = sc.ID, sc.When, sc.Then
			name, err := e.text("component:"+v.name+":"+sc.ID, req)
			if err != nil {
				out.LLMWarnings = append(out.LLMWarnings, fmt.Sprintf("llm: view %s scenario %s: %v; its prose chunk is left as it is", v.name, sc.ID, err))
				failed = true
				var un llmUnavailable
				stop = errors.As(err, &un)
				break
			}
			if !dirs[name] {
				out.LLMWarnings = append(out.LLMWarnings, fmt.Sprintf("llm: view %s scenario %s: %q is not a package of this repository; no suggestion shown", v.name, sc.ID, truncRunes(name, 60)))
				continue
			}
			lines = append(lines, fmt.Sprintf("Suggested component (LLM) for %s: `%s`", sc.ID, name))
		}
		if failed {
			if stop {
				break
			}
			continue
		}
		body := prose
		if len(lines) > 0 {
			body += "\n\n" + strings.Join(lines, "\n\n")
		}
		out.Prose[v.page] = body
	}
	if e.dirty {
		if err := saveLLMCache(repoRoot, e.cache); err != nil {
			out.LLMWarnings = append(out.LLMWarnings, fmt.Sprintf("llm: could not save the cache: %v", err))
		}
	}
	return nil
}
