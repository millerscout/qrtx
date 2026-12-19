package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// TickResult lists the ids TickTasks changed and the ids that already had the
// requested state.
type TickResult struct {
	Changed []string
	Already []string
}

type tickLine struct {
	file  string // path relative to the change folder
	index int
}

// TickTasks marks (or with undo, unmarks) task and Validate lines by id in
// change.sdd.md and the phase files its roadmap names. Only the checkbox of
// each named line changes. Every id is resolved before any file is written.
func TickTasks(repoRoot, slug string, ids []string, undo bool) (TickResult, error) {
	var res TickResult
	if len(ids) == 0 {
		return res, fmt.Errorf("tick: pass at least one task id")
	}
	dir := changeDir(repoRoot, slug)
	mainRaw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return res, err
	}
	files := []string{changeFileName}
	for _, ph := range parseRoadmap(sectionMarkdown(string(mainRaw), "Tasks")) {
		if ph.File != "" {
			files = append(files, filepath.ToSlash(ph.File))
		}
	}
	contents := map[string][]string{}
	byID := map[string][]tickLine{}
	var allIDs []string
	for _, rel := range files {
		if _, seen := contents[rel]; seen {
			continue
		}
		raw := mainRaw
		if rel != changeFileName {
			if raw, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
				return res, fmt.Errorf("tick: phase file %s named by the roadmap: %w", rel, err)
			}
		}
		lines := strings.Split(string(raw), "\n")
		contents[rel] = lines
		inFence, inScope := false, rel != changeFileName
		for i, line := range lines {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "```") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			if strings.HasPrefix(line, "## ") {
				name := strings.TrimSpace(strings.TrimPrefix(line, "## "))
				inScope = rel != changeFileName || name == "Tasks" || name == "Validate"
				continue
			}
			if !inScope || sddCheckboxRE.FindStringSubmatch(trim) == nil {
				continue
			}
			if id := taskID(trim); id != "" {
				if len(byID[id]) == 0 {
					allIDs = append(allIDs, id)
				}
				byID[id] = append(byID[id], tickLine{rel, i})
			}
		}
	}
	to := "x"
	if undo {
		to = " "
	}
	seen := map[string]bool{}
	var targets []tickLine
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		hits := byID[id]
		switch {
		case len(hits) == 0:
			var open []string
			for _, o := range allIDs {
				l := byID[o][0]
				if m := sddCheckboxRE.FindStringSubmatch(strings.TrimSpace(contents[l.file][l.index])); m != nil && (m[1] == " ") != undo {
					open = append(open, o)
				}
			}
			return res, fmt.Errorf("tick: no task %q in change %q; ids you can change: %s", id, slug, strings.Join(open, ", "))
		case len(hits) > 1:
			var where []string
			for _, h := range hits {
				where = append(where, h.file)
			}
			return res, fmt.Errorf("tick: id %q is on %d lines (%s); make the ids unique first", id, len(hits), strings.Join(where, ", "))
		}
		h := hits[0]
		line := contents[h.file][h.index]
		m := sddCheckboxRE.FindStringSubmatch(strings.TrimSpace(line))
		if (m[1] == " ") == undo {
			res.Already = append(res.Already, id)
			continue
		}
		targets = append(targets, h)
		res.Changed = append(res.Changed, id)
	}
	touched := map[string]bool{}
	for _, h := range targets {
		line := contents[h.file][h.index]
		open := strings.Index(line, "[")
		contents[h.file][h.index] = line[:open+1] + to + line[open+2:]
		touched[h.file] = true
	}
	for rel := range touched {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.WriteFile(path, []byte(strings.Join(contents[rel], "\n")), 0o644); err != nil {
			return res, err
		}
	}
	return res, nil
}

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
