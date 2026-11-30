package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/millerscout/qrtx"
	"github.com/millerscout/qrtx/telemetry"
)

func keysOf(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func routeFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		out[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestChangeRoute(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	store := filepath.Join(t.TempDir(), "store")
	t.Setenv(telemetry.EnvDir, store)
	manifest := filepath.Join(root, "sdd", "changes", "demo", "change.sdd.md")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(manifest, "```change\nname: demo\nstatus: planning\npackages: []\n```\n\n## Tasks\n\n### Phase one\n{: id=\"phase-01\" status=\"accepted\" file=\"phases/01.md\"}\n")
	write(filepath.Join(filepath.Dir(manifest), "phases", "01.md"), "- [ ] 1.1 Add a flag.\n")

	before := routeFiles(t, root)
	out, _, err := run(t, "change", "route", "--change", "demo", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if want := []string{"configured", "enabled", "models", "phases", "slug"}; !reflect.DeepEqual(keysOf(report), want) {
		t.Fatalf("keys %v", keysOf(report))
	}
	phase := report["phases"].([]any)[0].(map[string]any)
	if want := []string{"file", "id", "model", "phase", "reasons", "source", "status", "tier"}; !reflect.DeepEqual(keysOf(phase), want) {
		t.Fatalf("phase keys %v", keysOf(phase))
	}
	if report["configured"] != false || report["enabled"] != false || phase["tier"] != "standard" || phase["model"] != "sonnet" {
		t.Fatalf("%s", out)
	}
	out, _, err = run(t, "change", "route", "--change", "demo")
	if err != nil || !strings.Contains(out, "routing: off (no routing block") || !strings.Contains(out, "phase-01 Phase one [accepted]: standard (sonnet), from rules: no risk term") {
		t.Fatalf("%q %v", out, err)
	}
	if after := routeFiles(t, root); !reflect.DeepEqual(after, before) {
		t.Fatal("route changed a file")
	}

	// With telemetry enabled, route still stores nothing.
	enabled := filepath.Join(t.TempDir(), "enabled")
	t.Setenv(telemetry.EnvDir, enabled)
	write(filepath.Join(enabled, "state.json"), `{"installs":{"settings.json":{}}}`)
	if _, _, err := run(t, "change", "status", "--change", "demo"); err != nil {
		t.Fatal(err)
	}
	stored := routeFiles(t, enabled)
	if len(stored) < 2 {
		t.Fatalf("status was not recorded, so the check below proves nothing: %v", stored)
	}
	if _, _, err := run(t, "change", "route", "--change", "demo"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(routeFiles(t, enabled), stored) {
		t.Fatal("route wrote to the store")
	}
	t.Setenv(telemetry.EnvDir, store)

	fails := func(wantPart string, args ...string) {
		t.Helper()
		before := routeFiles(t, root)
		_, _, err := run(t, append([]string{"change"}, args...)...)
		if err == nil || !strings.Contains(err.Error(), wantPart) {
			t.Errorf("%v: err=%v, want %q", args, err, wantPart)
		}
		if _, err := os.Stat(store); !os.IsNotExist(err) {
			t.Errorf("%v: wrote to the store", args)
		}
		if !reflect.DeepEqual(routeFiles(t, root), before) {
			t.Errorf("%v: changed a file", args)
		}
	}
	fails("pass --change", "route")
	fails("needs a value", "route", "--change")
	fails("not found", "route", "--change", "nope")
	fails("unknown argument", "route", "--change", "demo", "--jsn")
	log := []string{"route-log", "--change", "demo", "--phase", "phase-01", "--attempt", "1", "--result", "pass"}
	fails("no routing block", log...)
	write(filepath.Join(root, qrtx.RepoConfigFile), "routing:\n  models:\n    light: x\n")
	fails("routing.models.light", "route", "--change", "demo")
	fails("routing.models.light", log...)
	if _, _, err := run(t, "change", "status", "--change", "demo"); err != nil {
		t.Fatalf("status: %v", err)
	}
	write(filepath.Join(root, qrtx.RepoConfigFile), "routing:\n  enabled: false\n")
	set := func(flag, value string) []string {
		args := slices.Clone(log)
		args[slices.Index(args, flag)+1] = value
		return args
	}
	fails("use 1 or 2", set("--attempt", "3")...)
	fails("use 1 or 2", set("--attempt", "one")...)
	fails("use pass or fail", set("--result", "ok")...)
	fails("unknown phase", set("--phase", "phase-09")...)
	fails("--phase needs a phase id", set("--phase", "")...)
	fails("pass --phase", "route-log", "--change", "demo", "--attempt", "1", "--result", "pass")
	fails("pass --result", "route-log", "--change", "demo", "--attempt", "1")
	fails("needs a value", append(slices.Clone(log), "--model")...)
	fails("given twice", append(slices.Clone(log), "--attempt", "2")...)

	if out, _, err := run(t, append(append([]string{"change"}, log...), "--model", "sonnet")...); err != nil || !strings.Contains(out, "recorded attempt 1 (pass)") {
		t.Fatalf("%q %v", out, err)
	}
	if names, _ := filepath.Glob(filepath.Join(store, "routing-*.jsonl")); len(names) != 1 {
		t.Fatalf("routing files %v", names)
	}
	report2, _, err := run(t, "telemetry", "report", "--json")
	if err != nil || strings.Contains(report2, "routing") {
		t.Fatalf("report: %q %v", report2, err)
	}
	status, _, err := run(t, "telemetry", "status", "--json")
	if err != nil || strings.Contains(status, `"routing"`) {
		t.Fatalf("status: %q %v", status, err)
	}
}
