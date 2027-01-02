package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/skills"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// Prompting reads from promptIn, and only when isTerminal reports a terminal.
var (
	promptIn   io.Reader = os.Stdin
	isTerminal           = func() bool {
		fi, err := os.Stdin.Stat()
		return err == nil && fi.Mode()&os.ModeCharDevice != 0
	}
	promptReader *bufio.Reader
)

func ask(stdout io.Writer, question string) string {
	if promptReader == nil {
		promptReader = bufio.NewReader(promptIn)
	}
	fmt.Fprint(stdout, question)
	line, err := promptReader.ReadString('\n')
	promptAtEOF = err != nil && line == ""
	return strings.TrimSpace(line)
}

// promptAtEOF is true when the last ask hit the end of input.
var promptAtEOF bool

func promptEOF() bool { return promptAtEOF }

// need returns the flag's value, prompting for it on a terminal; otherwise a
// missing value is an error naming the flag.
func need(args []string, flag, question string, stdout io.Writer) (string, error) {
	if v := flagValue(args, flag); v != "" {
		return v, nil
	}
	if w := activeWizard; w != nil {
		return w.text(w.backend+"/"+flag, question, func(v string) error {
			if v == "" {
				return errors.New("a value is needed here")
			}
			return nil
		})
	}
	if isTerminal() {
		if v := ask(stdout, question+": "); v != "" {
			return v, nil
		}
	}
	return "", fmt.Errorf("missing %s", flag)
}

type step struct{ action, what string }

func printSteps(w io.Writer, steps []step) {
	for _, s := range steps {
		fmt.Fprintf(w, "%-10s %s\n", s.action, s.what)
	}
}

func hostOf(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%q is not a URL", raw)
	}
	return strings.ToLower(u.Host), nil
}

// setupPlan is a parsed `tracker setup` with its switch decision. Building
// it writes nothing.
type setupPlan struct {
	backend     string
	cfg         map[string]any
	host, scope string
	bind        kit.Binding
	oidc        *kit.OIDCBinding  // set by --oidc-helper: bound in oidc.yaml, not credentials.yaml
	login       *kit.LoginBinding // set by --login-issuer: bound in login.yaml, not credentials.yaml
	googleIAP   bool              // set by --login-google-iap: login.yaml and a keyless credentials.yaml binding in one call
	noBind      bool
	root        string
	rep         qrtx.SwitchReport
	migrate     qrtx.MigrateOptions
	confirmed   *bool // the wizard's answer to the credential question
	// grant, a workspace id, is added to every binding the host has instead
	// of replacing one binding: a trackers.yaml rule's scope.
	grant string
	// rule is set for a rule picked in the wizard; newProject names the
	// project to create there before anything is written.
	rule       *qrtx.TrackerRuleInfo
	project    string // the picked project's name
	newProject string
}

// binder is the function that writes p's credential binding.
func (p *setupPlan) binder() func(*setupPlan, []string, io.Writer) ([]step, bool, error) {
	switch {
	case p.grant != "":
		return bindGrant
	case p.googleIAP:
		return bindGoogleIAP
	case p.login != nil:
		return bindLogin
	case p.oidc != nil:
		return bindOIDC
	}
	return bindCredentials
}

// trackerSetup writes the tracker block, binds credentials and runs a
// read-only check. It prints its steps and returns them for `qrtx init`.
func trackerSetup(root string, args []string, stdout io.Writer) ([]step, error) {
	for _, f := range []string{"--match", "--workspace", "--forget"} {
		if hasFlag(args, f) {
			return nil, fmt.Errorf("tracker setup: %s goes with --global", f)
		}
	}
	var p *setupPlan
	var err error
	wizardOn := wizardCapable(stdout)
	if wizardOn {
		p, args, err = wizardPlan(root, args, stdout)
	} else {
		p, err = planSetup(root, args, stdout)
	}
	if err != nil || p == nil {
		return nil, err
	}
	steps, err := apply(root, p, args, stdout)
	if wizardOn {
		err = withWritten(err, steps)
	}
	return steps, err
}

// withWritten adds to a failed apply what it had written by then: only cancel
// and a signal, which end the questions, leave the repository untouched.
func withWritten(err error, steps []step) error {
	if err == nil {
		return nil
	}
	var done []string
	for _, s := range steps {
		if s.action == "created" || s.action == "updated" {
			done = append(done, s.action+" "+s.what)
		}
	}
	if len(done) == 0 {
		return err
	}
	return fmt.Errorf("%w (already written: %s)", err, strings.Join(done, "; "))
}

