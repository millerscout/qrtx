package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// terminalIn makes setup believe it has a terminal that types input.
func terminalIn(t *testing.T, input string) {
	t.Helper()
	prev, prevIn := isTerminal, promptIn
	isTerminal = func() bool { return true }
	promptIn, promptReader = strings.NewReader(input), nil
	t.Cleanup(func() { isTerminal, promptIn, promptReader = prev, prevIn, nil })
}

// pickerRig starts a fake Kaneo with three projects in two workspaces and a
// repo whose real credentials file is empty.
func pickerRig(t *testing.T) (fake *kaneofake.Server, root, creds string) {
	t.Helper()
	pluginPath(t, "qrtx-tracker-kaneo")
	fake = kaneofake.New("kk")
	t.Cleanup(fake.Close)
	fake.AddProject("ws2", "Beta", "proj2", "Billing", false)
	fake.AddProject("ws2", "Beta", "proj3", "Reports", false)
	root = t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds = tempCreds(t)
	t.Setenv("QRTX_OIDC", filepath.Join(filepath.Dir(creds), "oidc.yaml"))
	t.Setenv("QRTX_LOGIN", filepath.Join(filepath.Dir(creds), "login.yaml"))
	t.Setenv("KANEO_API_KEY", "kk")
	t.Setenv("TMPDIR", t.TempDir()) // places() sees only this test's throwaway directories
	return fake, root, creds
}

func listed(fake *kaneofake.Server) bool {
	for _, r := range fake.RequestLog() {
		if strings.HasPrefix(r, "GET /api/workspace") || strings.HasPrefix(r, "GET /api/project?") {
			return true
		}
	}
	return false
}

func places(t *testing.T) []string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(os.TempDir(), "qrtx-places-*"))
	return m
}

// S1: the projects are listed as workspace / project and a number picks one.
func TestSetupPickerList(t *testing.T) {
	fake, root, creds := pickerRig(t)
	fake.ProjectID = "proj1"
	before := places(t)
	terminalIn(t, "1\n")
	out, _, err := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--token-env", "KANEO_API_KEY", "--yes")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	for _, want := range []string{"1. Acme / fake", "2. Beta / Billing", "3. Beta / Reports"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	cfg, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(cfg), "project: proj1") {
		t.Fatalf(".sdd.yaml:\n%s", cfg)
	}
	raw, _ := os.ReadFile(creds)
	if !strings.Contains(string(raw), "proj1") || strings.Contains(string(raw), `"*"`) || strings.Contains(string(raw), "- '*'") || strings.Contains(string(raw), "- \"*\"") {
		t.Fatalf("credentials:\n%s", raw)
	}
	if len(places(t)) != len(before) {
		t.Fatalf("throwaway directory left behind: %v", places(t))
	}
}

// S2: typed text narrows the list and a number then picks from it.
func TestSetupPickerFilter(t *testing.T) {
	fake, root, _ := pickerRig(t)
	fake.ProjectID = "proj2"
	terminalIn(t, "BILL\n1\n")
	out, _, err := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--token-env", "KANEO_API_KEY", "--yes")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	if !strings.Contains(out, `1 of 3 projects match "BILL"`) || !strings.Contains(out, "1. Beta / Billing") {
		t.Fatalf("filter output:\n%s", out)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(cfg), "project: proj2") {
		t.Fatalf(".sdd.yaml:\n%s", cfg)
	}
}

// S4: only a page is shown, with a count of the rest.
func TestSetupPickerPage(t *testing.T) {
	fake, _, _ := pickerRig(t)
	for i := 0; i < 24; i++ {
		fake.AddProject("ws2", "Beta", fmt.Sprintf("extra%02d", i), fmt.Sprintf("Extra %02d", i), false)
	}
	terminalIn(t, "\n\n")
	out, _, _ := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--token-env", "KANEO_API_KEY", "--yes")
	if !strings.Contains(out, "+7 more, type to narrow") || strings.Contains(out, "21. ") {
		t.Fatalf("page output:\n%s", out)
	}
}

