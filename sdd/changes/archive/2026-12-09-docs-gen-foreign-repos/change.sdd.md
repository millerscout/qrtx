```change
name: docs-gen-foreign-repos
status: complete
packages: []
```

## Why

`qrtx docs gen` was written for qrtx's own Go repo. Run in a large C# monorepo it built an architecture page from one vendored Go sample, wrote a `workflow.md` with links and sources that only resolve inside the qrtx repo, and described an archive flow that disagrees with the `sdd-archive` skill. The approach: let a repo exclude paths, treat Go outside any `go.mod` as not first-party, scan C# (then JS/TS, Python, Rust) by imports, fix the page links and sources, and align the archive flow with the skill.

## User request

A report from a user of qrtx on Windows 11 with a large .NET/C# monorepo: (1) the architecture page is built from a vendored jQuery-File-Upload Go sample under `Content/plugins`, one node, a very long asset name, and `docs status` says "Go packages with a contract: 0 of 1"; it wants an exclude setting and no page when there is no first-party Go; (2) `workflow.md` has Source paths into the qrtx repo, image and cross-page links that do not resolve, anchors that match no heading, and duplicate headings; (3) the archive flow disagrees with `sdd-archive` and the command page omits `tracker land`, `change run-validate`, `change propose-context` and `constitution show`; (4) `docs gen --change <slug>` fails with "bdd view of <slug>: file does not exist" for a change without a BDD view, and `docs lint` has nothing to lint; and "support other languages".

## Acceptance

- In a repo whose only Go is a sample outside any `go.mod`, `qrtx docs gen` writes no architecture page and `docs status` does not report "0 of 1".
- A repo can list `docs.exclude` globs in `.sdd.yaml` and the excluded paths never appear in the architecture view.
- In a C# repo, the architecture page shows its projects and the edges between them.
- Every relative link and anchor in the generated `workflow.md` resolves on disk, and its Source column names only files that exist in that repo.
- The archive flow and command page say what `skills/sdd-archive/SKILL.md` says, and name `tracker land`, `change run-validate` and `constitution show`.
- `qrtx docs gen --change <slug>` for an existing change with no scenarios finishes, with a warning that says what to add.
- The diagrams `docs gen` makes can be written as JSON and passed to `qrtx docs lint`.

## Requirements

- Q1 The architecture scan SHALL leave out paths matched by `docs.exclude` and Go directories under no `go.mod`.
- Q2 `docs gen` SHALL write no architecture page when no first-party package is left.
- Q3 A single-package Go module SHALL still get its architecture page.
- Q4 The scan SHALL read C# projects, and the JS/TS, Python and Rust families, from imports without cgo.
- Q5 Generated page links and anchors SHALL resolve, and Source cells SHALL name files that exist in the repo.
- Q6 The archive flow SHALL match `sdd-archive`, and the command page SHALL list every command that skill runs.
- Q7 `docs gen --change` SHALL skip a change that has no BDD view with a warning, and fail for an unknown slug.
- Q9 Callers of the scan other than the architecture view SHALL accept zero packages.
- Q8 `docs gen --emit-specs <dir>` SHALL write each generated diagram as JSON that `docs lint` accepts (hand-written views with `--hand`).

## Scenarios