// sourceFlags reads the flags that name a credential source into p.bind and
// refuses the combinations that cannot be.
func sourceFlags(p *setupPlan, args []string) (googleOn, oidcOn, loginOn bool, err error) {
	fail := func(format string, a ...any) (bool, bool, bool, error) {
		return false, false, false, fmt.Errorf("tracker setup: "+format, a...)
	}
	p.bind = kit.Binding{TokenEnv: flagValue(args, "--token-env"), EmailEnv: flagValue(args, "--email-env"), TokenCommand: flagValue(args, "--token-command"), TokenKeychain: flagValue(args, "--token-keychain")}
	googleOn = hasFlag(args, "--login-google-iap")
	if !googleOn && hasFlag(args, "--oauth-client-command") {
		return fail("--oauth-client-command is part of --login-google-iap; add that flag")
	}
	if googleOn {
		// One call writes the Google login (login.yaml) and the keyless host
		// (credentials.yaml); it replaces the flags that pick another source.
		if err := checkGoogleIAPFlags(args, p.backend); err != nil {
			return false, false, false, err
		}
		p.bind.Keyless = true
	}
	if p.bind.TokenKeychain != "" {
		// The key lives in the OS keychain (stored with `tracker secret set`),
		// never in a flag, and is the only key source of the binding.
		if !validSecretName(p.bind.TokenKeychain) {
			return fail("--token-keychain %q is not a name (letters, digits, . _ -)", p.bind.TokenKeychain)
		}
		if p.bind.TokenEnv != "" || p.bind.TokenCommand != "" || hasFlag(args, "--keyless") || flagValue(args, "--oidc-helper") != "" || flagValue(args, "--login-issuer") != "" {
			return fail("--token-keychain cannot be combined with --token-env, --token-command, --keyless, --oidc-helper or --login-issuer")
		}
	}
	// oidcOn means a short-lived-token binding (oidc.yaml helper or login.yaml
	// login) instead of a static credential; loginOn narrows it to login.yaml.
	loginOn = flagValue(args, "--login-issuer") != ""
	oidcOn = flagValue(args, "--oidc-helper") != "" || loginOn
	if hasFlag(args, "--login-as") && !loginOn {
		return fail("--login-as needs --login-issuer (it says where the signed-in token goes)")
	}
	for _, f := range []string{"--login-exchange-audience", "--login-exchange-resource"} {
		if hasFlag(args, f) && !loginOn {
			return fail("%s needs --login-issuer (the exchange belongs to a login host)", f)
		}
	}
	if loginOn && flagValue(args, "--oidc-helper") != "" {
		return fail("choose --oidc-helper or --login-issuer, not both")
	}
	if oidcOn && (p.bind.TokenEnv != "" || p.bind.TokenCommand != "") {
		return fail("choose --oidc-helper, --login-issuer or --token-env/--token-command, not several")
	}
	if hasFlag(args, "--keyless") {
		// A keyless host sends a gateway identity alone, so it takes no key flag
		// and is not an oidc or login binding itself: a login host is set up in
		// a separate call with --login-as gateway.
		switch {
		case p.backend != "kaneo":
			return fail("--keyless is supported for kaneo only")
		case oidcOn:
			return fail("--keyless cannot be combined with --oidc-helper or --login-issuer; run the login or oidc setup in a separate call (--login-as gateway)")
		case p.bind.TokenEnv != "" || p.bind.TokenCommand != "" || p.bind.EmailEnv != "":
			return fail("--keyless cannot be combined with --token-env, --token-command or --email-env")
		}
		p.bind.Keyless = true
	}
	for _, f := range []string{"--login-client-secret", "--client-secret", "--login-refresh-token", "--login-token"} {
		if hasFlag(args, f) {
			return fail("%s is refused: qrtx never stores a secret or token in a file; name an environment variable with --login-client-secret-env", f)
		}
	}
	return googleOn, oidcOn, loginOn, nil
}