// S3: no match says so; an empty line ends the picker and the id is asked.
func TestSetupPickerEmpty(t *testing.T) {
	fake, _, creds := pickerRig(t)
	terminalIn(t, "zzz\n\n\n")
	out, _, err := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--token-env", "KANEO_API_KEY", "--yes")
	if err == nil || !strings.Contains(err.Error(), "--project") {
		t.Fatalf("want missing --project: %v\n%s", err, out)
	}
	if !strings.Contains(out, `no project matches "zzz"`) || !strings.Contains(out, "Kaneo project id") {
		t.Fatalf("output:\n%s", out)
	}
	if _, err := os.Stat(creds); err == nil {
		t.Fatal("an abandoned setup wrote credentials")
	}
}

// S7, S8: --project asks nothing and lists nothing; no terminal still fails
// with missing --project and lists nothing.
func TestSetupPickerFlag(t *testing.T) {
	fake, _, _ := pickerRig(t)
	terminalIn(t, "")
	if out, _, err := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--project", fake.ProjectID, "--token-env", "KANEO_API_KEY", "--yes"); err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	if listed(fake) {
		t.Fatalf("--project made list requests: %v", fake.RequestLog())
	}
	noTerminal(t)
	fake2 := kaneofake.New("kk")
	defer fake2.Close()
	if _, _, err := run(t, "tracker", "setup", "kaneo", "--url", fake2.URL, "--token-env", "KANEO_API_KEY", "--yes"); err == nil || !strings.Contains(err.Error(), "missing --project") {
		t.Fatalf("want missing --project: %v", err)
	}
	if listed(fake2) {
		t.Fatalf("no terminal made list requests: %v", fake2.RequestLog())
	}
}

// S9: a refused key or an empty list prints one line and asks for the id.
func TestSetupPickerFallback(t *testing.T) {
	fake, root, _ := pickerRig(t)
	t.Setenv("KANEO_API_KEY", "wrong")
	terminalIn(t, fake.ProjectID+"\n")
	out, _, _ := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--token-env", "KANEO_API_KEY", "--yes")
	if !strings.Contains(out, "could not list the projects") || !strings.Contains(out, "enter the project id instead") {
		t.Fatalf("refused key output:\n%s", out)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(cfg), "project: "+fake.ProjectID) {
		t.Fatalf("typed id not used:\n%s", cfg)
	}

	t.Setenv("KANEO_API_KEY", "kk")
	fake.Mu.Lock()
	fake.Projects = nil
	fake.Mu.Unlock()
	terminalIn(t, "\n")
	out, _, _ = run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--token-env", "KANEO_API_KEY", "--yes")
	if !strings.Contains(out, "sees no projects") {
		t.Fatalf("empty list output:\n%s", out)
	}
}