- S1 (Q1) WHEN `.sdd.yaml` has `docs.exclude: ["legacy/**"]` and `legacy/x/main.go` is under a `go.mod` THEN the architecture view has no `legacy/x` node.
- S2 (Q1) WHEN a Go file sits under no `go.mod` THEN it is left out and `docs gen` prints one warning naming the count.
- S3 (Q2) WHEN the only Go is outside any `go.mod` and the repo has no other scanned language THEN there is no `architecture.md`, `docs status` prints no "of 1" line, and gen exits 0.
- S4 (Q3) WHEN the repo is one Go module with one package THEN `architecture.md` exists with one node.
- S5 (Q4) WHEN two `.csproj` files, one with a `ProjectReference` to the other, are in the repo THEN the page shows two nodes and one edge, with the finder line `imports`.
- S6 (Q4) WHEN the binary is built with `CGO_ENABLED=0` THEN the C# and TS scans give the same result.
- S7 (Q5) WHEN `workflow.md` is generated THEN a test resolves every relative link and anchor in it, and each flow heading is unique.
- S8 (Q5) WHEN `.claude/skills/sdd-propose/SKILL.md` exists and `src/core/change.go` does not THEN the skill node shows the first as its Source and the Go node shows none.
- S9 (Q6) WHEN the archive diagram is generated THEN it shows the tracker comment or close, the In Review move when `tracker.review_status` is set, and `tracker land` after the merge.
- S10 (Q6) WHEN the archive commands diagram is generated THEN it names `change run-validate`, `constitution show`, `tracker outbox` and `tracker land`, each a command in the CLI usage.
- S11 (Q7) WHEN a change folder exists but has no `change.sdd.md`, or its manifest has no scenarios, THEN `docs gen --change <slug>` exits 0 and warns what to add to `change.sdd.md`.
- S12 (Q7) WHEN no change folder has that slug THEN `docs gen --change <slug>` exits non-zero.
- S13 (Q8) WHEN `docs gen --emit-specs dir` has run THEN every file `dir/<view>__<id>.json` passes `qrtx docs lint`, with `--hand` for the files of hand-written views.
- S14 (Q1) WHEN `docs.exclude` names a `.cs`, `.ts`, `.py` or `.rs` path THEN that path is not in the architecture view.
- S15 (Q9) WHEN the repo has no first-party package THEN the BDD view, components view and `docs status --graph` still run and report zero packages.
- S16 (Q3) WHEN a Go package has a 90-character path THEN its node id and asset name are at most 56 characters and unique.
- S17 (Q4) WHEN a language holds under 10% of the code files (and under 3 files) THEN its packages are left out of the architecture view and `docs gen` warns which language and how many files.

## Decisions

- D1 `docs.exclude` is a list of globs relative to the repo root, with `**`. Rejected: honoring `.gitignore` because the vendored sample is checked in.
- D2 A Go directory under no `go.mod` is not first-party, which removes the old fallback that showed every directory when the repo has no `go.mod`, and there is no minimum package count. Rejected: "fewer than 2 packages skips the page" because it would break single-package Go CLIs.
- D3 Default skips grow only by `third_party` and `bower_components`. Rejected: `packages`, `plugins`, `external` because JS monorepos keep first-party code there; sharing `domainSkipDirs` because it would change qrtx's own output.
- D4 Non-Go languages use regex and XML, never tree-sitter. Rejected: reusing `codeindex_treesitter.go` because it is `//go:build cgo` and `go install` on Windows is often without cgo.
- D5 Languages in this change: C#, then JS/TS, Python, Rust. Rejected: Java and Kotlin because the request names none.
- D6 For non-Go languages the flows come from import edges, and the finder line says `imports`. Rejected: call graphs because they need a compiler per language.
- D7 The fs driver gets page-relative links (`../../assets/...`, `workflow.md#...`) and other drivers keep wiki-root links. Rejected: one style for all because `wiki/fs` stores `pages/generated/` and `assets/generated/` apart while a plugin driver may resolve from the wiki root.
- D8 Duplicate headings are fixed by distinct flow titles in the sub-diagrams. Rejected: `-1` suffix anchors because renderers differ on them.
- D9 The skill file is the truth for the archive flow. Rejected: the bug report's wording because it summarizes the skill.
- D11 A language below 10% of the code files, or under 3 files, is left out of the architecture view with a warning. Rejected: reading every language found because a Go repo with a few Python scripts or a `package.json` would change its own architecture page, and tooling would sit beside the real system.
- D10 This is one change in four phases, the user's choice. Rejected: a separate change for languages because the user chose one.

## Risks

- A wrong first-party rule hides real Go code in a repo with no `go.mod` at the root → the warning names the count and `docs.exclude` is not needed to include; a repo with `go.mod` below the root is found by `findGoModules`.
- Regex import scans miss edges → the page says `imports` as its finder, and a missing edge shows as no arrow, never a wrong one.
- Link style differs by wiki driver → D7 limits the new style to fs, and a link test runs on fs output.