// planSetup parses the setup flags and, when the backend changes, decides
// how to migrate (asking on a terminal). It writes nothing.
func planSetup(root string, args []string, stdout io.Writer) (*setupPlan, error) {
	pos := positionals(args)
	p := &setupPlan{root: root}
	if len(pos) > 0 {
		p.backend = pos[0]
	}
	if activeWizard != nil {
		activeWizard.backend = p.backend
	}
	googleOn, oidcOn, loginOn, err := sourceFlags(p, args)
	if err != nil {
		return nil, err
	}
	timeout := 0
	switch p.backend {
	case "github":
		repo, err := need(args, "--repo", "GitHub repository (owner/name)", stdout)
		if err != nil {
			return nil, err
		}
		p.cfg = map[string]any{"repo": repo}
		api := flagValue(args, "--api-url")
		if api != "" {
			p.cfg["api_url"] = api
		} else {
			api = "https://api.github.com"
		}
		if p.host, err = hostOf(api); err != nil {
			return nil, err
		}
		p.scope = repo
		if p.bind.TokenEnv == "" && p.bind.TokenCommand == "" && p.bind.TokenKeychain == "" && !oidcOn {
			v, err := need(args, "--token-command", "Command that prints a GitHub token (for example: gh auth token)", stdout)
			if err != nil {
				return nil, fmt.Errorf("missing --token-env or --token-command")
			}
			p.bind.TokenCommand = v
		}
	case "jira":
		site, err := need(args, "--url", "Jira site URL (https://<site>.atlassian.net)", stdout)
		if err != nil {
			return nil, err
		}
		project, err := need(args, "--project", "Jira project key", stdout)
		if err != nil {
			return nil, err
		}
		p.cfg = map[string]any{"url": site, "project": project}
		if it := flagValue(args, "--issue-type"); it != "" {
			p.cfg["issue_type"] = it
		}
		if p.host, err = hostOf(site); err != nil {
			return nil, err
		}
		p.scope = project
		if p.bind.EmailEnv == "" {
			if p.bind.EmailEnv, err = need(args, "--email-env", "Environment variable holding your Atlassian email", stdout); err != nil {
				return nil, err
			}
		}
		if p.bind.TokenEnv == "" && p.bind.TokenCommand == "" && p.bind.TokenKeychain == "" && !oidcOn {
			if p.bind.TokenEnv, err = need(args, "--token-env", "Environment variable holding your Atlassian API token", stdout); err != nil {
				return nil, fmt.Errorf("missing --token-env or --token-command")
			}
		}
	case "planka":
		site, err := need(args, "--url", "Planka URL (for example http://localhost:3000)", stdout)
		if err != nil {
			return nil, err
		}
		board := flagValue(args, "--board")
		if board == "" && isTerminal() {
			// List the boards the key can see and let the user pick one; any
			// failure leaves board empty and falls through to the typed
			// prompt below. The host is needed first, to bind the key.
			if p.host, err = hostOf(site); err != nil {
				return nil, err
			}
			if board, err = pickFromSource(plankaSource, p, args, stdout, site); err != nil {
				return nil, err
			}
		}
		if board == "" {
			if board, err = need(args, "--board", "Planka board id (the number in the board's URL)", stdout); err != nil {
				return nil, err
			}
		}
		if strings.Trim(board, "0123456789") != "" {
			return nil, fmt.Errorf("--board %q must be a Planka board id (digits)", board)
		}
		p.cfg = map[string]any{"url": site, "board": board}
		if p.host, err = hostOf(site); err != nil {
			return nil, err
		}
		p.scope = board
		if p.bind.TokenEnv == "" && p.bind.TokenCommand == "" && p.bind.TokenKeychain == "" && !oidcOn {
			if p.bind.TokenEnv, err = need(args, "--token-env", "Environment variable holding your Planka API key", stdout); err != nil {
				return nil, fmt.Errorf("missing --token-env or --token-command")
			}
		}
	case "kaneo":
		site, err := need(args, "--url", "Kaneo URL (for example http://localhost:5173)", stdout)
		if err != nil {
			return nil, err
		}
		if p.host, err = hostOf(site); err != nil {
			return nil, err
		}
		project := flagValue(args, "--project")
		if project == "" && isTerminal() {
			// List the projects the key can see and let the user pick one;
			// any failure leaves project empty and falls through to the
			// typed prompt below.
			if project, err = pickKaneoProject(p, args, stdout, site); err != nil {
				return nil, err
			}
		}
		if project == "" {
			if project, err = need(args, "--project", "Kaneo project id (in the project's URL)", stdout); err != nil {
				return nil, err
			}
		}
		p.cfg = map[string]any{"url": site, "project": project}
		p.scope = project
		if p.bind.TokenEnv == "" && p.bind.TokenCommand == "" && p.bind.TokenKeychain == "" && !oidcOn && !p.bind.Keyless {
			if p.bind.TokenEnv, err = need(args, "--token-env", "Environment variable holding your Kaneo API key", stdout); err != nil {
				return nil, fmt.Errorf("missing --token-env or --token-command")
			}
		}
		if timeout, err = kaneoKept(root, p.cfg); err != nil {
			return nil, err
		}
	case "":
		return nil, fmt.Errorf("tracker setup: name a backend (file, github, jira, planka, kaneo, or any plugin with --config key=value)")
	case "file":
		p.noBind = true
	default:
		if !qrtx.ValidBackendName(p.backend) {
			return nil, fmt.Errorf("tracker setup: %q is not a backend name (lowercase letters, digits and dashes)", p.backend)
		}
		cfg, err := configFlags(args)
		if err != nil {
			return nil, err
		}
		p.cfg, p.noBind = cfg, true
	}
	p.bind.Scopes = []string{p.scope}
	if googleOn {
		lb, err := googleIAPFromFlags(args, p.scope, p.host, stdout)
		if err != nil {
			return nil, err
		}
		p.login, p.googleIAP = &lb, true
	}
	if oidcOn {
		if p.noBind {
			return nil, fmt.Errorf("tracker setup: --oidc-helper needs a backend that binds a host (github, jira, planka or kaneo)")
		}
		switch {
		case p.login != nil: // built early for the project list, with a placeholder scope
			p.login.Scopes = []string{p.scope}
		case p.oidc != nil:
			p.oidc.Scopes = []string{p.scope}
		case loginOn:
			lb, err := loginFromFlags(args, p.scope, stdout)
			if err != nil {
				return nil, err
			}
			p.login = &lb
		default:
			b, err := oidcFromFlags(args, p.scope, stdout)
			if err != nil {
				return nil, err
			}
			p.oidc = &b
		}
	}
	have, err := qrtx.LoadRepoConfig(root)
	if err != nil {
		return nil, err
	}
	// A rerun keeps the repository's mirror setting.
	p.migrate.Next = qrtx.TrackerConfig{Backend: p.backend, Config: p.cfg, Timeout: timeout, Mirror: have.Tracker.Mirror}
	rep, err := qrtx.DetectSwitch(root, p.migrate.Next)
	if err != nil {
		return nil, err
	}
	p.rep = rep
	p.migrate.Next = rep.Carry(p.migrate.Next)
	if rep.Unreachable != nil && !rep.Switch {
		fmt.Fprintf(stdout, "warning: the current backend %s could not be read (%v); nothing local refers to it, so its issues are left there\n", rep.FromBackend(), rep.Unreachable)
	}
	if rep.Host {
		fmt.Fprintln(stdout, "note: a host program provides this repository's tracker; switch migration is skipped")
		return p, nil
	}
	if !rep.Switch {
		return p, nil
	}
	return p, decideMigration(p, args, stdout)
}

