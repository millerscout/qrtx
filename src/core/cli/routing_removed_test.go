package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

// S1: the route commands are gone and a call writes nothing to the store.
func TestRouteCommandsAreGone(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	store := filepath.Join(t.TempDir(), "store")
	t.Setenv(telemetry.EnvDir, store)
	for _, args := range [][]string{
		{"change", "route", "--change", "demo"},
		// S6: the call an older sdd-apply makes gets the unknown-subcommand
		// error that its own text treats as "an older qrtx".
		{"change", "route", "--change", "tally", "--json"},
		{"change", "route-log", "--change", "demo", "--attempt", "1", "--result", "pass"},
	} {
		_, _, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), "unknown change subcommand: "+args[1]) {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if exists(store) {
		t.Fatalf("a call created the store: %s", store)
	}
}

// S2, S3: a leftover routing block and tier attributes change nothing for the
// commands that read the change.
func TestLeftoverRoutingIsIgnored(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv(telemetry.EnvDir, filepath.Join(t.TempDir(), "store"))
	manifest := filepath.Join(root, "sdd", "changes", "demo", "change.sdd.md")
	body := func(attr string) string {
		return "```change\nname: demo\nstatus: planning\npackages: []\n```\n\n## Tasks\n\n### Phase one\n{: id=\"phase-01\" status=\"accepted\" file=\"phases/01.md\"" + attr + "}\n"
	}
	if err := os.MkdirAll(filepath.Join(filepath.Dir(manifest), "phases"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(filepath.Dir(manifest), "phases", "01.md"), "- [ ] 1.1 Add a flag.\n")
	observe := func() []string {
		t.Helper()
		var seen []string
		for _, args := range [][]string{{"change", "status", "--change", "demo"}, {"change", "verify", "--change", "demo"}} {
			out, errOut, err := run(t, args...)
			seen = append(seen, out+"|"+errOut+"|"+errString(err))
		}
		return seen
	}
	write(t, manifest, body(""))
	base := observe()
	if !strings.Contains(base[0], `"slug":"demo"`) && !strings.Contains(base[0], `"slug": "demo"`) || strings.HasSuffix(base[0], "|") == false && strings.Contains(base[0], "|unknown") {
		t.Fatalf("status does not work, so the comparison proves nothing: %s", base[0])
	}
	for name, config := range map[string]string{
		"valid":      "routing:\n  enabled: true\n  models:\n    standard: sonnet\n    strong: opus\n",
		"empty":      "routing:\n",
		"scalar":     "routing: 5\n",
		"bad models": "routing:\n  models:\n    light: haiku\n    standard: \"\"\n",
	} {
		for _, attr := range []string{"", ` tier="strong"`, ` tier="standard"`, ` tier="nonsense"`} {
			write(t, filepath.Join(root, qrtx.RepoConfigFile), config)
			write(t, manifest, body(attr))
			got := observe()
			for i := range base {
				if got[i] != base[i] {
					t.Fatalf("%s %q: command %d changed:\n%s\nwas:\n%s", name, attr, i, got[i], base[i])
				}
			}
		}
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
