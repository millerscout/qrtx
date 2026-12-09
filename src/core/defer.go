package qrtx

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Deferred questions: a question an sdd skill would stop for, parked as an
// unchecked `ask later:` task so work goes on and the plan still cannot finish
// until someone answers it.

const deferPrefix = "ask later:"

// deferredQuestions lists the unchecked `ask later:` tasks of a change's
// Tasks section, as the question text after the prefix.
func deferredQuestions(repoRoot, slug string) ([]string, error) {
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(sectionMarkdown(string(raw), "Tasks"), "\n") {
		m := sddCheckboxRE.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil || m[1] != " " {
			continue
		}
		body := taskProse(strings.TrimSpace(line))
		if strings.HasPrefix(body, deferPrefix) {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(body, deferPrefix)))
		}
	}
	return out, nil
}

// nextTaskID returns the id after last ("2.3" gives "2.4"), or "1.1" when last
// is not a task number.
func nextTaskID(last string) string {
	dot := strings.LastIndex(last, ".")
	if dot < 0 {
		return "1.1"
	}
	n, err := strconv.Atoi(last[dot+1:])
	if err != nil {
		return "1.1"
	}
	return fmt.Sprintf("%s.%d", last[:dot], n+1)
}

// DeferQuestion appends an unchecked `ask later:` task to the Tasks section of
// the change and returns its task id. The question is one line; backticks are
// turned into quotes so the plan's own checks do not read it as code.
func DeferQuestion(repoRoot, slug, question string) (string, error) {
	question = strings.Join(strings.Fields(strings.ReplaceAll(question, "`", "'")), " ")
	if question == "" {
		return "", fmt.Errorf("defer: pass the question to defer")
	}
	path := changeFilePath(repoRoot, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	lines := strings.Split(string(raw), "\n")
	inTasks, last, lastID, end := false, -1, "", -1
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "## ") {
			if inTasks {
				end = i
				break
			}
			inTasks = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(trim, "## ")), "Tasks")
			continue
		}
		if inTasks && sddCheckboxRE.FindStringSubmatch(trim) != nil {
			last, lastID = i, taskID(trim)
		}
	}
	if !inTasks && end < 0 {
		return "", fmt.Errorf("defer: change %q has no ## Tasks section", slug)
	}
	if last < 0 {
		return "", fmt.Errorf("defer: change %q has no task to follow; its tasks live outside change.sdd.md", slug)
	}
	id := nextTaskID(lastID)
	task := fmt.Sprintf("- [ ] %s %s %s", id, deferPrefix, question)
	lines = append(lines[:last+1], append([]string{task}, lines[last+1:]...)...)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return "", err
	}
	return id, nil
}