Deploy: n/a (a CLI binary and its generated files; no data format changes).

Rollback: n/a (nothing persists beyond regenerated docs; re-run `docs gen` with the previous binary).

## Observed

- Repro, scratch repo (`.../scratchpad/fx`: `src/Web/A.cs` and `Content/plugins/jQuery-File-Upload/server/gae-go/app/main.go`, no `go.mod`), `qrtx docs gen --no-llm` exits 0 and writes `docs/wiki/assets/generated/code_content_plugins_jquery_file_upload_server_gae_go_app.svg`; `qrtx docs status` prints `Go packages with a contract: 0 of 1`.
- `qrtx docs gen --change nope --no-llm` prints `qrtx: bdd view of nope: file does not exist`.
- `src/core/docs_arch.go:84-92` skips only dot-dirs, `vendor`, `node_modules`, `testdata`; `src/core/docs_arch.go:209` returns `ErrNoComponents` only for zero packages; `src/core/docs_config.go:15` `DocsConfig` has `Wiki`, `Callgraph`, `LLM`.
- Generated `workflow.md` in that repo: `![...](assets/generated/workflow__propose.svg)` (line 43), `[/sdd-apply](generated/workflow.md#apply-the-commands)` (line 58), `#### Propose a change` at lines 18 and 125 and `#### Apply the accepted phases` twice, Source cells `src/core/skills/sdd-propose/SKILL.md`; the anchors `#apply-the-commands` match the heading `### Apply: the commands` in this generator, so only paths and duplicates are broken here.
- `src/core/wiki/fs/fs.go:22` stores `assets` apart from `pages`; `src/core/docs_gen.go:196-236` and `src/core/docs_links.go:367,400,404` write the links.
- `src/core/docs_workflow.go` `archive` flow ends `wiki -> tracker: the issue is closed and commented`; `src/core/skills/sdd-archive/SKILL.md` step 7 says archive comments or closes the issue, moves it to In Review when `tracker.review_status` is set, and `qrtx tracker land` finishes it.
- `src/core/docs_spec.go:18` `MaxSpecNodes = 12`; `archive_steps` has 4 nodes, `workflow` has 11.
- `src/core/codeindex_treesitter.go` starts with `//go:build cgo`; `src/core/codeindex_lang.go` has `langFamily`, `jsImportRE`, `pyImportRE`, `rsUseRE`, `loadTSAliases`.
- `src/core/docs_bdd.go:199` `readChangeText` returns the read error as is; `src/core/cli/docs.go:27` `docs lint` reads a spec file or stdin.
- Not reproduced: the report's Windows run and its type-checked finder failure; the scratch repo ran on macOS.

## Assumptions

- The user's version of qrtx may differ from this tree; the duplicate headings and path problems reproduce here, the anchor mismatch does not.
- A C# package is a directory holding a `.csproj`; a directory of `.cs` files below none is one package of its own, and one below a `.csproj` belongs to it.
- `docs.exclude` applies to every language.

## Non-goals

- Call-graph flows for non-Go languages.
- Java, Kotlin and other languages.
- A `.gitignore`-based skip.
- Changing how the HTML pages in `docs/generated/` look.

## Deferred

## Tasks

### Phase exclude, first-party rule and small fixes
{: id="phase-01" status="accepted" file="phases/01-exclude-and-small-fixes.md"}

### Phase archive flow matches sdd-archive
{: id="phase-02" status="accepted" file="phases/02-archive-flow.md"}

### Phase workflow page links and sources
{: id="phase-03" status="accepted" file="phases/03-workflow-links.md"}

### Phase other languages
{: id="phase-04" status="accepted" file="phases/04-languages.md"}

## Validate