// decideMigration reads --migrate/--migrate-scope or asks on a terminal.
func decideMigration(p *setupPlan, args []string, stdout io.Writer) error {
	rep, from := p.rep, p.rep.FromPlace()
	if rep.ScopeErr != nil {
		fmt.Fprintf(stdout, "warning: could not tell whether this is the same %s place (%v), so it is treated as a move\n", rep.To, rep.ScopeErr)
	}
	// A move that no mode can make is refused before anything is asked.
	if err := rep.Refuse(p.root); err != nil {
		return err
	}
	if rep.Unreachable != nil {
		fmt.Fprintf(stdout, "warning: the current backend %s could not be read (%v); its issues can be kept or left, not copied\n", from, rep.Unreachable)
	} else if rep.Auth == nil {
		fmt.Fprintf(stdout, "%d issues (%d open) and %d queued writes in %s\n", rep.Total, rep.Open, rep.Queued, from)
	}
	mode := strings.ToLower(strings.TrimSpace(flagValue(args, "--migrate")))
	if rep.Auth != nil && mode != qrtx.MigrateKeep && mode != qrtx.MigrateNone {
		return fmt.Errorf("tracker setup: %s refused its credentials (%v); fix its binding in credentials.yaml, or pass --migrate keep|none", from, rep.Auth)
	}
	if rep.Resume != "" {
		fmt.Fprintf(stdout, "an unfinished copy from %s to %s exists\n", from, rep.ToPlace())
	}
	if mode == "" {
		if !isTerminal() {
			return fmt.Errorf("tracker setup: switching from %s to %s would leave %d issues and %d queued writes behind; pass --migrate copy|keep|none (and --migrate-scope open|all for copy)%s", from, rep.ToPlace(), rep.Total, rep.Queued, scopeNote(rep))
		}
		if w := activeWizard; w != nil {
			var err error
			if mode, err = w.migration(p.backend, rep); err != nil {
				return err
			}
		} else if rep.Resume != "" && rep.Unreachable == nil {
			if a := strings.ToLower(ask(stdout, "Resume that copy? [Y/n] ")); a == "" || strings.HasPrefix(a, "y") {
				mode = qrtx.MigrateCopy
			}
		}
		for mode == "" {
			choices := "copy, keep or none"
			if rep.Unreachable != nil {
				choices = "keep or none"
			}
			a := strings.ToLower(ask(stdout, "Move the issues ("+choices+")? "))
			if a == qrtx.MigrateKeep || a == qrtx.MigrateNone || (a == qrtx.MigrateCopy && rep.Unreachable == nil) {
				mode = a
			} else if a == "" && promptEOF() {
				return fmt.Errorf("tracker setup: no answer; pass --migrate copy|keep|none")
			}
		}
	}
	switch mode {
	case qrtx.MigrateCopy, qrtx.MigrateKeep, qrtx.MigrateNone:
	default:
		return fmt.Errorf("tracker setup: --migrate %q is not copy, keep or none", mode)
	}
	if mode == qrtx.MigrateCopy && rep.Unreachable != nil {
		return fmt.Errorf("tracker setup: copy needs %s, which could not be read; pass --migrate keep|none", from)
	}
	// Refuse a copy here, before anything is written (credentials, plans).
	if mode == qrtx.MigrateCopy && rep.Queued > 0 {
		return fmt.Errorf("tracker setup: %d queued writes for %s must be sent or dropped before a copy; see %s tracker outbox", rep.Queued, from, qrtx.CLIName)
	}
	if mode == qrtx.MigrateCopy && rep.To != "file" {
		if _, err := qrtx.FindPlugin(rep.To); err != nil {
			return fmt.Errorf("tracker setup: copying needs the %s plugin: %v", rep.To, err)
		}
	}
	p.migrate.Mode = mode
	p.migrate.Resume = mode == qrtx.MigrateCopy && rep.Resume != ""
	if mode == qrtx.MigrateCopy {
		scope := strings.ToLower(strings.TrimSpace(flagValue(args, "--migrate-scope")))
		if w := activeWizard; scope == "" && w != nil && !p.migrate.Resume {
			var err error
			scope, err = w.choose("migrate/"+p.backend+"/scope", "Copy which issues?", qrtx.MigrateScopeOpen, []row{
				{label: fmt.Sprintf("open only (%d)", rep.Open), value: qrtx.MigrateScopeOpen},
				{label: fmt.Sprintf("all (%d)", rep.Total), value: qrtx.MigrateScopeAll},
			})
			if err != nil {
				return err
			}
		} else if scope == "" && isTerminal() && !p.migrate.Resume {
			scope = strings.ToLower(ask(stdout, fmt.Sprintf("Copy open only (%d) or all (%d)? [open] ", rep.Open, rep.Total)))
		}
		switch scope {
		case "", qrtx.MigrateScopeOpen:
			scope = qrtx.MigrateScopeOpen
		case qrtx.MigrateScopeAll:
		default:
			return fmt.Errorf("tracker setup: --migrate-scope %q is not open or all", scope)
		}
		p.migrate.Scope = scope
	}
	return nil
}

