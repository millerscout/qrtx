package qrtx

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/telemetry"
)

type routeRow struct {
	ID     string `json:"id"`
	Change string `json:"change"`
	Text   string `json:"text"`
	Label  string `json:"label"`
	Why    string `json:"why"`
}

func loadRouteRows(t *testing.T) []routeRow {
	t.Helper()
	rows, err := loadPlanJSONL[routeRow](filepath.Join("testdata", "fixtures", "route_bench", "rows.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// routeBenchUnsafe returns the ids of rows labelled strong that were routed
// standard.
func routeBenchUnsafe(rows []routeRow, route func(string) string) []string {
	var unsafe []string
	for _, row := range rows {
		if row.Label == tierStrong && route(row.Text) == tierStandard {
			unsafe = append(unsafe, row.ID)
		}
	}
	return unsafe
}

func ruleTier(text string) string {
	tier, _ := routeTier(text)
	return tier
}

func TestRouteRows(t *testing.T) {
	rows := loadRouteRows(t)
	if len(rows) != 38 {
		t.Fatalf("rows=%d, want 38", len(rows))
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if row.ID == "" || seen[row.ID] {
			t.Errorf("id %q is empty or repeated", row.ID)
		}
		seen[row.ID] = true
		if row.Label != tierStandard && row.Label != tierStrong {
			t.Errorf("%s: label %q", row.ID, row.Label)
		}
		if strings.TrimSpace(row.Why) == "" || strings.TrimSpace(row.Text) == "" || row.Change == "" {
			t.Errorf("%s: empty change, text or why", row.ID)
		}
	}
}

func TestRouteRules(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		tier  string
		terms []string
	}{
		{"docs task that also migrates", "- [ ] 1.1 Update the README. Migrate the stored claims.", tierStrong, []string{"migrat"}},
		{"embrace is not race", "- [ ] 1.1 Embrace the new layout.", tierStandard, nil},
		{"block is not lock", "- [ ] 1.1 Parse the fenced block.", tierStandard, nil},
		{"after an underscore", "Read `QRTX_CREDENTIALS` first.", tierStrong, []string{"credential"}},
		{"longer word", "- [ ] 1.1 Write the lockfile.", tierStrong, []string{"lock"}},
		{"continuation line", "- [ ] 1.1 Start the loop:\n  - one goroutine per root.", tierStrong, []string{"goroutin"}},
		{"start of text", "Race between two writers.", tierStrong, []string{"race"}},
		{"later match after a miss", "Embrace it, then fix the race.", tierStrong, []string{"race"}},
		{"after a letter outside ASCII", "élock", tierStandard, nil},
		{"two words", "Avoid data loss.", tierStrong, []string{"data loss"}},
		{"several terms", "Delete the secret.", tierStrong, []string{"secret", "delet"}},
		{"plain", "- [ ] 1.1 Add a flag and document it.", tierStandard, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tier, reasons := routeTier(c.text)
			want := []string{"no risk term"}
			if c.terms != nil {
				want = nil
				for _, term := range c.terms {
					want = append(want, "risk term: "+term)
				}
			}
			if tier != c.tier || !reflect.DeepEqual(reasons, want) {
				t.Fatalf("tier=%s reasons=%q, want %s %q", tier, reasons, c.tier, want)
			}
		})
	}
}

func TestRouteBench(t *testing.T) {
	rows := loadRouteRows(t)
	rules, always, routedStandard := 0, 0, 0
	for _, row := range rows {
		tier, reasons := routeTier(row.Text)
		if tier == row.Label {
			rules++
		}
		if row.Label == tierStandard {
			always++
		}
		if tier == tierStandard {
			routedStandard++
		}
		t.Logf("%-46s label=%-8s routed=%-8s %s", row.ID, row.Label, tier, strings.Join(reasons, "; "))
	}
	t.Logf("exact: rules %d/%d, always-standard %d/%d, routed standard %d", rules, len(rows), always, len(rows), routedStandard)
	if unsafe := routeBenchUnsafe(rows, ruleTier); len(unsafe) > 0 {
		t.Fatalf("strong rows routed standard: %s", strings.Join(unsafe, ", "))
	}
}

func TestRouteBenchCheck(t *testing.T) {
	rows := []routeRow{
		{ID: "safe-strong", Text: "migrate", Label: tierStrong},
		{ID: "missed", Text: "add a flag", Label: tierStrong},
		{ID: "over-routed", Text: "migrate", Label: tierStandard},
		{ID: "plain", Text: "add a flag", Label: tierStandard},
	}
	if got := routeBenchUnsafe(rows, ruleTier); !reflect.DeepEqual(got, []string{"missed"}) {
		t.Fatalf("unsafe=%q", got)
	}
}

// routeRepo is a project with one change whose Tasks section is tasks, and the
// given extra files, keyed by path inside the change directory.
func routeRepo(t *testing.T, config, tasks string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if config != "" {
		writeRouteFile(t, filepath.Join(root, RepoConfigFile), config)
	}
	dir := changeDir(root, "demo")
	writeRouteFile(t, changeFilePath(root, "demo"), "```change\nname: demo\nstatus: planning\npackages: []\n```\n\n## Why\n\nA demo.\n\n## Tasks\n\n"+tasks+"\n\n## Validate\n\n- [ ] V1.1 manual: look\n")
	for name, body := range files {
		writeRouteFile(t, filepath.Join(dir, filepath.FromSlash(name)), body)
	}
	return root
}

func writeRouteFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func roadmapEntry(id, status, file, extra string) string {
	attrs := fmt.Sprintf("id=%q status=%q", id, status)
	if file != "" {
		attrs += fmt.Sprintf(" file=%q", file)
	}
	return fmt.Sprintf("### Phase %s\n{: %s%s}\n\n", id, attrs, extra)
}

func TestRouteTierRoundTrip(t *testing.T) {
	tasks := roadmapEntry("phase-01", "review", "phases/01.md", ` tier="strong"`) +
		roadmapEntry("phase-02", "review", "phases/02.md", "")
	parsed := parseRoadmap(tasks)
	if parsed[0].Tier != "strong" || parsed[1].Tier != "" {
		t.Fatalf("parsed %+v", parsed)
	}
	rendered, _, _ := renderRoadmap(parsed, nil, "")
	if again := parseRoadmap(rendered); !reflect.DeepEqual(again, parsed) {
		t.Fatalf("rendered %q parsed as %+v", rendered, again)
	}
	if strings.Count(rendered, "tier=") != 1 {
		t.Fatalf("rendered %q", rendered)
	}

	root := routeRepo(t, "", tasks, map[string]string{"phases/01.md": "# one\n", "phases/02.md": "# two\n"})
	if _, err := AcceptFirstReviewPhase(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := WritePhaseTasks(root, "demo", "yes"); err != nil {
		t.Fatal(err)
	}
	report, err := RouteChange(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if p := report.Phases[0]; p.Status != "accepted" || p.Tier != "strong" || p.Source != "override" {
		t.Fatalf("%+v", p)
	}
}

func TestRouteConfig(t *testing.T) {
	tasks := roadmapEntry("phase-01", "review", "phases/01.md", "") + roadmapEntry("phase-02", "review", "phases/02.md", "")
	files := map[string]string{"phases/01.md": "Add a flag.", "phases/02.md": "Fix the deadlock."}
	good := []struct {
		name, config        string
		configured, enabled bool
		standard, strong    string
	}{
		{"no file", "", false, false, "sonnet", "opus"},
		{"no block", "project: x\n", false, false, "sonnet", "opus"},
		{"empty block", "routing:\n", true, false, "sonnet", "opus"},
		{"empty mapping", "routing: {}\n", true, false, "sonnet", "opus"},
		{"off", "routing:\n  enabled: false\n", true, false, "sonnet", "opus"},
		{"on", "routing:\n  enabled: true\n  models:\n", true, true, "sonnet", "opus"},
		{"one model", "routing:\n  enabled: true\n  models:\n    standard: haiku\n", true, true, "haiku", "opus"},
		{"alias", "x: &m {strong: big}\nrouting:\n  models: *m\n", true, false, "sonnet", "big"},
	}
	for _, c := range good {
		t.Run(c.name, func(t *testing.T) {
			report, err := RouteChange(routeRepo(t, c.config, tasks, files), "demo")
			if err != nil {
				t.Fatal(err)
			}
			if report.Configured != c.configured || report.Enabled != c.enabled ||
				report.Phases[0].Model != c.standard || report.Phases[1].Model != c.strong ||
				!reflect.DeepEqual(report.Models, map[string]string{"standard": c.standard, "strong": c.strong}) {
				t.Fatalf("%+v", report)
			}
		})
	}
	bad := []struct{ config, key string }{
		{"routing: on\n", "routing "},
		{"routing: [a]\n", "routing "},
		{"routing:\n  enabled: yes\n", "routing.enabled"},
		{"routing:\n  enabled: \"true\"\n", "routing.enabled"},
		{"routing:\n  enabled:\n", "routing.enabled"},
		{"routing:\n  models: haiku\n", "routing.models"},
		{"routing:\n  models:\n    light: haiku\n", "routing.models.light"},
		{"routing:\n  models:\n    standard: \"\"\n", "routing.models.standard"},
		{"routing:\n  models:\n    strong:\n", "routing.models.strong"},
		{"routing:\n  models:\n    strong: 5\n", "routing.models.strong"},
	}
	for _, c := range bad {
		t.Run(c.config, func(t *testing.T) {
			root := routeRepo(t, c.config, tasks, files)
			if _, err := RouteChange(root, "demo"); err == nil || !strings.Contains(err.Error(), c.key) {
				t.Fatalf("err=%v, want it to name %s", err, c.key)
			}
			t.Setenv(telemetry.EnvDir, filepath.Join(t.TempDir(), "store"))
			err := LogRoute(root, RouteAttempt{Slug: "demo", Phase: "phase-01", Attempt: 1, Result: "pass"})
			if err == nil || !strings.Contains(err.Error(), c.key) {
				t.Fatalf("log err=%v, want it to name %s", err, c.key)
			}
			if _, err := LoadRepoConfig(root); err != nil {
				t.Fatalf("other commands must ignore the block: %v", err)
			}
			if _, err := SummarizeChange(root, "demo"); err != nil {
				t.Fatalf("status: %v", err)
			}
		})
	}
}

func TestRouteChange(t *testing.T) {
	t.Run("roadmap order and status", func(t *testing.T) {
		root := routeRepo(t, "", roadmapEntry("phase-01", "review", "phases/01.md", "")+
			roadmapEntry("phase-02", "accepted", "phases/02.md", "")+
			roadmapEntry("phase-03", "planning", "phases/03.md", ""),
			map[string]string{"phases/01.md": "a", "phases/02.md": "b", "phases/03.md": "c"})
		report, err := RouteChange(root, "demo")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range report.Phases {
			got = append(got, p.ID+" "+p.Status+" "+p.Phase+" "+p.File)
		}
		want := []string{"phase-01 review ### Phase phase-01 phases/01.md", "phase-02 accepted ### Phase phase-02 phases/02.md", "phase-03 planning ### Phase phase-03 phases/03.md"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q", got)
		}
	})

	whole := []struct {
		name, tasks string
		files       map[string]string
		tier        string
	}{
		{"checkboxes", "- [ ] 1.1 Add a flag.", nil, "standard"},
		{"checkboxes with a risk", "- [ ] 1.1 Fix the race.", nil, "strong"},
		{"headings without files", "### Part one\n\n- [ ] 1.1 Add a flag.", nil, "standard"},
		{"phases folder", "- [ ] 1.1 Add a flag.", map[string]string{"phases/a.md": "docs", "phases/b.md": "take the lock"}, "strong"},
		{"phases folder replaces tasks", "- [ ] 1.1 Fix the race.", map[string]string{"phases/a.md": "docs"}, "standard"},
		{"empty phase file", "- [ ] 1.1 Add a flag.", map[string]string{"phases/a.md": "docs", "phases/b.md": " \n"}, "strong"},
		{"phases folder without tasks", "- [ ] 1.1 Add a flag.", map[string]string{"phases/note.txt": "x"}, "strong"},
		{"empty tasks", "", nil, "standard"},
	}
	for _, c := range whole {
		t.Run(c.name, func(t *testing.T) {
			report, err := RouteChange(routeRepo(t, "", c.tasks, c.files), "demo")
			if err != nil {
				t.Fatal(err)
			}
			p := report.Phases[0]
			if len(report.Phases) != 1 || p.ID != "" || p.Phase != "" || p.File != "" || p.Source != "rules" || len(p.Reasons) == 0 {
				t.Fatalf("%+v", report.Phases)
			}
			if c.name != "empty tasks" && p.Tier != c.tier {
				t.Fatalf("tier=%s want %s: %q", p.Tier, c.tier, p.Reasons)
			}
		})
	}

	t.Run("override wins even when unreadable", func(t *testing.T) {
		root := routeRepo(t, "", roadmapEntry("phase-01", "review", "phases/01.md", ` tier="standard"`)+
			roadmapEntry("phase-02", "review", "phases/gone.md", ` tier="standard"`)+
			roadmapEntry("phase-03", "review", "phases/03.md", ` tier=""`),
			map[string]string{"phases/01.md": "Delete the secret.", "phases/03.md": "docs"})
		report, err := RouteChange(root, "demo")
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range report.Phases {
			source := "override"
			if i == 2 {
				source = "rules"
			}
			if p.Tier != "standard" || p.Source != source {
				t.Fatalf("%+v", p)
			}
		}
	})

	for _, value := range []string{"light", "huge"} {
		root := routeRepo(t, "", roadmapEntry("phase-01", "review", "phases/01.md", ` tier="`+value+`"`), nil)
		_, err := RouteChange(root, "demo")
		for _, part := range []string{"Phase phase-01", value, "standard", "strong"} {
			if err == nil || !strings.Contains(err.Error(), part) {
				t.Fatalf("err=%v, want %q", err, part)
			}
		}
	}
	root := routeRepo(t, "", "### Part one\n{: id=\"p\" tier=\"strong\"}\n\n- [ ] 1.1 x", nil)
	if _, err := RouteChange(root, "demo"); err == nil || !strings.Contains(err.Error(), "names no phase file") {
		t.Fatalf("err=%v", err)
	}
	for _, slug := range []string{"missing", "../demo", ""} {
		if _, err := RouteChange(root, slug); err == nil {
			t.Fatalf("slug %q: no error", slug)
		}
	}

	t.Run("unreadable phases are strong", func(t *testing.T) {
		tasks := ""
		files := []string{"phases/gone.md", "", "phases/empty.md", "../x.md", "phases/link.md", "phases/dir.md", "phases/inside.md", "phases/ok.md"}
		for i, file := range files {
			tasks += roadmapEntry(fmt.Sprintf("phase-%d", i), "review", file, "")
		}
		root := routeRepo(t, "", tasks, map[string]string{"phases/empty.md": "\n", "phases/ok.md": "docs", "phases/dir.md/x": "x"})
		dir := changeDir(root, "demo")
		writeRouteFile(t, filepath.Join(dir, "..", "x.md"), "docs")
		if err := os.Symlink(filepath.Join(dir, "..", "x.md"), filepath.Join(dir, "phases", "link.md")); err != nil {
			t.Skip(err)
		}
		if err := os.Symlink("ok.md", filepath.Join(dir, "phases", "inside.md")); err != nil {
			t.Fatal(err)
		}
		report, err := RouteChange(root, "demo")
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range report.Phases {
			if i < 6 {
				if p.Tier != "strong" || !strings.HasPrefix(p.Reasons[0], "phase could not be read") {
					t.Errorf("%q: %+v", files[i], p)
				}
			} else if p.Tier != "standard" {
				t.Errorf("%q: %+v", files[i], p)
			}
		}
	})
}

func TestRouteModelsWithoutAStrongPhase(t *testing.T) {
	root := routeRepo(t, "routing:\n  models:\n    strong: big\n", "- [ ] 1.1 Add a flag.", nil)
	report, err := RouteChange(root, "demo")
	if err != nil || report.Phases[0].Tier != "standard" || report.Models["strong"] != "big" {
		t.Fatalf("%+v %v", report, err)
	}
}

func TestRouteLog(t *testing.T) {
	tasks := roadmapEntry("phase-01", "accepted", "phases/01.md", "") + roadmapEntry("phase-02", "review", "phases/02.md", ` tier="strong"`)
	files := map[string]string{"phases/01.md": "docs", "phases/02.md": "docs"}
	root := routeRepo(t, "routing:\n  enabled: true\n", tasks, files)
	store := filepath.Join(t.TempDir(), "store")
	t.Setenv(telemetry.EnvDir, store)
	t.Setenv("QRTX_SESSION", "session-1")

	before := routeTree(t, root)
	attempts := []RouteAttempt{
		{Slug: "demo", Phase: "phase-01", Attempt: 1, Result: "fail", Model: "sonnet", Agent: "a1"},
		{Slug: "demo", Phase: "phase-02", Attempt: 2, Result: "pass"},
	}
	for _, a := range attempts {
		if err := LogRoute(root, a); err != nil {
			t.Fatal(err)
		}
	}
	if after := routeTree(t, root); !reflect.DeepEqual(after, before) {
		t.Fatalf("repository changed: %v", after)
	}
	names, _ := filepath.Glob(filepath.Join(store, "routing-????-??-??.jsonl"))
	if len(names) == 0 {
		t.Fatal("no routing file")
	}
	var lines []map[string]any
	for _, name := range names {
		if info, err := os.Stat(name); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("mode %v %v", info.Mode(), err)
		}
		got, err := loadPlanJSONL[map[string]any](name)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, got...)
	}
	if len(lines) != 2 {
		t.Fatalf("lines=%v", lines)
	}
	project := ProjectID(root)
	want := []map[string]any{
		{"slug": "demo", "phase": "phase-01", "tier": "standard", "source": "rules", "enabled": true, "attempt": 1.0, "result": "fail", "model": "sonnet", "agent": "a1"},
		{"slug": "demo", "phase": "phase-02", "tier": "strong", "source": "override", "enabled": true, "attempt": 2.0, "result": "pass", "model": "", "agent": ""},
	}
	for i, line := range lines {
		want[i]["project"], want[i]["session"] = project, "session-1"
		want[i]["project_hash"] = project[len(project)-12:]
		if at, _ := line["time"].(string); at == "" {
			t.Fatalf("no time: %v", line)
		}
		delete(line, "time")
		if !reflect.DeepEqual(line, want[i]) {
			t.Fatalf("line %d: %v\nwant %v", i, line, want[i])
		}
	}

	t.Run("unattributed session is empty", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "store")
		t.Setenv(telemetry.EnvDir, dir)
		t.Setenv("QRTX_SESSION", "")
		root := routeRepo(t, "routing: {}\n", "- [ ] 1.1 x", nil)
		if err := LogRoute(root, RouteAttempt{Slug: "demo", Attempt: 1, Result: "pass"}); err != nil {
			t.Fatal(err)
		}
		names, _ := filepath.Glob(filepath.Join(dir, "routing-*.jsonl"))
		got, err := loadPlanJSONL[map[string]any](names[0])
		if err != nil || got[0]["session"] != "" || got[0]["phase"] != "" || got[0]["enabled"] != false {
			t.Fatalf("%v %v", got, err)
		}
	})

	t.Run("purge removes the records", func(t *testing.T) {
		if _, err := telemetry.Disable(store, filepath.Join(t.TempDir(), "settings.json"), true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(store); !os.IsNotExist(err) {
			t.Fatalf("store left: %v", err)
		}
	})

	t.Run("failures write nothing", func(t *testing.T) {
		store := filepath.Join(t.TempDir(), "store")
		t.Setenv(telemetry.EnvDir, store)
		ok := RouteAttempt{Slug: "demo", Phase: "phase-01", Attempt: 1, Result: "pass"}
		with := func(change func(*RouteAttempt)) RouteAttempt {
			a := ok
			change(&a)
			return a
		}
		cases := []struct {
			name, root string
			attempt    RouteAttempt
		}{
			{"no block", routeRepo(t, "", tasks, files), ok},
			{"attempt 3", root, with(func(a *RouteAttempt) { a.Attempt = 3 })},
			{"result ok", root, with(func(a *RouteAttempt) { a.Result = "ok" })},
			{"unknown phase", root, with(func(a *RouteAttempt) { a.Phase = "phase-09" })},
			{"missing phase", root, with(func(a *RouteAttempt) { a.Phase = "" })},
			{"phase on a whole change", routeRepo(t, "routing: {}\n", "- [ ] 1.1 x", nil), ok},
			{"unknown change", root, with(func(a *RouteAttempt) { a.Slug = "nope" })},
		}
		for _, c := range cases {
			if err := LogRoute(c.root, c.attempt); err == nil {
				t.Errorf("%s: no error", c.name)
			}
		}
		if _, err := os.Stat(store); !os.IsNotExist(err) {
			t.Fatalf("store created: %v", err)
		}
		inside := filepath.Join(root, "store")
		t.Setenv(telemetry.EnvDir, inside)
		if err := LogRoute(root, ok); err == nil || !strings.Contains(err.Error(), "inside the repository") {
			t.Fatalf("err=%v", err)
		}
		if _, err := os.Stat(inside); !os.IsNotExist(err) {
			t.Fatalf("created inside the repository: %v", err)
		}
	})
}

// routeTree is every file under root with its content.
func routeTree(t *testing.T, root string) map[string]string {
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
