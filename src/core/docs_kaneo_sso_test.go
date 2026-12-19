package qrtx

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// TestDocsKaneoProjectPicker checks the docs tell a reader that setup lists the
// Kaneo projects, and that the protocol names the op that feeds the list.
func TestDocsKaneoProjectPicker(t *testing.T) {
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for file, want := range map[string]string{
		"examples/kaneo/README.md": "lists the projects your key can see",
		"docs/providers.md":        "lists the projects the key can see",
		"docs/tracker-protocol.md": "list_places",
	} {
		if !strings.Contains(read(file), want) {
			t.Errorf("%s must contain %q", file, want)
		}
	}
}

// TestDocsPlankaBoardPicker checks the docs say `tracker setup planka` lists
// the boards (S1).
func TestDocsPlankaBoardPicker(t *testing.T) {
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for file, want := range map[string]string{
		"examples/planka/README.md": "lists the boards your key can see",
		"docs/providers.md":         "lists the boards the key can see",
		"docs/tracker-protocol.md":  "a Planka `url` with no `board`",
	} {
		if !strings.Contains(read(file), want) {
			t.Errorf("%s must contain %q", file, want)
		}
	}
}

// TestDocsKaneoSSO checks the Kaneo SSO guide exists, is linked from the three
// places a reader starts, says the hard parts plainly, and holds no real host,
// key or address (S19).
func TestDocsKaneoSSO(t *testing.T) {
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	guide := read("docs/kaneo-sso.md")
	for _, s := range []string{
		"**Blast radius.**", "**Audit limit.**", "**Rotation.**", "**Rollback.**",
		"## Admin: set it up once", "## Each person: no key on the machine", "## CI", "## Troubleshooting",
		"--keyless", "--key-file", "--allow-file", "--audience", "Get JWT audience code",
		"kaneo proxy:", "qrtx self-update", "qrtx plugin update", "/healthz",
	} {
		if !strings.Contains(guide, s) {
			t.Errorf("docs/kaneo-sso.md must contain %q", s)
		}
	}
	for _, file := range []string{"docs/providers.md", "examples/kaneo/README.md", "README.md"} {
		if !strings.Contains(read(file), "kaneo-sso.md") {
			t.Errorf("%s must link docs/kaneo-sso.md", file)
		}
	}

	// Only placeholders: example hosts, and example addresses.
	okHost := regexp.MustCompile(`(^|\.)example\.(com|test)$|^(localhost|127\.0\.0\.1)(:\d+)?$|^(docs\.)?cloud\.google\.com$`)
	for _, name := range []string{"docs/kaneo-sso.md", "examples/kaneo-proxy/service.yaml", "examples/kaneo-proxy/Dockerfile"} {
		doc := read(name)
		for _, m := range regexp.MustCompile(`https?://([^/\s)>"'`+"`"+`]+)`).FindAllStringSubmatch(doc, -1) {
			if !okHost.MatchString(strings.Split(m[1], ":")[0]) && !okHost.MatchString(m[1]) {
				t.Errorf("%s names a real-looking host %q", name, m[1])
			}
		}
		for _, m := range regexp.MustCompile(`[A-Za-z0-9._%+-]*@([A-Za-z0-9.-]+\.[A-Za-z]{2,})`).FindAllStringSubmatch(doc, -1) {
			// A service account address in a manifest ends in the placeholder project id.
			if m[1] != "example.com" && !strings.HasSuffix(m[1], ".iam.gserviceaccount.com") {
				t.Errorf("%s holds the address %q", name, m[0])
			}
		}
		for _, re := range []string{`ghp_[A-Za-z0-9]{20,}`, `AKIA[0-9A-Z]{12,}`, `[0-9a-f]{40,}`, `-----BEGIN [A-Z ]*PRIVATE KEY`, `ya29\.[A-Za-z0-9_-]{20,}`, `eyJ[A-Za-z0-9_-]{10,}\.`} {
			if m := regexp.MustCompile(re).FindString(doc); m != "" {
				t.Errorf("%s holds what looks like a credential: %q", name, m)
			}
		}
	}
	svc := read("examples/kaneo-proxy/service.yaml")
	if !strings.Contains(svc, "--key-file=") || regexp.MustCompile(`(?m)^\s*-\s*name:\s*\S*(KEY|TOKEN|SECRET)\S*\s*\n\s*value:`).MatchString(svc) {
		t.Error("service.yaml must mount the key as a file and set no secret as a plain value")
	}
}