// S5, S6, S12: the OIDC, login and keyless routes list through a throwaway
// binding and leave the real files alone.
func TestSetupPickerRoutes(t *testing.T) {
	fake, _, creds := pickerRig(t)
	site := fake.URL
	host, _ := hostOf(site)
	plan := func() *setupPlan { return &setupPlan{host: host} }

	// An OIDC helper that prints the key.
	p := plan()
	p.oidc = &kit.OIDCBinding{Mint: kit.Mint{Helper: []string{"sh", "-c", "printf kk"}, Audience: "A", Token: "access"}}
	got, err := listKaneoPlaces(p, site)
	if err != nil || len(got) != 3 {
		t.Fatalf("oidc route: %v %v", got, err)
	}

	// A login nobody signed in to fails with a reason, not a panic.
	p = plan()
	p.login = &kit.LoginBinding{Issuer: "https://idp.example.test", ClientID: "c"}
	if _, err := listKaneoPlaces(p, site); err == nil {
		t.Fatal("an unlogged login binding listed projects")
	}

	// Keyless with no gateway sends no key, so the fake refuses it.
	p = plan()
	p.bind = kit.Binding{Keyless: true}
	if _, err := listKaneoPlaces(p, site); err == nil {
		t.Fatal("keyless without a gateway listed projects")
	}

	// Keyless behind a gateway: the proxy adds the key once it sees the
	// gateway identity. The gateway slot is in the real oidc.yaml, which the
	// listing reads and does not write.
	proxy := httptest.NewServer(&httputil.ReverseProxy{Director: func(r *http.Request) {
		u, _ := url.Parse(fake.URL)
		r.URL.Scheme, r.URL.Host, r.Host = u.Scheme, u.Host, u.Host
		if r.Header.Get("Proxy-Authorization") != "" {
			r.Header.Set("Authorization", "Bearer kk")
		}
	}})
	defer proxy.Close()
	proxyHost, _ := hostOf(proxy.URL)
	oidcPath := os.Getenv("QRTX_OIDC")
	if _, err := kit.BindOIDC(oidcPath, proxyHost, kit.OIDCBinding{Gateway: &kit.Mint{Helper: []string{"sh", "-c", "printf gw"}, Audience: "G", Token: "access"}, Scopes: []string{"proj1"}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(oidcPath)
	p = &setupPlan{host: proxyHost, bind: kit.Binding{Keyless: true}}
	if got, err := listKaneoPlaces(p, proxy.URL); err != nil || len(got) != 3 {
		t.Fatalf("keyless behind a gateway: %v %v", got, err)
	}
	if after, _ := os.ReadFile(oidcPath); string(after) != string(before) {
		t.Fatalf("the listing changed oidc.yaml:\n%s\n--\n%s", before, after)
	}
	_ = os.Remove(oidcPath)

	for _, f := range []string{creds, os.Getenv("QRTX_OIDC"), os.Getenv("QRTX_LOGIN")} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s was written by the listing", f)
		}
	}
	if os.Getenv("QRTX_CREDENTIALS") != creds {
		t.Errorf("QRTX_CREDENTIALS not restored: %q", os.Getenv("QRTX_CREDENTIALS"))
	}
}

// S12: the throwaway files hold references, never a value, and mode 0600.
func TestSetupPickerTempFiles(t *testing.T) {
	fake, _, _ := pickerRig(t)
	host, _ := hostOf(fake.URL)
	t.Setenv("KANEO_API_KEY", "kk-secret-value")
	p := &setupPlan{host: host, bind: kit.Binding{TokenEnv: "KANEO_API_KEY"}}
	// The key is wrong on purpose, so the listing fails. The directory is gone
	// by then, so build the same file listKaneoPlaces writes and inspect it.
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.yaml")
	b := p.bind
	b.Scopes = []string{"*"}
	if _, err := kit.BindHost(path, host, b); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "kk-secret-value") || !strings.Contains(string(raw), "token_env: KANEO_API_KEY") {
		t.Fatalf("file holds a value or lacks the reference:\n%s", raw)
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	if _, err := listKaneoPlaces(p, fake.URL); err == nil {
		t.Fatal("a wrong key listed projects")
	}
	if m := places(t); len(m) != 0 {
		t.Fatalf("throwaway directory left behind: %v", m)
	}
}

// S10: no command but `tracker setup` sends list_places.
func TestListPlacesNotSent(t *testing.T) {
	fake, _, _ := pickerRig(t)
	noTerminal(t)
	if out, _, err := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--project", fake.ProjectID, "--token-env", "KANEO_API_KEY", "--yes"); err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	for _, args := range [][]string{{"tracker", "list"}, {"tracker", "check"}} {
		if out, errOut, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, out, errOut)
		}
	}
	if listed(fake) {
		t.Fatalf("a command other than setup sent list_places: %v", fake.RequestLog())
	}
}

// S9: a plugin from before list_places refuses the empty project when it
// answers capabilities; setup turns that into the update hint.
func TestSetupPickerOldPlugin(t *testing.T) {
	fake, _, _ := pickerRig(t)
	bin := t.TempDir()
	stub := "#!/bin/sh\ncat >/dev/null\necho '{\"error\":{\"code\":\"invalid\",\"message\":\"tracker.config.project \\\"\\\" must be a Kaneo project id\"}}'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "qrtx-tracker-kaneo"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	host, _ := hostOf(fake.URL)
	p := &setupPlan{host: host, bind: kit.Binding{TokenEnv: "KANEO_API_KEY"}}
	_, err := listKaneoPlaces(p, fake.URL)
	if err == nil || !strings.Contains(err.Error(), "qrtx plugin update") {
		t.Fatalf("want the update hint, got %v", err)
	}
}
