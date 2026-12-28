package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var validateCmdBacktickRE = regexp.MustCompile("`([^`]+)`")

// FinishPropose runs propose-context (warn-only), manifest verify, and score.
func FinishPropose(repoRoot, slug string, stdout, stderr io.Writer) error {
	// One run for the whole command: the manifest check and the score both ask
	// for the review hints of the same plan, and the second finds them kept.
	defer shareReviewScan()()
	slug = strings.TrimSpace(slug)
	if !ValidChangeSlug(slug) {
		return fmt.Errorf("invalid change slug %q", slug)
	}
	rep, err := ProposeContext(repoRoot, slug, ProposeContextOpts{WarningsOnly: true})
	if err != nil {
		return err
	}
	for _, w := range rep.Warnings {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	for _, o := range rep.Overlaps {
		if o.Unordered {
			_, _ = fmt.Fprintf(stderr, "warning: %q shares packages with this change and no blocks link joins their issues; run `%s tracker link <issue> blocks <issue>` so the later one waits (`%s change wait`)\n", o.OtherSlug, CLIName, CLIName)
		}
	}
	if faults := proposeFaults(repoRoot, slug, len(rep.Overlaps) > 0, stdout, stderr); len(faults) > 0 {
		return joinFaults(faults)
	}
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return err
	}
	if w := gapCheckWarning(string(raw), len(rep.Overlaps) > 0); w != "" {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	for _, w := range WorkspaceLockWarnings(repoRoot, time.Now()) {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	sc, err := ScoreChangeManifest(repoRoot, slug)
	if err != nil {
		return err
	}
	out := ScoreJSON(sc)
	enc := json.NewEncoder(stdout)
	if err := enc.Encode(out); err != nil {
		return err
	}
	// Backstop for a change made before the upgrade or by hand: no-op when the
	// change already links a card, or the tracker makes none.
	// Its note goes to stderr: stdout ends with the score JSON that callers parse.
	EnsureCardAfter(repoRoot, slug, stderr, stderr)
	MirrorAfterChange(repoRoot, slug, stderr)
	return nil
}

// gapCheckWarning asks for the gap check to be recorded when the plan has no
// `## Gaps` section. The simple band skips the check, so it gets no warning.
// It reads as a next step: the first finish-propose always runs before the check.
func gapCheckWarning(text string, overlap bool) string {
	if hasSection(text, "Gaps") {
		return ""
	}
	req := sectionMarkdown(text, "User request")
	if proposeBand(req, groundedAcceptanceBullets(req, sectionMarkdown(text, "Acceptance")), overlap) == "simple" {
		return ""
	}
	return "gap check not recorded: run the gap check, then add ## Gaps and re-run finish-propose"
}

func proposePhasesReady(repoRoot, slug string, overlap bool) error {
	faults := proposePhaseFaults(repoRoot, slug, overlap)
	if len(faults) == 0 {
		return nil
	}
	return faults[0]
}

// proposePhaseFaults returns every phase fault of the plan, as proposePhasesReady words them.
func proposePhaseFaults(repoRoot, slug string, overlap bool) []error {
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return []error{err}
	}
	text := string(raw)
	req := sectionMarkdown(text, "User request")
	band := proposeBand(req, groundedAcceptanceBullets(req, sectionMarkdown(text, "Acceptance")), overlap)
	if band != "context" && band != "goldfish" {
		return nil
	}
	tasks := expandPhaseFiles(repoRoot, slug, sectionMarkdown(text, "Tasks"))
	corpus := req + "\n" + sectionMarkdown(text, "Acceptance") + "\n" + sectionMarkdown(text, "Observed")
	var out []error
	for _, fault := range findPhaseFaults(tasks, corpus) {
		out = append(out, fmt.Errorf("phases: %s plan is not ready: %s %s task %s token %s", band, fault.check, fault.heading, fault.task, fault.token))
	}
	return out
}

// maxProposeFaults caps the faults one finish-propose run prints.
const maxProposeFaults = 25

// proposeFaults runs every gate of FinishPropose in its order and returns all
// faults. stdout gets the verify line once the manifest gate passes.
func proposeFaults(repoRoot, slug string, overlap bool, stdout, stderr io.Writer) []error {
	var faults []error
	if w := DomainWarning(repoRoot, slug); w != "" {
		faults = append(faults, fmt.Errorf("finish-propose: %s", w))
	}
	manifest := manifestFaults(repoRoot, slug)
	for _, err := range manifest {
		faults = append(faults, fmt.Errorf("change verify: %w", err))
	}
	raw, rerr := os.ReadFile(changeFilePath(repoRoot, slug))
	if len(manifest) == 0 {
		_, _ = fmt.Fprintf(stdout, "qrtx change verify: OK (%s)\n", slug)
		if rerr == nil {
			for _, w := range wholeSuiteValidateWarnings(string(raw)) {
				_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
			}
		}
	}
	faults = append(faults, proposePhaseFaults(repoRoot, slug, overlap)...)
	if rerr != nil {
		return append(faults, rerr)
	}
	if err := proposeDiagnosticReady(string(raw)); err != nil {
		faults = append(faults, err)
	}
	return append(faults, constitutionSectionFaults(repoRoot, slug, string(raw))...)
}

// joinFaults words faults as one error: a lone fault keeps its text, several
// print one per line, capped at maxProposeFaults.
func joinFaults(faults []error) error {
	if len(faults) == 1 {
		return faults[0]
	}
	lines := make([]string, 0, len(faults)+1)
	for i, f := range faults {
		if i == maxProposeFaults {
			lines = append(lines, fmt.Sprintf("… and %d more", len(faults)-maxProposeFaults))
			break
		}
		lines = append(lines, f.Error())
	}
	return errors.New(strings.Join(lines, "\n"))
}

var failureRequestRE = regexp.MustCompile(`(?i)\b(drops?|dropped|empty|old script|fails?|failed|failure|broken|not working)\b`)

func failureShapedRequest(req string) bool {
	return failureRequestRE.MatchString(req)
}

func observedHasCommandResult(observed string) bool {
	if strings.Contains(observed, "`") || strings.Contains(observed, "/") {
		return true
	}
	lower := strings.ToLower(observed)
	return strings.Contains(lower, "http") || strings.Contains(lower, "exit")
}

func proposeDiagnosticReady(text string) error {
	if !failureShapedRequest(sectionMarkdown(text, "User request")) {
		return nil
	}
	if observedHasCommandResult(sectionMarkdown(text, "Observed")) {
		return nil
	}
	return fmt.Errorf("diagnostic: failure request has no command result in Observed")
}

// FinishApply runs verify, scenario coverage, the diff check, verify-ast when packages are listed, then run-validate.
func FinishApply(repoRoot, slug string, stdout, stderr io.Writer) error {
	slug = strings.TrimSpace(slug)
	if err := CheckDomains(repoRoot); err != nil {
		return err
	}
	if w := DomainWarning(repoRoot, slug); w != "" {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	if err := ValidateChangeManifest(repoRoot, slug); err != nil {
		return fmt.Errorf("change verify: %w", err)
	}
	_, _ = fmt.Fprintf(stdout, "qrtx change verify: OK (%s)\n", slug)
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return err
	}
	if err := checkScenarioCoverage(repoRoot, slug, string(raw)); err != nil {
		return fmt.Errorf("scenario coverage: %w", err)
	}
	if open, err := deferredQuestions(repoRoot, slug); err != nil {
		return err
	} else if len(open) > 0 {
		return fmt.Errorf("deferred questions still open (%d): %s; answer each and tick its `ask later:` task", len(open), strings.Join(open, "; "))
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return err
	}
	if err := checkDiff(repoRoot, slug, cfg, stderr); err != nil {
		return err
	}
	man, err := ParseChangeFile(repoRoot, slug)
	if err != nil {
		return err
	}
	if len(man.Packages) > 0 {
		if err := VerifyAST(stderr, repoRoot, man.Packages); err != nil {
			return err
		}
	}
	if err := RunValidateTasks(repoRoot, slug, stdout, stderr); err != nil {
		return err
	}
	MirrorAfterChange(repoRoot, slug, stderr)
	ReviewAfterApply(repoRoot, slug, stderr)
	return nil
}

// RunValidateTasks executes unchecked Validate harness lines (allowlisted).
func RunValidateTasks(repoRoot, slug string, stdout, stderr io.Writer) error {
	path := changeFilePath(repoRoot, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	boxes := parseValidateCheckboxes(string(raw))
	escape := firstEnv(RunValidateEnv) == "1"
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return err
	}
	ran, skipped := 0, 0
	for _, box := range boxes {
		if box.done {
			continue
		}
		cmd, skip, err := extractValidateCommand(box.text)
		if err != nil {
			return err
		}
		if skip {
			skipped++
			_, _ = fmt.Fprintf(stderr, "run-validate: skip (manual): %s\n", truncateRunes(box.text, 80))
			continue
		}
		if cmd == "" {
			return fmt.Errorf("run-validate: no command in validate task: %s", truncateRunes(box.text, 120))
		}
		if why := validateCommandProblem(cmd, escape, cfg.ValidateAllow); why != "" {
			return fmt.Errorf("run-validate: command %s: %s", why, redactAssignments(cmd))
		}
		_, _ = fmt.Fprintf(stderr, "run-validate: %s\n", cmd)
		c := exec.Command("bash", "-lc", cmd)
		c.Dir = repoRoot
		c.Stdout = stdout
		c.Stderr = stderr
		c.Env = os.Environ()
		runErr := c.Run()
		exit := 0
		var ee *exec.ExitError
		if runErr != nil && errors.As(runErr, &ee) {
			exit = commandExitStatus(ee)
		}
		// A line that ran leaves its result with the scenarios it covers, for a
		// pass and for a fail; a line that could not start left none.
		if runErr == nil || exit != 0 {
			recordValidateEvidence(repoRoot, slug, box.text, cmd, exit, stderr)
		}
		if runErr != nil {
			return fmt.Errorf("run-validate: %w", runErr)
		}
		ran++
	}
	_, _ = fmt.Fprintf(stdout, "run-validate: OK (%s) ran=%d skipped=%d\n", slug, ran, skipped)
	return nil
}

type validateCheckbox struct {
	done bool
	text string
}

func parseValidateCheckboxes(md string) []validateCheckbox {
	section := sectionMarkdown(md, "Validate")
	out := []validateCheckbox{}
	for _, line := range strings.Split(section, "\n") {
		m := sddCheckboxRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		done := strings.EqualFold(m[1], "x")
		out = append(out, validateCheckbox{done: done, text: strings.TrimSpace(m[2])})
	}
	return out
}

func extractValidateCommand(taskText string) (cmd string, skip bool, err error) {
	lower := strings.ToLower(taskText)
	if strings.Contains(lower, "manual:") {
		return "", true, nil
	}
	if isTemplateValidateTask(taskText) {
		return "", false, fmt.Errorf("validate task still template/TBD")
	}
	taskText = stripScenarioCoverage(taskText)
	if m := validateCmdBacktickRE.FindStringSubmatch(taskText); len(m) >= 2 {
		return strings.TrimSpace(m[1]), false, nil
	}
	// Bare command after V1.x prefix (no backticks).
	trim := strings.TrimSpace(taskText)
	if idx := strings.Index(trim, " "); idx > 0 && strings.HasPrefix(trim, "V") {
		rest := strings.TrimSpace(trim[idx+1:])
		if rest != "" && !strings.HasPrefix(strings.ToLower(rest), "optional") {
			return rest, false, nil
		}
	}
	return "", false, nil
}

var scenarioCoverageRE = regexp.MustCompile(`(?i)\s*[(\[—–:;,-]*\s*covers\s+S\d+(?:\s*,\s*S\d+)*\s*[)\]]?\s*$`)

// stripScenarioCoverage drops a trailing `covers S1,S2` clause so it is never run as part of a bare command.
func stripScenarioCoverage(taskText string) string {
	return strings.TrimSpace(scenarioCoverageRE.ReplaceAllString(taskText, ""))
}

// shellOperator scans cmd once, as bash would read its quotes, and names the
// first thing that makes it more than one plain command: an operator (; & &&
// || | < > or a newline) outside quotes, a command or process substitution
// ($( ` <( >() outside single quotes, $' or $" outside quotes, or a quote that
// is not closed. It returns "" for a plain command. A backslash escapes the
// next character outside quotes and inside double quotes, and means nothing
// inside single quotes.
func shellOperator(cmd string) string {
	const (
		outside = iota
		single
		double
	)
	state := outside
	for i := 0; i < len(cmd); i++ {
		c := cmd[i]
		next := byte(0)
		if i+1 < len(cmd) {
			next = cmd[i+1]
		}
		switch state {
		case single:
			if c == '\'' {
				state = outside
			}
			continue
		case double:
			switch {
			case c == '\\':
				i++
			case c == '"':
				state = outside
			case c == '`':
				return "a backtick outside single quotes"
			case c == '$' && next == '(':
				return "`$(` outside single quotes"
			}
			continue
		}
		switch c {
		case '\\':
			i++
		case '\'':
			state = single
		case '"':
			state = double
		case '`':
			return "a backtick outside single quotes"
		case '\n':
			return "a newline outside quotes"
		case ';':
			return "`;` outside quotes"
		case '&':
			if next == '&' {
				return "`&&` outside quotes"
			}
			return "`&` outside quotes"
		case '|':
			if next == '|' {
				return "`||` outside quotes"
			}
			return "`|` outside quotes"
		case '<', '>':
			if next == '(' {
				return "`" + string(c) + "(` outside quotes"
			}
			return "`" + string(c) + "` outside quotes"
		case '$':
			switch next {
			case '(':
				return "`$(` outside single quotes"
			case '\'', '"':
				return "`$" + string(next) + "` outside quotes"
			}
		}
	}
	if state != outside {
		return "a quote that is not closed"
	}
	return ""
}

// validateCommandProblem says why run-validate and evidence record may not run
// cmd, or returns "" when they may. escape (QRTX_RUN_VALIDATE=1) admits every
// command. Otherwise the command must be one plain command (shellOperator) and
// start, after any leading NAME=value words, with a built-in or validate_allow
// prefix. extra holds the repo's validate_allow prefixes.
func validateCommandProblem(cmd string, escape bool, extra []string) string {
	if escape {
		return ""
	}
	cmd = strings.TrimSpace(cmd)
	if what := shellOperator(cmd); what != "" {
		return "has " + what + ", so it is not one plain command; give each command its own Validate line (set " + EnvRunValidate + "=1 to run it anyway)"
	}
	if !validatePrefixAllowed(cmd, extra) {
		return "not allowlisted (set " + EnvRunValidate + "=1 to override)"
	}
	return ""
}

// allowedValidateCommand reports whether run-validate may execute cmd.
// extra holds the repo's validate_allow prefixes.
func allowedValidateCommand(cmd string, escape bool, extra []string) bool {
	return validateCommandProblem(cmd, escape, extra) == ""
}

// validatePrefixAllowed is the prefix rule: after leading NAME=value words the
// command starts with a built-in or validate_allow prefix.
func validatePrefixAllowed(cmd string, extra []string) bool {
	cmd = strings.TrimSpace(cmd)
	// Strip leading env assignments for prefix check.
	check := cmd
	for {
		eq := strings.Index(check, "=")
		if eq < 0 {
			break
		}
		sp := strings.Index(check, " ")
		if sp < 0 || sp < eq {
			break
		}
		check = strings.TrimSpace(check[sp+1:])
	}
	allowed := []string{
		"go test ",
		"go run ",
		"python3 -m unittest ",
		"python3 scripts/",
		CLIName + " ",
		"./" + CLIName + " ",
	}
	allowed = append(allowed, extra...)
	for _, p := range allowed {
		if strings.HasPrefix(check, p) {
			return true
		}
	}
	for _, name := range RepoEnv {
		if strings.HasPrefix(cmd, name+"=") {
			return validatePrefixAllowed(check, extra)
		}
	}
	if strings.HasPrefix(cmd, "PYTHONPATH=") {
		return validatePrefixAllowed(check, extra)
	}
	return false
}