// scopeNote repeats why a place could not be read, for a refusal that stands
// alone.
func scopeNote(rep qrtx.SwitchReport) string {
	if rep.ScopeErr == nil {
		return ""
	}
	return fmt.Sprintf("; the place could not be read: %v", rep.ScopeErr)
}

// kaneoTimeout is the plugin timeout, in seconds, setup writes for Kaneo: long
// enough for the plugin to wait out Kaneo's one-minute rate limit window.
const kaneoTimeout = 90

// kaneoKept returns the timeout to write for Kaneo, keeping one the current
// Kaneo block sets. When that block names the same url and project, its
// hand-written columns are copied into cfg.
func kaneoKept(root string, cfg map[string]any) (int, error) {
	have, err := qrtx.LoadRepoConfig(root)
	if err != nil {
		return 0, err
	}
	cur := have.Tracker
	if strings.TrimSpace(cur.Backend) != "kaneo" {
		return kaneoTimeout, nil
	}
	if columns, ok := cur.Config["columns"]; ok && cur.Config["url"] == cfg["url"] && cur.Config["project"] == cfg["project"] {
		cfg["columns"] = columns
	}
	if cur.Timeout > 0 {
		return cur.Timeout, nil
	}
	return kaneoTimeout, nil
}

// configFlags reads repeated --config key=value. Values stay strings unless
// they are true, false, or a number without leading zeros.
func configFlags(args []string) (map[string]any, error) {
	cfg := map[string]any{}
	for i := 0; i < len(args)-1; i++ {
		if args[i] != "--config" {
			continue
		}
		k, v, ok := strings.Cut(args[i+1], "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("--config %q: use key=value", args[i+1])
		}
		cfg[strings.TrimSpace(k)] = configScalar(v)
	}
	if len(cfg) == 0 {
		return nil, nil
	}
	return cfg, nil
}

var plainNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func configScalar(v string) any {
	switch v {
	case "true":
		return true
	case "false":
		return false
	}
	if plainNumber.MatchString(v) {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return v
}

// applySetup performs a planned setup. Without a switch it runs as before
// this change: block, binding, plugin, check. With one it binds credentials,
// migrates (which writes the block), then checks; steps print in the same
// order either way.
func applySetup(root string, p *setupPlan, args []string, stdout io.Writer) ([]step, error) {
	switching := p.migrate.Mode != ""
	var steps []step
	blockStep := func(changed bool) step {
		return step{actionOf(changed), qrtx.RepoConfigFile + " tracker block (" + p.backend + ")"}
	}
	if !switching {
		changed, err := qrtx.SetTrackerConfig(root, p.migrate.Next)
		if err != nil {
			return steps, err
		}
		steps = append(steps, blockStep(changed))
	}
	var bindSteps []step
	if !p.noBind {
		st, declined, err := p.binder()(p, args, stdout)
		if err != nil {
			if switching {
				printSteps(stdout, steps)
			}
			return steps, err
		}
		bindSteps = st
		if declined {
			if switching && p.migrate.Mode == qrtx.MigrateCopy {
				return steps, fmt.Errorf("tracker setup: copying to %s needs its credentials binding; nothing was changed", p.backend)
			}
			if switching {
				if err := runMigrate(root, p, stdout); err != nil {
					return append(steps, bindSteps...), err
				}
				steps = append(steps, blockStep(true))
			}
			steps = append(steps, bindSteps...)
			printSteps(stdout, steps)
			return steps, nil
		}
	}
	if switching {
		if err := runMigrate(root, p, stdout); err != nil {
			return append(steps, bindSteps...), err
		}
		steps = append(steps, blockStep(true))
	}
	if !switching {
		// The place can be read once its credentials are bound.
		changed, err := qrtx.SetTrackerConfig(root, p.migrate.Next)
		if err != nil {
			return append(steps, bindSteps...), err
		}
		if changed {
			steps[0] = blockStep(true)
		}
	}
	steps = append(steps, bindSteps...)

	if p.backend != "file" {
		if _, err := qrtx.FindPlugin(p.backend); err != nil {
			steps = append(steps, step{"skipped", "check: " + err.Error()})
			printSteps(stdout, steps)
			return steps, nil
		}
	}
	results, err := qrtx.CheckTracker(root, "", false)
	if err != nil {
		printSteps(stdout, steps)
		return steps, err
	}
	failed := 0
	for _, r := range results {
		mark := "pass"
		if !r.OK {
			mark, failed = "FAIL", failed+1
		}
		steps = append(steps, step{"check", mark + " " + r.Op + " " + r.Detail})
	}
	printSteps(stdout, steps)
	if failed > 0 {
		return steps, fmt.Errorf("tracker setup: %d check(s) failed", failed)
	}
	return steps, nil
}

// runMigrate performs the planned switch and prints what it did.
func runMigrate(root string, p *setupPlan, stdout io.Writer) error {
	opts := p.migrate
	opts.Out = stdout
	res, err := qrtx.Migrate(root, p.rep, opts)
	if err != nil {
		return err
	}
	from := p.rep.FromPlace()
	if res.SamePlace {
		fmt.Fprintf(stdout, "unchanged  %s is the same place as before; nothing to move\n", p.backend)
		return nil
	}
	switch opts.Mode {
	case qrtx.MigrateCopy:
		fmt.Fprintf(stdout, "migrated   copied %d issues from %s to %s (%d already copied)\n", res.Copied, from, p.backend, res.Skipped)
		for _, l := range res.DroppedLinks {
			fmt.Fprintf(stdout, "dropped    link %s\n", l)
		}
		for _, parent := range res.UnsetParents {
			fmt.Fprintf(stdout, "not set    %s\n", parent)
		}
	case qrtx.MigrateKeep:
		fmt.Fprintf(stdout, "migrated   kept %s readable (tracker.previous)\n", from)
	case qrtx.MigrateNone:
		fmt.Fprintf(stdout, "migrated   left %s behind (tracker.previous)\n", from)
		for _, is := range res.LeftBehind {
			// Within one backend the left issues are named with their old place.
			old := qrtx.IssueRef{Backend: p.rep.FromBackend(), ID: is.ID}
			if p.rep.FromBackend() == p.rep.To {
				old.Scope = p.rep.FromScope
			}
			fmt.Fprintf(os.Stderr, "warning: left behind %s %s\n", old, is.Title)
		}
	}
	for _, slug := range res.Plans {
		fmt.Fprintf(stdout, "updated    issues: refs in %s\n", slug)
	}
	return nil
}

// bindCredentials writes (or reuses) the credentials binding for p's host.
// declined is true when the user said no on a terminal.
func bindCredentials(p *setupPlan, args []string, stdout io.Writer) (steps []step, declined bool, err error) {
	path, err := kit.CredentialsPath()
	if err != nil {
		return nil, false, err
	}
	binds, err := kit.LoadBindings(path)
	if err != nil {
		return nil, false, err
	}
	if have, ok := binds[p.host]; ok && sameSources(have, p.bind) && containsFold(have.Scopes, p.scope) {
		return []step{{"unchanged", fmt.Sprintf("%s binding for %s (%s)", path, p.host, p.scope)}}, false, nil
	}
	show := fmt.Sprintf("credentials file %s will bind host %s:\n  %s\n", path, p.host, describeBinding(p.bind))
	ok, err := confirmWrite(p, args, stdout, show, "Write this binding?", "pass --yes to write the credentials binding (no terminal to ask)")
	if err != nil {
		return nil, false, err
	}
	if !ok {
		fmt.Fprintf(stdout, "not written. To bind it by hand, add under hosts: in %s:\n  %s: {%s}\n", path, p.host, describeBinding(p.bind))
		return []step{{"skipped", "credentials binding (declined)"}}, true, nil
	}
	if _, err := kit.BindHost(path, p.host, p.bind); err != nil {
		return nil, false, err
	}
	return []step{{"updated", fmt.Sprintf("%s binding for %s (%s)", path, p.host, p.scope)}}, false, nil
}

// oidcFromFlags builds the oidc.yaml binding for --oidc-helper NAME (a preset,
// so the helper is a fixed argv, never a shell string), --audience and
// --oidc-token (id or access; a preset implies id). A value that is neither
// id nor access is refused as a literal token and never echoed.
func oidcFromFlags(args []string, scope string, stdout io.Writer) (kit.OIDCBinding, error) {
	name := flagValue(args, "--oidc-helper")
	preset, ok := kit.OIDCPresets[name]
	if !ok {
		names := make([]string, 0, len(kit.OIDCPresets))
		for n := range kit.OIDCPresets {
			names = append(names, n)
		}
		sort.Strings(names)
		return kit.OIDCBinding{}, fmt.Errorf("tracker setup: unknown --oidc-helper %q (presets: %s); for another helper write the argv list in oidc.yaml", name, strings.Join(names, ", "))
	}
	aud, err := need(args, "--audience", "Audience the token is minted for", stdout)
	if err != nil {
		return kit.OIDCBinding{}, err
	}
	kind := flagValue(args, "--oidc-token")
	switch kind {
	case "":
		kind = "id"
	case "id", "access":
	default:
		return kit.OIDCBinding{}, fmt.Errorf("tracker setup: --oidc-token is id or access; literal tokens are never stored (qrtx mints them at run time)")
	}
	return kit.OIDCBinding{Mint: kit.Mint{Helper: preset(aud), Audience: aud, Token: kind}, Scopes: []string{scope}}, nil
}

// bindOIDC writes (or reuses) the oidc.yaml binding for p's host. It never
// touches credentials.yaml.
func bindOIDC(p *setupPlan, args []string, stdout io.Writer) (steps []step, declined bool, err error) {
	path, err := kit.OIDCPath()
	if err != nil {
		return nil, false, err
	}
	f, err := kit.LoadOIDC(path)
	if err != nil {
		return nil, false, err
	}
	b := *p.oidc
	if have, ok := f.Hosts[p.host]; ok && describeOIDC(have) == describeOIDC(b) {
		return []step{{"unchanged", fmt.Sprintf("%s binding for %s (%s)", path, p.host, p.scope)}}, false, nil
	}
	show := fmt.Sprintf("oidc file %s will bind host %s:\n  %s\n", path, p.host, describeOIDC(b))
	ok, err := confirmWrite(p, args, stdout, show, "Write this binding?", "pass --yes to write the oidc binding (no terminal to ask)")
	if err != nil {
		return nil, false, err
	}
	if !ok {
		fmt.Fprintf(stdout, "not written. To bind it by hand, add under hosts: in %s:\n  %s: {%s}\n", path, p.host, describeOIDC(b))
		return []step{{"skipped", "oidc binding (declined)"}}, true, nil
	}
	if _, err := kit.BindOIDC(path, p.host, b); err != nil {
		return nil, false, err
	}
	return []step{{"updated", fmt.Sprintf("%s binding for %s (%s)", path, p.host, p.scope)}}, false, nil
}

// describeOIDC is describeBinding for an oidc.yaml binding.
func describeOIDC(b kit.OIDCBinding) string {
	var parts []string
	switch {
	case len(b.Helper) > 0:
		parts = append(parts, fmt.Sprintf("helper: %q", b.Helper))
	case b.Source != "":
		parts = append(parts, "source: "+b.Source)
	}
	if b.Set() {
		parts = append(parts, "audience: "+b.Audience, "token: "+b.Token)
	}
	if b.Expect.Email != "" {
		parts = append(parts, "expect.email: "+b.Expect.Email)
	}
	if b.Expect.Sub != "" {
		parts = append(parts, "expect.sub: "+b.Expect.Sub)
	}
	if b.Gateway != nil {
		parts = append(parts, "gateway audience: "+b.Gateway.Audience)
		if b.Gateway.Cache != "" {
			parts = append(parts, "gateway cache: "+b.Gateway.Cache)
		}
	}
	parts = append(parts, "scopes: ["+strings.Join(b.Scopes, ", ")+"]")
	return strings.Join(parts, ", ")
}

func actionOf(changed bool) string {
	if changed {
		return "updated"
	}
	return "unchanged"
}

func sameSources(a, b kit.Binding) bool {
	return a.TokenEnv == b.TokenEnv && a.EmailEnv == b.EmailEnv && a.TokenCommand == b.TokenCommand && a.TokenKeychain == b.TokenKeychain && a.Keyless == b.Keyless
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if v == "*" || strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

func describeBinding(b kit.Binding) string {
	var parts []string
	if b.TokenEnv != "" {
		parts = append(parts, "token_env: "+b.TokenEnv)
	}
	if b.EmailEnv != "" {
		parts = append(parts, "email_env: "+b.EmailEnv)
	}
	if b.TokenCommand != "" {
		parts = append(parts, fmt.Sprintf("token_command: %q", b.TokenCommand))
	}
	if b.TokenKeychain != "" {
		parts = append(parts, "token_keychain: "+b.TokenKeychain)
	}
	if b.Keyless {
		parts = append(parts, "keyless: true")
	}
	parts = append(parts, "scopes: ["+strings.Join(b.Scopes, ", ")+"]")
	return strings.Join(parts, ", ")
}

func inGit(root string) bool {
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir = root
	return cmd.Run() == nil
}

// runInit sets up a repository or folder: skills, constitution, the
// issues.jsonl merge driver and, with --tracker, the tracker.
func runInit(args []string, stdout, stderr io.Writer) (err error) {
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	if isGlobalSkillsRoot(root) {
		return fmt.Errorf("init: %s is %s; run it in a project, or run: %s install for the global skills", root, notProject, qrtx.CLIName)
	}
	// Every --set is checked first, so a bad one leaves the folder untouched.
	args, sets, err := setFlags(args)
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}
	for _, s := range sets {
		if err := qrtx.CheckConfigValue(root, s[0], s[1]); err != nil {
			return fmt.Errorf("init: %w", err)
		}
	}
	// A tracker switch is decided before anything is written, so a refusal
	// (no terminal, no --migrate) leaves the folder untouched.
	var plan *setupPlan
	backend := flagValue(args, "--tracker")
	setupArgs := append([]string{backend}, args...)
	// On a capable terminal the wizard asks everything here, before any write.
	wizardOn := wizardCapable(stdout)
	// The wizard's yes to Orca, acted on after init's own work.
	var orcaCLI, orcaMain string
	if wizardOn {
		got, err := wizardInit(root, args, sets, stdout)
		if err != nil {
			return err
		}
		plan, setupArgs, sets = got.setup, got.setupArgs, got.options
		orcaCLI, orcaMain = got.orcaCLI, got.orcaMain
	} else if backend != "" {
		if plan, err = planSetup(root, setupArgs, stdout); err != nil {
			return err
		}
	}
	var steps []step
	if wizardOn {
		defer func() { err = withWritten(err, steps) }()
	}
	if !hasFlag(args, "--no-skills") {
		res, err := skills.InstallKeep(filepath.Join(root, ".claude", "skills"))
		if err != nil {
			return err
		}
		for _, r := range res {
			what := "skill " + r.Name
			if r.Action == "skipped" {
				what += " (local edits; use " + qrtx.CLIName + " skills install --force)"
			}
			steps = append(steps, step{r.Action, what})
		}
		if err := skills.RecordStamp(filepath.Join(root, ".claude", "skills"), qrtx.CurrentVersion()); err != nil {
			return err
		}
		rememberProject(root, stdout)
	}
	if !hasFlag(args, "--no-constitution") {
		files, err := qrtx.ConstitutionFiles(root)
		if err != nil {
			return err
		}
		if len(files) > 0 {
			steps = append(steps, step{"unchanged", "constitution (" + strings.Join(files, ", ") + ")"})
		} else {
			path, err := qrtx.InitConstitution(root, false)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			steps = append(steps, step{"created", "constitution " + filepath.ToSlash(rel)})
		}
	}
	driverWarn := ""
	if inGit(root) {
		action, _, warn, err := registerMergeDriver(root)
		if err != nil {
			return err
		}
		steps = append(steps, step{action, "issues.jsonl merge driver"})
		driverWarn = warn
	} else {
		steps = append(steps, step{"skipped", "issues.jsonl merge driver (not a git repository)"})
	}
	printSteps(stdout, steps)
	if driverWarn != "" {
		fmt.Fprintf(stdout, "warning: %s\n", driverWarn)
	}
	if plan != nil {
		applied, err := apply(root, plan, setupArgs, stdout)
		steps = append(steps, applied...)
		if err != nil {
			if len(sets) > 0 {
				if wizardOn {
					return fmt.Errorf("%w (no option was written)", err)
				}
				return fmt.Errorf("%w (no --set value was written)", err)
			}
			return err
		}
	}
	if wizardOn {
		if err := writeOptions(root, sets, stdout); err != nil {
			return err
		}
		if orcaMain != "" {
			addToOrca(orcaCLI, orcaMain, stdout)
		}
		return nil
	}
	for _, s := range sets {
		if err := qrtx.SetConfigValue(root, s[0], s[1]); err != nil {
			return fmt.Errorf("init: %w", err)
		}
		fmt.Fprintf(stdout, "set %s: %s in %s\n", s[0], s[1], qrtx.RepoConfigFile)
	}
	if err := askConfigOptions(root, stdout); err != nil {
		return err
	}
	offerOrca(root, stdout)
	return nil
}

// writeOptions writes the wizard's options in one replacement, after the
// tracker block: applying the plan rewrites tracker.mirror.
func writeOptions(root string, options [][2]string, stdout io.Writer) error {
	if len(options) == 0 {
		return nil
	}
	edits := make([]qrtx.ConfigEdit, len(options))
	for i := range options {
		edits[i] = qrtx.ConfigEdit{Key: options[i][0], Value: &options[i][1]}
	}
	if err := qrtx.EditConfig(root, edits); err != nil {
		return fmt.Errorf("init: %w", err)
	}
	for _, o := range options {
		fmt.Fprintf(stdout, "set %s: %s in %s\n", o[0], o[1], qrtx.RepoConfigFile)
	}
	return nil
}

// stdinIsNull reports whether stdin is the null device, which passes as a
// character device and so as a terminal.
var stdinIsNull = func() bool {
	in, err := os.Stdin.Stat()
	null, nullErr := os.Stat(os.DevNull)
	return err == nil && nullErr == nil && os.SameFile(in, null)
}

// askConfigOptions asks init's questions: one per option .sdd.yaml does not
// set. Without a terminal it says where they are set instead.
func askConfigOptions(root string, stdout io.Writer) error {
	if err := qrtx.ConfigEditable(root); err != nil {
		fmt.Fprintf(stdout, "note: %v; options were not asked\n", err)
		return nil
	}
	unset, err := qrtx.UnsetConfigOptions(root)
	unset = slices.DeleteFunc(unset, func(o qrtx.ConfigOption) bool { return o.NotOnInit })
	if err != nil || len(unset) == 0 {
		return err
	}
	if !isTerminal() || stdinIsNull() {
		fmt.Fprintf(stdout, "note: %d options use their defaults; see: %s config\n", len(unset), qrtx.CLIName)
		return nil
	}
	for _, o := range unset {
		if o.Key == "tracker.mirror" && ruleStays(root, nil) {
			continue
		}
		// Never ask what could not be saved.
		if err := qrtx.ConfigWritable(root, o); err != nil {
			fmt.Fprintf(stdout, "note: %v; not asked\n", err)
			continue
		}
		question := fmt.Sprintf("%s (%s) [%s]: ", o.Question, o.Allowed, o.Default)
		for try := 0; try < 2; try++ {
			answer := ask(stdout, question)
			if promptEOF() {
				fmt.Fprintf(stdout, "\nno answer; the rest keep their defaults, see: %s config\n", qrtx.CLIName)
				return nil
			}
			if answer == "" {
				// The refresh options are written so they are asked once.
				if !o.AskOnRefresh {
					break
				}
				answer = o.Default
			}
			err := qrtx.SetConfigValue(root, o.Key, answer)
			if err == nil {
				fmt.Fprintf(stdout, "set %s: %s in %s\n", o.Key, answer, qrtx.RepoConfigFile)
				break
			}
			fmt.Fprintf(stdout, "%v\n", err)
			if try == 1 {
				fmt.Fprintf(stdout, "%s left unset\n", o.Key)
			}
		}
	}
	return nil
}
