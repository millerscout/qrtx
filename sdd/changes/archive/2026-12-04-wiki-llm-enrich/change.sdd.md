```change
name: wiki-llm-enrich
status: complete
packages: []
issues: ["file:sdd-tt3wvf"]
```

## Why

`qrtx docs gen` writes diagrams and scenario flows with no prose, and a BDD scenario that no task covers is drawn as a bare WHEN to THEN with no component between. The deferred item asks for an optional, pluggable LLM command that adds prose around generated chunks and names a component for such scenarios, without making the default output non-deterministic.

## User request

"go ahead with wiki-llm-enrich": plan the backlog item `file:sdd-tt3wvf`, a pluggable LLM command that adds prose around generated chunks and names components for scenarios no task covers.

## Acceptance

- With no `docs.llm` block in `.sdd.yaml`, `docs gen` output, its files and its network use are byte-identical to today.
- With `docs.llm.command` set, each generated view page gains a separate prose chunk written by that command, and an unchanged spec makes no second call and yields the same text.
- An unmapped scenario (no package between its ends) gets a labelled component suggestion, listed in the change's prose chunk, only when the command names an existing package; it is never drawn as a flow step.
- The local `docs/generated/*.html` pages are unchanged: prose and suggestions are wiki-only.
- A failing, slow or malformed command never fails `docs gen` and never removes prose already on the page.

## Requirements

- Q1 `qrtx docs gen` SHALL behave exactly as before when `docs.llm.command` is not set.
- Q2 When a command is set, `docs gen` SHALL write its prose into a chunk of its own, apart from the generated chunk, and SHALL never alter text outside that chunk's markers.
- Q3 The same spec and command SHALL give the same prose without a second call.
- Q4 A command that fails, times out, prints invalid JSON or exceeds the size cap SHALL leave the page, the exit code and any earlier prose unchanged and SHALL be reported as a warning.
- Q5 A component suggested for an unmapped scenario (no package between its ends, as `BDDView.Unmapped` counts) SHALL be shown only when it names an existing package, as a suggestion in the prose chunk, not as a flow step.
- Q6 The command SHALL receive only generated spec text, never repository file contents, and SHALL run only when configured.

## Scenarios

- S1 (Q1) WHEN `.sdd.yaml` has no `docs.llm` block THEN `docs gen` writes the same pages and assets as before and starts no process.
- S2 (Q2) WHEN a command returns prose for the architecture view THEN `generated/architecture.md` holds the generated chunk `architecture` and a separate `architecture-prose` chunk, and hand-written text outside both markers is byte-identical.
- S3 (Q3) WHEN `docs gen` runs twice on an unchanged spec THEN the command is called once and both runs write the same prose.
- S4 (Q3) WHEN a view's spec changes THEN the command is called again for that view only.
- S5 (Q4) WHEN the command exits non-zero, times out, or prints text that is not the expected JSON THEN `docs gen` exits zero, prints a warning naming the view, and the page keeps its earlier prose.
- S6 (Q4) WHEN the prose is over the size cap or contains a `<!-- qrtx:` marker THEN it is rejected like S5.
- S7 (Q5) WHEN the command names an existing package for an unmapped scenario THEN the `bdd-<slug>-prose` chunk lists `Suggested component (LLM) for S<n>: <package>` and the generated chunk and the scenario's flow are unchanged.
- S8 (Q5) WHEN the command names a package that does not exist THEN no suggestion is shown and a warning names the scenario.
- S9 (Q6) WHEN a command is called THEN its stdin holds the view's spec JSON and no file contents, and its argv comes straight from the config with no shell.
- S11 (Q1) WHEN a command is configured THEN the files under `docs/generated/*.html` are byte-identical to a run without it.
- S10 (Q1) WHEN `docs gen --no-llm` is used with a command configured THEN no process starts and existing prose stays on the page.

## Decisions

- D1 The command is an argv list `docs.llm.command` run without a shell, with `docs.llm.timeout` seconds (default 60). Rejected: a shell string because quoting and injection are the user's to avoid, and the wiki plugins already use argv.
- D2 The command reads one JSON request on stdin (`task` is `prose` or `name_component`) and prints one JSON reply `{"text": "..."}` on stdout. Rejected: free text on stdout because errors and chatter would end up on the wiki page.
- D3 Prose lives in its own chunk `<view>-prose` on the same page, written by the same `ReplaceChunk` as other chunks. Rejected: putting it inside the generated chunk because regeneration would overwrite or mix it, which breaks the rule that generation owns only its own markers.
- D4 Replies are cached per view in `docs-llm-cache.json` in the tracker state directory, with the hash of the command argv and the request (the view's spec JSON, not the call finder's name) stored beside the text; a hit makes no call. Rejected: calling every run because each call differs and would fill diffs with noise and cost money.
- D5 A failed call adds no prose for that view, so `PublishDocs` leaves the page's existing prose chunk as it is, and warns. Rejected: failing `docs gen` because the LLM is optional, as the type-checked call finder already is.
- D6 A suggested component is accepted only if it equals an existing Go package directory, and is printed as a labelled line, never as a flow step or node. Rejected: drawing it as a step because unverified model output would look like fact in the diagram.
- D8 `DocsOutput` gains `Prose`, a map from page path to the body of that page's `<id>-prose` chunk, and `PublishDocs` applies `ReplaceChunk` for it in the same page write after the generated chunk, so one pre-check and one version base cover both. The prose is made inside `GenerateDocsWith`, so the queue retry and pull-request paths, which publish from `GenerateDocs`, carry it too. Rejected: adding prose only in `cli/docs.go` because those paths would silently drop it.
- D9 Prose and suggestions go to the wiki pages only; `RenderHTML` and `WriteDocsHTML` are untouched. Rejected: adding them to the local HTML because it keeps the local page a pure function of the spec.
- D7 Prose is capped at 8 KiB per view and must not contain `<!-- qrtx:`. Rejected: no cap because one runaway reply would bloat every wiki page.

