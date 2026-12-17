package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	qrtx "github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
	plankafake "github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

// plankaRig starts a fake Planka with three boards in two projects (Acme /
// Main, Beta / Billing, Beta / Reports) and a repo whose real credentials file
// is empty. It returns the fake, the ids of Billing and Reports, the repo
// root and the credentials path.
func plankaRig(t *testing.T) (fake *plankafake.Server, billing, reports, root, creds string) {
	t.Helper()
	pluginPath(t, "qrtx-tracker-planka")
	fake = plankafake.New("pk")
	t.Cleanup(fake.Close)
	beta := fake.AddProject("Beta")
	billing = fake.AddBoard(beta, "Billing", "viewer")
	reports = fake.AddBoard(beta, "Reports", "")
	root = t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds = tempCreds(t)
	t.Setenv("QRTX_OIDC", filepath.Join(filepath.Dir(creds), "oidc.yaml"))
	t.Setenv("QRTX_LOGIN", filepath.Join(filepath.Dir(creds), "login.yaml"))
	t.Setenv("PLANKA_API_KEY", "pk")
	t.Setenv("TMPDIR", t.TempDir()) // places() sees only this test's throwaway directories
	return fake, billing, reports, root, creds
}

func plankaListed(fake *plankafake.Server) bool {
	for _, r := range fake.RequestLog() {
		if strings.HasPrefix(r, "GET /api/projects") {
			return true
		}
	}
	return false
}

// S1: the boards are listed as project / board and a number picks one.
func TestSetupPlankaPickerList(t *testing.T) {
	fake, billing, _, root, creds := plankaRig(t)
	before := places(t)
	terminalIn(t, "2\n")
	out, _, err := run(t, "tracker", "setup", "planka", "--url", fake.URL, "--token-env", "PLANKA_API_KEY", "--yes")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	for _, want := range []string{"1. Acme / Main", "2. Beta / Billing", "3. Beta / Reports", "viewer", "no membership"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	cfg, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(cfg), billing) {
		t.Fatalf(".sdd.yaml lacks board %s:\n%s", billing, cfg)
	}
	raw, _ := os.ReadFile(creds)
	if !strings.Contains(string(raw), billing) || strings.Contains(string(raw), "*") {
		t.Fatalf("credentials:\n%s", raw)
	}
	if len(places(t)) != len(before) {
		t.Fatalf("throwaway directory left behind: %v", places(t))
	}
}

// S2: typed text narrows the list and a number then picks from it.
func TestSetupPlankaPickerFilter(t *testing.T) {
	fake, _, reports, root, _ := plankaRig(t)
	terminalIn(t, "REPORTS\n1\n")
	out, _, err := run(t, "tracker", "setup", "planka", "--url", fake.URL, "--token-env", "PLANKA_API_KEY", "--yes")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	if !strings.Contains(out, `1 of 3 boards match "REPORTS"`) || !strings.Contains(out, "1. Beta / Reports") {
		t.Fatalf("filter output:\n%s", out)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(cfg), reports) {
		t.Fatalf(".sdd.yaml lacks board %s:\n%s", reports, cfg)
	}
	// Matching the project name works too.
	terminalIn(t, "beta\n\n\n")
	out, _, _ = run(t, "tracker", "setup", "planka", "--url", fake.URL, "--token-env", "PLANKA_API_KEY", "--yes")
	if !strings.Contains(out, `2 of 3 boards match "beta"`) {
		t.Fatalf("project filter output:\n%s", out)
	}
}

// S9: a board whose id is not all digits is not offered.
func TestSetupPlankaPickerSkip(t *testing.T) {
	fake, _, _, _, _ := plankaRig(t)
	beta := fake.Projects[len(fake.Projects)-1]
	fake.AddBoardID(beta, "12x", "Odd one", "editor")
	terminalIn(t, "\n\n")
	out, _, _ := run(t, "tracker", "setup", "planka", "--url", fake.URL, "--token-env", "PLANKA_API_KEY", "--yes")
	if strings.Contains(out, "Odd one") || !strings.Contains(out, "3. Beta / Reports") {
		t.Fatalf("output:\n%s", out)
	}
}

// S6, S7: --board asks nothing and lists nothing; no terminal still fails
// with missing --board and lists nothing.
func TestSetupPlankaPickerFlag(t *testing.T) {
	fake, billing, _, _, _ := plankaRig(t)
	terminalIn(t, "")
	if out, _, err := run(t, "tracker", "setup", "planka", "--url", fake.URL, "--board", billing, "--token-env", "PLANKA_API_KEY", "--yes"); err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	if plankaListed(fake) {
		t.Fatalf("--board made list requests: %v", fake.RequestLog())
	}
	noTerminal(t)
	fake2 := plankafake.New("pk")
	defer fake2.Close()
	if _, _, err := run(t, "tracker", "setup", "planka", "--url", fake2.URL, "--token-env", "PLANKA_API_KEY", "--yes"); err == nil || !strings.Contains(err.Error(), "missing --board") {
		t.Fatalf("want missing --board: %v", err)
	}
	if plankaListed(fake2) {
		t.Fatalf("no terminal made list requests: %v", fake2.RequestLog())
	}
	// A bad URL with no --board still reports the missing flag first.
	if _, _, err := run(t, "tracker", "setup", "planka", "--url", "not a url", "--token-env", "PLANKA_API_KEY", "--yes"); err == nil || !strings.Contains(err.Error(), "missing --board") {
		t.Fatalf("want missing --board before the URL is checked: %v", err)
	}
}

