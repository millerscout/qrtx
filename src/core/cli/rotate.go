package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

var changeTickRE = regexp.MustCompile(`\bchange\s+tick\b`)

// rotationContext is the PostToolUse answer that gives the agent a rotation
// line as hook context.
func rotationContext(line string) string {
	out := map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     "PostToolUse",
		"additionalContext": line,
	}}
	b, _ := json.Marshal(out)
	return string(b)
}

// hookCwd is the directory a hook ran in.
func hookCwd(hook hookInput) string {
	if hook.Cwd != "" {
		return hook.Cwd
	}
	wd, _ := os.Getwd()
	return wd
}

// ownFile reports whether file, absolute or relative to root, is a file of
// the project that a session on the change slug edits: inside root, and not
// below the archive or another change's folder.
func ownFile(root, slug, file string) bool {
	rel := filepath.Clean(file)
	if filepath.IsAbs(rel) {
		r, err := filepath.Rel(root, rel)
		if err != nil {
			return false
		}
		rel = r
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	if in, ok := strings.CutPrefix(rel, "sdd/changes/"); ok {
		if dir, _, sub := strings.Cut(in, "/"); sub {
			return dir == slug
		}
	}
	return true
}

// sessionChange is the pick of the edit hook, a variable for tests.
var sessionChange = qrtx.SessionChange

// midTurnLine returns the rotation line due right after an edit of a file of
// the project (file, see ownFile) or a `change tick` command (slug, "" for
// the picked change), as the hook answer; "" when nothing is due, or when an
// agent inside the session made the call, so that the once-only line stays
// for the main conversation.
func midTurnLine(hook hookInput, file, flagSlug string) string {
	if hook.AgentID != "" {
		return ""
	}
	root, ok := qrtx.ProjectRoot(hookCwd(hook))
	if !ok {
		return ""
	}
	who := qrtx.ResolveSession(root, "", hook.SessionID)
	// Before a change is picked: a compaction counts in any project.
	recordCompaction(root, hook, who)
	// With rotation off there is no line, so no change is picked for one.
	if cfg, err := qrtx.LoadRepoConfig(root); err != nil || rotationOff(cfg) {
		return ""
	}
	changeRoot, picked, ok := sessionChange(root, who)
	if !ok {
		return ""
	}
	if file != "" && changeRoot != root {
		// The change's root has its links resolved, and a relative file is
		// one of the hook's root.
		if !filepath.IsAbs(file) {
			file = filepath.Join(root, file)
		}
		if resolved, err := filepath.EvalSymlinks(file); err == nil {
			file = resolved
		}
	}
	if file != "" && !ownFile(changeRoot, picked, file) {
		return ""
	}
	if flagSlug != "" && flagSlug != picked {
		return ""
	}
	line := rotationAdviceFor(root, hook, who, time.Now(), false, func() (string, string, bool) { return changeRoot, picked, true })
	if line == "" {
		return ""
	}
	return rotationContext(line)
}

// runRotate is `sync rotate --hook`, run after an Edit or Write. It prints
// the rotation line that is due right after a file of the project was edited,
// as hook context, and nothing in any other case (see midTurnLine). It never
// fails.
func runRotate(hook hookInput, stdout io.Writer) error {
	if hook.ToolName != "Edit" && hook.ToolName != "Write" {
		return nil
	}
	if hook.ToolInput.FilePath == "" {
		return nil
	}
	if out := midTurnLine(hook, hook.ToolInput.FilePath, ""); out != "" {
		fmt.Fprintln(stdout, out)
	}
	return nil
}

// tickSlug returns the change a `change tick` command names with --change,
// and whether the command holds `change tick` at all.
func tickSlug(cmd string) (slug string, ok bool) {
	if !changeTickRE.MatchString(cmd) {
		return "", false
	}
	fields := strings.Fields(cmd)
	for i, f := range fields {
		switch {
		case f == "--change" && i+1 < len(fields):
			return strings.Trim(fields[i+1], `"'`), true
		case strings.HasPrefix(f, "--change="):
			return strings.Trim(strings.TrimPrefix(f, "--change="), `"'`), true
		}
	}
	return "", true
}
