package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProseIsNotCode(t *testing.T) {
	for _, req := range []string{
		"Score the request. Run a Goldfish check on SDD.",
		"We want read/write access and/or a pass/fail mark, e.g. one per client.",
		"Merge the PRs and keep the URLs, i.e. both GitHub/Jira links.",
		"A First-party list of API-only tools.",
		"Build it as pure-Go.",
		"Wait for e.g.",
		"Give a yes / no mark.",
		"Mark it -/ later.",
	} {
		if got := proposeBand(req, 0, false); got != "context" {
			t.Errorf("%q band=%s", req, got)
		}
		if got := FirstRequestPath(req); got != "" {
			t.Errorf("%q path=%q", req, got)
		}
		if got := queryTokens(req); len(got) != 0 {
			t.Errorf("%q tokens=%q", req, got)
		}
		if got := proposeDomain(req, nil, ""); got != "(none)" {
			t.Errorf("%q domain=%q", req, got)
		}
		if _, _, q := PlanRoadmap(req); !strings.HasPrefix(q, "needs user:") {
			t.Errorf("%q question=%q", req, q)
		}
	}
}

func TestDottedNamesAndHits(t *testing.T) {
	if got := queryTokens("Edit CHANGELOG.md."); len(got) != 1 || got[0] != "CHANGELOG.md" {
		t.Errorf("tokens=%q", got)
	}
	if got := FirstRequestPath("Edit docs/sync.md."); got != "docs/sync.md" {
		t.Errorf("path=%q", got)
	}
	for hit, want := range map[string]string{"docker/Dockerfile": "docker", "web/404.html": "web"} {
		if got := proposeDomain("Related queries return nothing", []string{hit}, ""); got != want {
			t.Errorf("%s domain=%q", hit, got)
		}
	}
}

func TestProseRequestPlan(t *testing.T) {
	prevRelated, prevSymbol, prevEmbedding := queryRelatedHits, querySymbolHits, queryEmbeddingHits
	t.Cleanup(func() {
		queryRelatedHits, querySymbolHits, queryEmbeddingHits = prevRelated, prevSymbol, prevEmbedding
	})
	var queries []string
	record := func(_, q string, _ int) []CodeHit { queries = append(queries, q); return nil }
	queryRelatedHits, querySymbolHits, queryEmbeddingHits = record, record, record

	const req = "Show Claude and/or Codex users a pass/fail mark."
	collectCodeHits("context", "demo", req)
	GraphHitCount("demo", req)
	if len(queries) != 0 {
		t.Errorf("looked up %q", queries)
	}
	if got := RegressionValidateCommand(req, ""); got != "go test ./... -count=1" {
		t.Errorf("command=%q", got)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "sdd", "changes", "prose")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: prose\nstatus: planning\npackages: []\n```\n\n## User request\n\n" +
		req + "\n\n## Tasks\n\n- [ ] 1.1 Do it\n"
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := ProposeContext(root, "prose", ProposeContextOpts{Project: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Score != "context" || rep.Domain != "(none)" {
		t.Errorf("report score=%s domain=%q", rep.Score, rep.Domain)
	}
	if err := proposePhasesReady(root, "prose", false); err == nil || !strings.Contains(err.Error(), "context plan is not ready") {
		t.Errorf("phases error=%v", err)
	}
}

func TestCodeNamesStillCount(t *testing.T) {
	for _, req := range []string{
		"fix BoardState", "fix bufferPoolForBytes", "rename code_hits", "bump go.mod", "edit .sdd.yaml",
		"edit CHANGELOG.md.", "BoardState is wrong",
		"look in internal/sdd", "look in sdd/changes", "look in cmd/qrtx.", "look in ./docs", "look in ../other",
		"look in examples/", "look in .github/workflows", "look in github.com/millerscout/qrtx/cli",
		"read /.config/sdd/credentials.yaml", "fix web/404.html", "fix web/.eslintrc.json", "read /v1/chat", "read docs/sync.md",
	} {
		if got := proposeBand(req, 0, false); got != "simple" {
			t.Errorf("%q band=%s", req, got)
		}
	}
	for _, req := range []string{"open /healthz", "run /sdd-propose", "compare 1.2/1.3", "see docs/notes", "see providers/planka"} {
		if got := proposeBand(req, 0, false); got != "context" {
			t.Errorf("%q band=%s", req, got)
		}
	}
}