// S8: a refused key or an empty list prints one line and asks for the id.
func TestSetupPlankaPickerFallback(t *testing.T) {
	fake, billing, _, root, _ := plankaRig(t)
	t.Setenv("PLANKA_API_KEY", "wrong")
	terminalIn(t, billing+"\n")
	out, _, _ := run(t, "tracker", "setup", "planka", "--url", fake.URL, "--token-env", "PLANKA_API_KEY", "--yes")
	if !strings.Contains(out, "could not list the boards") || !strings.Contains(out, "enter the board id instead") {
		t.Fatalf("refused key output:\n%s", out)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(cfg), billing) {
		t.Fatalf("typed id not used:\n%s", cfg)
	}

	t.Setenv("PLANKA_API_KEY", "pk")
	fake.Mu.Lock()
	fake.Boards = nil
	fake.Mu.Unlock()
	terminalIn(t, "\n")
	out, _, _ = run(t, "tracker", "setup", "planka", "--url", fake.URL, "--token-env", "PLANKA_API_KEY", "--yes")
	if !strings.Contains(out, "sees no boards") {
		t.Fatalf("empty list output:\n%s", out)
	}
}

// S3, S4: the OIDC helper lists through a throwaway binding and leaves the
// real files alone; a login nobody signed in to fails with a reason, and
// setup says to run `qrtx tracker login`.
func TestSetupPlankaPickerRoutes(t *testing.T) {
	fake, _, _, _, creds := plankaRig(t)
	site := fake.URL
	host, _ := hostOf(site)

	// The Planka plugin does not declare the bearer scheme, so core refuses an
	// OIDC binding for it with that reason; the listing fails the same way and
	// setup asks for the id.
	p := &setupPlan{host: host}
	p.oidc = &kit.OIDCBinding{Mint: kit.Mint{Helper: []string{"sh", "-c", "printf pk"}, Audience: "A", Token: "access"}}
	if got, err := listPlaces(plankaSource, p, site); err == nil || !strings.Contains(err.Error(), "bearer") {
		t.Fatalf("oidc route: %v %v", got, err)
	}
	terminalIn(t, "\n")
	out, _, _ := run(t, "tracker", "setup", "planka", "--url", site, "--oidc-helper", "gcloud-id-token", "--audience", "A", "--yes")
	if !strings.Contains(out, "could not list the boards") || !strings.Contains(out, "enter the board id instead") {
		t.Fatalf("oidc setup output:\n%s", out)
	}

	// A login nobody signed in to fails with a reason, not a panic.
	p = &setupPlan{host: host}
	p.login = &kit.LoginBinding{Issuer: "https://idp.example.test", ClientID: "c"}
	if _, err := listPlaces(plankaSource, p, site); err == nil {
		t.Fatal("an unlogged login binding listed boards")
	}
	terminalIn(t, "\n")
	out, _, _ = run(t, "tracker", "setup", "planka", "--url", site, "--login-issuer", "https://idp.example.test", "--login-client-id", "c", "--yes")
	// Signing in cannot help (the plugin has no bearer scheme), so no hint.
	if strings.Contains(out, "qrtx tracker login") || !strings.Contains(out, "enter the board id instead") {
		t.Fatalf("unlogged login output:\n%s", out)
	}

	for _, f := range []string{creds, os.Getenv("QRTX_OIDC"), os.Getenv("QRTX_LOGIN")} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s was written by the listing", f)
		}
	}
	if os.Getenv("QRTX_CREDENTIALS") != creds {
		t.Errorf("QRTX_CREDENTIALS not restored: %q", os.Getenv("QRTX_CREDENTIALS"))
	}
}

// S5: the throwaway directory is gone after a failed listing, and the file it
// held named the variable, never the value.
func TestSetupPlankaPickerTempFiles(t *testing.T) {
	fake, _, _, _, _ := plankaRig(t)
	host, _ := hostOf(fake.URL)
	t.Setenv("PLANKA_API_KEY", "pk-secret-value")
	p := &setupPlan{host: host, bind: kit.Binding{TokenEnv: "PLANKA_API_KEY"}}
	path := filepath.Join(t.TempDir(), "credentials.yaml")
	b := p.bind
	b.Scopes = []string{"*"}
	if _, err := kit.BindHost(path, host, b); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "pk-secret-value") || !strings.Contains(string(raw), "token_env: PLANKA_API_KEY") {
		t.Fatalf("file holds a value or lacks the reference:\n%s", raw)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	// The key is wrong on purpose, so the listing fails.
	if _, err := listPlaces(plankaSource, p, fake.URL); err == nil {
		t.Fatal("a wrong key listed boards")
	}
	if m := places(t); len(m) != 0 {
		t.Fatalf("throwaway directory left behind: %v", m)
	}
}

// S8: a plugin from before list_places refuses the empty board when it
// answers capabilities; setup turns that into the update hint.
func TestSetupPlankaPickerOldPlugin(t *testing.T) {
	fake, _, _, _, _ := plankaRig(t)
	bin := t.TempDir()
	stub := "#!/bin/sh\ncat >/dev/null\necho '{\"error\":{\"code\":\"invalid\",\"message\":\"tracker.config.board \\\"\\\" must be a Planka board id\"}}'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "qrtx-tracker-planka"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	host, _ := hostOf(fake.URL)
	p := &setupPlan{host: host, bind: kit.Binding{TokenEnv: "PLANKA_API_KEY"}}
	_, err := listPlaces(plankaSource, p, fake.URL)
	if err == nil || !strings.Contains(err.Error(), "qrtx plugin update") {
		t.Fatalf("want the update hint, got %v", err)
	}
}