- [ ] V1.1 `go test ./src/core/ -run 'TestScanExclude|TestScanOutsideModule|TestDocsGenNoArch|TestDocsGenSinglePackage|TestDocNodeIDLength|TestScanZeroPackages' -count=1` covers S1,S2,S3,S4,S15,S16
- [ ] V1.2 `go test ./src/core/ ./src/core/cli/ -run 'TestDocsGenChangeNoBDD|TestDocsGenEmitSpecs' -count=1` covers S11,S12,S13
- [ ] V2.1 `go test ./src/core/ ./src/core/cli/ -run 'TestWorkflowArchiveMatchesSkill|TestWorkflowCommands' -count=1` covers S9,S10
- [ ] V3.1 `go test ./src/core/ -run 'TestWorkflowLinksResolve|TestWorkflowSourcesInRepo' -count=1` covers S7,S8
- [ ] V4.1 `CGO_ENABLED=0 go test ./src/core/ -run 'TestScanCSharp|TestScanJSImports|TestScanNoCgo|TestScanExcludeLangs|TestScanMinorLanguage' -count=1` covers S5,S6,S14,S17

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/docs-gen-foreign-repos` and passes `finish-propose` before code.
- C2 Rule 2: plan, code and archive in one PR → task 4.4 archives on the same branch before the PR.
- C3 Rule 3: Validate lines are targeted → every Validate line is a `-run` filter on one or two packages.
- C4 Rule 4: Agents edit with the Edit tool → tasks edit with the Edit tool and run tests as separate commands.
- C5 Rule 5: Long test runs go in the background → task 4.4 runs the package-wide test in the background.
- C6 Rule 6: Leave no empty or useless folders → the scratch fixtures live in `t.TempDir()`, and no worktree is left.
- C7 Rule 7: One go-ahead per change → one go-ahead covers all four phases, scope, push and PR.

## Review

- R1 Q2,S3 other scan callers treat an error as fatal, so a repo with no first-party Go fails the BDD view → only `archViewNamed` returns `ErrNoComponents`; Q9, S15 and task 1.2 make the other callers accept zero packages.
- R2 S2 the warning could be lost with the error → not a conflict because `BuildArchViewWith` keeps the warnings and `docs_gen.go` keeps `out.Arch` on `ErrNoComponents`.
- R3 task 2.1 a tracker-to-tracker step → not a conflict because lint has no rule against `From == To` in a flow.
- R4 S13,Q8 hand-written specs use larger limits and ids repeat across changes → files are `<view>__<id>.json` and hand views lint with `--hand` (S13, task 1.5).
- R5 V4.1,S6 the cgo-off test had no env → V4.1 and tasks 4.2 and 4.3 set `CGO_ENABLED=0`.
- R6 C2 no archive task → task 4.4 archives.
- R7 C5 no background run → task 4.4 runs the package-wide test in the background.
- R8 M3,A2 `docs.exclude` not applied to other languages → tasks 4.2 and 4.3 apply it, S14 covers it.
- R9 M2,4.2 `.cs`-only directories → M2 and task 4.2 agree: a `.cs`-only directory below no `.csproj` is a package.
- R10 Q6,S10 `tracker outbox` missing → S10 and task 2.2 add it.
- R11 A5 `change propose-context` → not a conflict because the skill names it only as the command the next run shows.
- R12 Q7,S11 a zero-scenario change is already skipped → S11 and task 1.4 cover a folder with no `change.sdd.md`, the case that fails today.
- R13 task 1.2 `docs status` never sees `ErrNoComponents` → task 1.2 skips the package line when stored `Packages` is 0.
- R14 D2 removes the no-`go.mod` fallback → D2 and task 1.1 say so.
- R15 task 1.3 covered S3 by mistake → S16 covers the id cap.
- R16 `--emit-specs` placement → not a conflict because it goes on `runDocsGen`, not the preview path.
- R17 D7,task 3.2 the driver did not reach the link builder → task 3.2 passes the driver name from `GenerateDocsWith`.
- R18 node limit → not a conflict because the workflow spec has 12 nodes and `archive_steps` 8, both within 12.
- R19 C7 → not a conflict because it omits the void clauses without contradicting them.
- R20 C1,C3,C4,C6 → not a conflict because the plan meets each.
- R21 K1,K2,DP,RB,M1 → not a conflict because they match `findGoModules`, D6 and the packet.
