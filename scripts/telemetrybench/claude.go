package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

// inherited variables that would change a run or tie it to the calling session.
var inherited = []string{
	"QRTX_SESSION", "QRTX_REPO", "CLAUDE_ENV_FILE", "ANTHROPIC_MODEL", "CLAUDE_CODE_EFFORT_LEVEL",
	"CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_DISABLE_ADVISOR_TOOL", "PWD", "OLDPWD",
}

func cleanEnv(env []string, drop ...string) []string {
	var out []string
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); !slices.Contains(drop, k) {
			out = append(out, kv)
		}
	}
	return out
}

// request is one Claude Code run to start.
type request struct {
	name, prompt string
	tools        string   // built-in tools available; empty for none
	allowed      []string // tool rules allowed without asking
	dir          string   // working directory; a new one when empty
	settings     string   // extra settings, a file or JSON
	advisor      bool
	model        string // overrides --model

	session, effort, permission string
	path                        string // put first on PATH
	timeout                     time.Duration
	prepare                     func() error // fills the new working directory
}

// result is what the run's stream output reported.
type result struct {
	session string
	models  map[string]*telemetry.Tokens
	ended   string // "ok", "timeout" or "error"
	costUSD float64
	// calls counts the tool calls in the stream by tool name, so a failed
	// check can tell "never called" from "called but not stored".
	calls map[string]int
	// utilization of the five-hour window, nil when none was reported.
	utilization *float64
}

func (b *bench) start(ctx context.Context, r request) (result, error) {
	out := filepath.Join(b.dir, r.name)
	if err := os.Mkdir(out, 0o700); err != nil {
		return result{}, err
	}
	if r.dir == "" {
		r.dir = filepath.Join(out, "work")
		if err := os.Mkdir(r.dir, 0o700); err != nil {
			return result{}, err
		}
	}
	if r.prepare != nil {
		if err := r.prepare(); err != nil {
			return result{}, err
		}
	}
	model := b.model
	if r.model != "" {
		model = r.model
	}
	args := []string{"-p", r.prompt, "--model", model, "--output-format", "stream-json", "--verbose",
		"--strict-mcp-config", "--tools", r.tools}
	for flag, value := range map[string]string{"--session-id": r.session, "--effort": r.effort, "--permission-mode": r.permission} {
		if value != "" {
			args = append(args, flag, value)
		}
	}
	if r.settings != "" {
		args = append(args, "--settings", r.settings)
	}
	// Last, one argument each: the flag takes every argument that follows, and
	// a rule may hold spaces.
	if len(r.allowed) > 0 {
		args = append(append(args, "--allowedTools"), r.allowed...)
	}
	if r.timeout == 0 {
		r.timeout = runTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.claude, args...)
	cmd.Dir = r.dir
	cmd.Env = cleanEnv(os.Environ(), inherited...)
	if !r.advisor {
		cmd.Env = append(cmd.Env, "CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1")
	}
	cmd.Env = append(cmd.Env, "PWD="+r.dir)
	if r.path != "" {
		cmd.Env = append(cmd.Env, "PATH="+r.path+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	ownGroup(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if werr := errors.Join(
		os.WriteFile(filepath.Join(out, "stream.jsonl"), stdout.Bytes(), 0o600),
		os.WriteFile(filepath.Join(out, "stderr.log"), stderr.Bytes(), 0o600)); werr != nil {
		return result{}, werr
	}
	res := parseStream(&stdout)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		res.ended = "timeout"
	case err != nil:
		res.ended = "error"
		if errors.Is(err, exec.ErrNotFound) {
			return res, err
		}
	}
	return res, nil
}

// parseStream reads --output-format stream-json. Without a result line the run
// ended in error.
func parseStream(r io.Reader) result {
	res := result{ended: "error", calls: map[string]int{}}
	seen := map[string]bool{}
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		var e struct {
			Type      string  `json:"type"`
			SessionID string  `json:"session_id"`
			IsError   bool    `json:"is_error"`
			Cost      float64 `json:"total_cost_usd"`
			Message   *struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
			RateLimit *struct {
				Windows map[string]struct {
					Utilization *float64 `json:"utilization"`
				} `json:"unifiedWindows"`
			} `json:"rate_limit_info"`
			Models map[string]struct {
				Input      int64 `json:"inputTokens"`
				Output     int64 `json:"outputTokens"`
				CacheRead  int64 `json:"cacheReadInputTokens"`
				CacheWrite int64 `json:"cacheCreationInputTokens"`
			} `json:"modelUsage"`
		}
		if json.Unmarshal(line, &e) == nil {
			if e.SessionID != "" {
				res.session = e.SessionID
			}
			if e.Message != nil {
				var blocks []struct {
					Type string `json:"type"`
					ID   string `json:"id"`
					Name string `json:"name"`
				}
				// A user message's content may be plain text.
				_ = json.Unmarshal(e.Message.Content, &blocks)
				for _, c := range blocks {
					if strings.HasSuffix(c.Type, "tool_use") && (c.ID == "" || !seen[c.ID]) {
						seen[c.ID] = true
						res.calls[c.Name]++
					}
				}
			}
			if e.RateLimit != nil {
				if w, ok := e.RateLimit.Windows["five_hour"]; ok && w.Utilization != nil {
					res.utilization = w.Utilization
				}
			}
			if e.Type == "result" {
				res.costUSD = e.Cost
				if !e.IsError {
					res.ended = "ok"
				}
				if len(e.Models) > 0 {
					res.models = map[string]*telemetry.Tokens{}
					for name, m := range e.Models {
						res.models[name] = &telemetry.Tokens{Input: m.Input, Output: m.Output, CacheRead: m.CacheRead, CacheWrite: m.CacheWrite}
					}
				}
			}
		}
		if err != nil {
			return res
		}
	}
}
