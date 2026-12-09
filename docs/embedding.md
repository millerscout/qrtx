# Embedding qrtx in a host

`github.com/millerscout/qrtx` is a Go library as well as a CLI. A host program, such as an agent server or IDE backend, can run the same commands with its own name and plug in richer data sources.

## Run the CLI under your own name

```go
import (
	"os"

	"github.com/millerscout/qrtx"
	"github.com/millerscout/qrtx/cli"
)

func main() {
	qrtx.CLIName = "mytool qrtx"         // shown in templates, errors and usage
	qrtx.DefaultProject = "myproject"   // passed to providers when the caller names none
	qrtx.RepoEnv = append(qrtx.RepoEnv, "MYTOOL_REPO") // extra repo-root variables
	if err := cli.Run(os.Args[2:], os.Stdout, os.Stderr); err != nil {
		os.Exit(1)
	}
}
```

Set these once at startup, before serving requests.

## Providers

All providers are optional. Without them, `qrtx` still runs; the corresponding sections of `propose-context` are just empty.

### `CodeIndex`

```go
type CodeIndex interface {
	Related(project, query string, limit int) []qrtx.CodeHit  // graph neighbours of the request text
	Symbols(project, name string, limit int) []qrtx.CodeHit   // definitions of an exact identifier
	Semantic(project, query string, limit int) []qrtx.CodeHit // embedding search
}
qrtx.SetCodeIndex(myIndex)
```

Return `Path` (repository-relative) and `Line`; `qrtx` sets `Source`. These three lookups run only for a request that names code (a path, or a dotted, snake_case or mixed-case name) and does not score `simple`.

#### `RankedIndex` (optional, unstable)

```go
type RankedIndex interface {
	Ranked(project, request string, limit int) []qrtx.CodeHit
}
```

An index that also implements `Ranked` is asked for files that match the whole request text, in every score band. Its hits fill only the slots, of 3 in all, that the lookups above leave empty, skipping files already listed. They have source `text`: they are ranked guesses to open before citing, and they set neither `domain:` nor `existing_behaviour`. An index without the method behaves as if ranked search did not exist.

The `qrtx` binary installs `qrtx.NewIndex(repoRoot, os.Stderr)`, a stored index that returns what `qrtx.TextIndex{Root: repoRoot}` returns without re-reading every file: it keeps per-file term counts and definitions in `.qrtx/index.db` (SQLite) and refreshes them by file size and modification time, then content hash. The host imports the driver itself (`_ "modernc.org/sqlite"`); the `qrtx` package does not, so library users link no SQLite unless they call `NewIndex` with it. If the file cannot be used, or the driver is missing, it falls back to `TextIndex` and prints one line on stderr. `.qrtx/` is safe to delete, and a file edited without a change of size or modification time stays stale until touched. `TextIndex` scans source files for definitions, returns nothing for `Related` and `Semantic` (the stored index answers `Semantic` only with an installed embedder, below), and implements `Ranked` with BM25 over each file's path and text. `TextIndex` ranks in memory and stores nothing. It leaves out test files, generated bundles, symlinks, files over 1 MB and directories such as `vendor`, `node_modules`, `sdd`, `testdata` and hidden ones, and returns nothing for a repository with more than 5,000 such files or 50 MB of them.

The stored index also keeps a file reference graph (schema version 2): each file's identifier references, left unresolved and joined with the stored definitions when a lookup runs, so editing one file rewrites only that file's rows. Go files are read with `go/parser` (their imports are resolved to directories through the module path in `go.mod`, with no build or type check); other languages use every word of three or more characters within the same language family, which includes words in comments and strings, so a comment that names a function counts as a reference to it. An identifier defined in more than three files makes no edge, and test and generated files are never returned. `StoredIndex.Related` returns the callers and callees of the files a query names, but it is switched off (`graphRelated` is false) because the `rank_bench` rule gave `stop`: `collectCodeHits` does not reach `Related` on those rows. `StoredIndex` also implements the optional `NeighbourIndex` (`Neighbours(project, seeds, exclude, limit)`), which `collectCodeHits` can use on the files the ranked step returned, filling empty slots or replacing the third hit (`graphSlots`); the bench rule gave `off`, so it adds nothing today. Aurora's own index is unaffected.