## Risks

- A configured command sends spec text (package names, scenario text) to whatever the command talks to → it is opt-in, documented in `docs/config.md`, and receives no file contents (S9).
- Cached prose goes stale when only the command's behaviour changes → the cache key includes the argv, and deleting `docs-llm-cache.json` forces a refresh.
- Prose differs between machines because the cache is local → accepted; prose is wiki content, not a checked-in generated file.

Deploy: n/a (opt-in setting; nothing happens until `docs.llm.command` is set).

Rollback: n/a (remove the `docs.llm` block; prose chunks left on pages are ordinary text between their markers and can be deleted by hand).

## Observed

- `docs_gen.go`: `DocsOutput.Pages` maps a page path to one chunk body whose id is the page's base name; `PublishDocs` calls `ReplaceChunk(cur, id, body)` for it; `GenerateDocsWith` takes a `CallFinder`; `DocsOutput` says a second run is byte-identical.
- `docs_chunk.go`: `CheckChunks` and `ReplaceChunk` handle begin/end markers `<!-- qrtx:begin <id> -->`; text outside is never changed; ids match `[a-z0-9][a-z0-9_.-]*`.
- `docs_bdd.go`: `bddViewOf` counts `v.Unmapped` for a scenario with no covering task and draws WHEN to THEN with no package between; `packageOfPath` maps a path to a package directory.
- `docs_wiki_exec.go`: `newExecWiki` and `execWiki.call` run a wiki plugin as a child process with a timeout.
- `docs_config.go`: `DocsConfig` has `Wiki` and `Callgraph` blocks; `CallgraphSettings` returns an error naming the bad key; `docs/config.md` has the `docs.*` table.
- `docs_state.go`: `DocsState` lives in the tracker state directory (`docs-state.json`) so no generated file carries a time.
- The backlog item `file:sdd-tt3wvf` was deferred from `docs-gen-wiki-adapter` as `wiki-llm-enrich`.
- Planned new files: `docs_llm.go` (the runner, cache and settings), `docs_llm_test.go` with tests named `TestLLMConfig*`, `TestLLMProse*`, `TestLLMSuggest*` and `TestLLM*`; edited: `docs_gen.go`, `docs_bdd.go`, `docs_config.go`, `cli/docs.go`, `docs/config.md`, `CHANGELOG.md`.

- Planned names: the cache file `docs-llm-cache.json` beside `docs-state.json`; the new field `DocsOutput.Prose`; the flag `--no-llm` and its line in `docsUsage` in `cli/docs.go`; `WriteDocsHTML` in `docs_gen.go` writes the local HTML and stays as it is.

- The suggestion line is labelled `Suggested component (LLM)`; Suggested lines are listed per scenario in the prose chunk.

## Assumptions

- Prose is one chunk per generated view page (`architecture`, `workflow` and each change's `bdd-<slug>`), not one per diagram; the BDD page's chunk also lists the suggestions.
- The model command is the user's own program (a script around any LLM CLI); qrtx ships none.

## Non-goals

- Shipping an LLM client, prompts as a product, or any network code in qrtx.
- Rewriting the generated chunk, the SVGs or the diagrams with model output.

## Deferred

(None.)

## Tasks

### Phase command runner and cache
{: id="phase-01" status="accepted" file="phases/01-runner.md"}

### Phase prose chunks
{: id="phase-02" status="accepted" file="phases/02-prose.md"}

### Phase component suggestions and docs
{: id="phase-03" status="accepted" file="phases/03-suggest.md"}

## Validate

- [x] V1.1 `go test . -run LLM` covers S1,S3,S4,S5,S6,S9,S10,S11
- [x] V1.2 `go test . -run LLMProse` covers S2
- [x] V1.3 `go test . -run LLMSuggest` covers S7,S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned under `sdd/changes/wiki-llm-enrich/`.
- C2 Rule 2: archive in the implementing PR → task 3.3 archives it in the same PR.
- C3 Rule 3: Validate lines are targeted → each V line names one test pattern and its scenarios.

## Review

- R1 S2,D3 the page and chunk names were wrong → S2 names `generated/architecture.md`, `architecture` and `architecture-prose`; the BDD chunk is `bdd-<slug>-prose`.
- R2 D3 `DocsOutput.Pages` holds one chunk per page and the queue and PR paths publish from `GenerateDocs` → D8 adds `DocsOutput.Prose`, applied by `PublishDocs`, made inside `GenerateDocsWith`.
- R3 D4,D5,S4 a hash key cannot find the last text after the spec changes → D4 keys the cache by view with the hash stored beside it; D5 keeps the page's own prose chunk on failure.
- R4 S7,Q2,D3 scenario text lives inside the generated chunk → S7 lists suggestions in the prose chunk by scenario id.
- R5 A1,S1 HTML is a second writer of the same views → D9 and S11 leave it unchanged.
- R6 S10 `--no-llm` and the `docs.llm` parse had no task → tasks 1.1 and 2.2 carry them, with `docsUsage`.
- R7 hint the request carries the call finder's name → not a conflict because D4 excludes it from the request.
- R8 hint BDD pages are per change → not a conflict because one `bdd-<slug>-prose` chunk fits every scenario of a change (R4).
- R9 D6,Q5 the trigger was "no task covers" but the code counts unmapped scenarios → Q5, A3 and S7 say unmapped.
- R10 C1-C3 not checked by the reader (sdd/ was off limits) → not a conflict because each rule is cited to a task or Validate line.
