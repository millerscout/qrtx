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

// underChanges reports whether path names a file below sdd/changes/ but not
// below its archive/ folder, judged by the text of the path alone.
func underChanges(path string) bool {
	return qrtx.UnderChanges(path)
}

// midTurnLine returns the rotation line due right after an edit of a file of
// the picked change (file) or a `change tick` command (slug, "" for the
// picked change), as the hook answer; "" when nothing is due.
func midTurnLine(hook hookInput, file, flagSlug string) string {
	root, ok := qrtx.ProjectRoot(hookCwd(hook))
	if !ok {
		return ""
	}
	picked, err := qrtx.PickChange(root, "")
	if err != nil {
		return ""
	}
	if file != "" {
		rel := filepath.ToSlash(file)
		if filepath.IsAbs(file) {
			r, err := filepath.Rel(root, file)
			if err != nil {
				return ""
			}
			rel = filepath.ToSlash(r)
		}
		if !strings.HasPrefix(rel, "sdd/changes/"+picked+"/") {
			return ""
		}
	}
	if flagSlug != "" && flagSlug != picked {
		return ""
	}
	who := qrtx.ResolveSession(root, "", hook.SessionID)
	line := rotationAdvice(root, hook, who, time.Now())
	if line == "" {
		return ""
	}
	return rotationContext(line)
}

// runRotate is `sync rotate --hook`, run after an Edit or Write. It prints
// the rotation line that is due right after a file of the picked change was
// edited, as hook context, and nothing in any other case. It never fails.
func runRotate(hook hookInput, stdout io.Writer) error {
	if hook.ToolName != "Edit" && hook.ToolName != "Write" {
		return nil
	}
	if !underChanges(hook.ToolInput.FilePath) {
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