Compressing `code_hits` snippets to a word budget was closed without code (change `code-hits-compression`, archived as `sdd/changes/archive/2026-12-06-code-hits-compression`): a `CodeHit` is a path, a line and a source and `propose-context` prints no snippet, so `code_hits` is 62 of 959 bytes of its JSON and there is nothing to compress, while a new snippet could only add output tokens. It reopens if `propose-context` ever prints source text for a hit, or if the file reads a snippet saves are shown to cost more tokens than the snippet adds.
`StoredIndex.Semantic` is real when an `Embedder` is installed (`ix.SetEmbedder(e)`): it embeds the query, compares it with one vector per rank-eligible, non-generated file kept in a `vecs` table of `.qrtx/index.db` (built on the first call, rebuilt per file when its content hash changes, per embedder id when the embedder changes), and returns the nearest files with their most relevant line. It returns nothing with no embedder, over the ranked-search limits, or when the embedder fails (one line on stderr, the index keeps working). Two embedders exist in the package but are unexported, and only the bench (`TestEmbedBench`) builds them: a hashed one (a fuzzy lexical match, no model) and an HTTP client for the `/v1/embeddings` endpoint of a server on this machine (the bench reads `QRTX_EMBED_URL`, loopback addresses only, no redirects, `QRTX_EMBED_MODEL` and `QRTX_EMBED_MAX`, 1000 bytes of each file by default). No environment variable has any effect on the `qrtx` binary. `collectCodeHits` can ask for it in the ranked step (`embedMode` `replace`: fill empty slots, else replace the third hit; `fuse`: rank fusion with the ranked hits), but the bench rule of `local-embeddings` gave `off` (no arm gained the required 3 edited files over ranked text on the 10 rows), and the wider bench of `rank-bench-wider` (52 rows, hash arms; the model arms were not measured for lack of a server) agreed (hash `replace` 64 and `fuse` 63 edited files in the top 3 against 75 for ranked-only, which graph and `fill` matched and `replace` fell below at 69), so `embedMode` is `off` and the `qrtx` binary installs no embedder: `Semantic` of the stored index returns nothing there, as before. A host that wraps a `StoredIndex` can call `SetEmbedder` with an `Embedder` of its own (`ID`, `MaxBytes`, `Embed`; it may change in any v0 release) to get the lookup through the existing token branch of `collectCodeHits`; a host `CodeIndex` keeps its own `Semantic` unchanged.

### `ContextProvider`

```go
type ContextProvider interface {
	OpenIssues(project string) (byRule map[string]int, total int, ok bool)
	KnownFixes(project string, limit int) []qrtx.KnownFix
}
qrtx.SetContextProvider(myContext)
```

The results appear in propose context as `issues` and `known_fixes`, giving the planning agent the project's current health and recent fixes that worked.

### Classifiers

When `qrtx` turns a multi-paragraph request into a roadmap, it labels each paragraph as a phase, deferred work or a sequencing note. It labels each follow-up line as a file or an existing phase path. Lines with a clear cue (`later`, `goes first`, a file name) are labelled by rule. The rest go to:

```go
// First reader: label every line with one key of criteria, or "abstain".
qrtx.LineClassifier = func(kind string, lines []string, criteria map[string]string) (map[string]string, error) { … }

// Second reader: one LLM completion. It labels lines the first reader
// missed, and settles lines where the two readers disagree.
qrtx.SecondReader = func(prompt string) (string, error) { … }
```

With neither set, unlabelled paragraphs become phases.

### `IssueTracker` (unstable)

```go
type IssueTracker interface {
	Capabilities() (qrtx.TrackerCaps, error)
	ListIssues(f qrtx.IssueFilter) ([]qrtx.Issue, error)
	GetIssue(id string) (qrtx.Issue, error)
	CreateIssue(in qrtx.CreateIssueInput) (qrtx.Issue, error)   // idempotent per in.ClientRef
	UpdateIssue(id string, in qrtx.UpdateIssueInput) (qrtx.Issue, error)
	TransitionIssue(id, category, native string) (qrtx.Issue, error)
	Comment(id, markdown, clientRef string) error
}
qrtx.SetIssueTracker(myTracker)
```

The protocol types live in package `github.com/millerscout/qrtx/src/core/tracker` (standard library only). The core package, `github.com/millerscout/qrtx/src/core`, re-exports them as aliases (`qrtx.Issue` is `tracker.Issue`). Provider plugins use `src/qrtx-kit` and `tracker` without the root package. A host tracker replaces the backend named in `.sdd.yaml` (`tracker.backend`). Without one, qrtx uses the built-in `file` backend (`sdd/issues.jsonl`), or runs `qrtx-tracker-<name>` from `PATH` as described in [tracker-protocol.md](tracker-protocol.md). The interface and the protocol may change before v1.

## Stability

Before v1, only the core lifecycle API and these host hooks are stable. The package doc lists them. Status payload helpers (`StatusMap`, `ChangesMap`, …), the tracker API (`IssueTracker`, `SetIssueTracker`, `OpenTracker`, …) and the propose-agent helpers (`ProposeBand`, `Regression*`, `WriteRoadmap`, …) may change in any v0 release.
