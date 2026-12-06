```change
name: code-hits-compression
status: complete
packages: []
```

## Why

The last change deferred from `persistent-code-index` and `file-symbol-graph` was `code-hit-compression`: "compress `code_hits` snippets to a word budget". Before building it, this change checked what there is to compress, and the answer is nothing: `propose-context` prints no snippet. The change closes the item and records why, so it is not planned a third time.

## User request

{: id="user-request"}
"Build native retrieval into qrtx instead of token-reducer, as separate changes", the last being snippet compression to a word budget, measured end to end (output tokens, and the edited file staying in the top 3 of `rank_bench`). After the finding below, the requester chose to close the item as "nothing to compress" and to write the decision where it will be found.

## Acceptance

- The decision and its numbers are in an archived plan, in `docs/embedding.md` and in a changelog fragment.
- No code changes: `CodeHit`, `collectCodeHits`, `propose-context` output and its `--json` golden are untouched.

## Requirements

- Q1 The repository SHALL record that snippet compression was closed, why, and what reopens it.

## Scenarios

- S1 (Q1) WHEN a reader looks for snippet compression in `docs/embedding.md` THEN they find that it was closed, the reason, and a pointer to the archived plan `2026-12-06-code-hits-compression`.
- S2 (Q1) WHEN a release is cut THEN `changelog.d/code-hits-compression.md` folds into Unreleased with the same statement.

## Decisions

- D1 Close the item with no code. Rejected: compressing the existing hits, because a hit is a path, a line number and a one-word source tag (the path is the only variable part, and it is what the agent needs to open the file), so nothing is left to cut.
- D2 Do not add a `snippet` field to `CodeHit` so that there is something to compress. Rejected: a word-budgeted snippet, because a snippet only adds to what qrtx outputs, and the pre-registered rule measures only that side ("go if end-to-end tokens do not rise"), so it is a stop before it runs; the read saving is outside qrtx (see Assumptions) and is what D3 asks to be shown; and because a field that changes only what is printed cannot move the `rank_bench` top 3, so that half of the rule always passes and says nothing. A rule whose verdict is known before measuring is not a pre-registration, and a past routing change was removed after a +46.6% regression that ratio alone did not show.
- D3 Reopen when either holds: `propose-context` prints file contents (code lines) for a hit, or someone shows that the file reads a snippet saves cost more tokens than the snippet adds to the output (an outside measurement on real requests, with a stated count of the reads it replaces, supplied by whoever proposes reopening). Until then the item stays closed. Rejected: building it now and measuring later, because the measurement qrtx can make has a known outcome (D2).
- D4 This change has no code, so its plan and archive travel together in one PR, and Rule 2 asks for nothing more. Rejected: pushing the plan alone first, because the documentation lines and the archive are the whole result.

## Risks

- The reopen condition in D3 is recorded, not monitored, so nobody may check it → it is written in `docs/embedding.md`, where `CodeIndex` and the other retrieval notes live, and anyone proposing snippets meets it there.

Deploy: n/a (documentation only)

Rollback: n/a (`git revert` of the documentation lines)

## Observed

- `src/core/propose_score.go:18` (`CodeHit`): the fields are `Path`, `Line` and `Source`; there is no text field.
- `src/core/propose_context.go:371` (`WriteProposeContextHuman`): prints each hit as `path:line source`.
- Measured 2026-12-06 on a stub change (`qrtx change propose-context --change code-hits-compression --json`): `code_hits` is 62 of 959 bytes of the JSON; the human output is about 122 words, of which the three hits are about 5.
- The deferred item came from `sdd/changes/archive/2026-12-03-persistent-code-index/change.sdd.md` ("compress `code_hits` snippets to a word budget; the riskiest for quality, measured against cited lines, not file recall") and was carried by `2026-12-06-file-symbol-graph`.
- Shipped retrieval changes this closes out: stored SQLite index, file reference graph (`stop`), neighbours (`off`), Rule 2 reword.

## Assumptions

- Agents read the hit files themselves after propose-context; no part of qrtx reads them on their behalf, so the read saving cannot be measured inside qrtx today.

## Non-goals

- Any change to `CodeHit`, the ranker, the index or Aurora's `sddadapters.CodeIndex`.

## Deferred

- `local-embeddings`

## Tasks

- [x] 1.1 Add one sentence closing snippet compression, with the reason, the reopen condition and the archived plan, at the end of the `RankedIndex` section of `docs/embedding.md`. verify: `grep -n 'code-hits-compression' docs/embedding.md` covers S1
- [x] 1.2 Add `changelog.d/code-hits-compression.md` with a `### Changed` entry. verify: `grep -n 'code-hits-compression' changelog.d/code-hits-compression.md` covers S2

## Validate

- [x] V1.1 grep -n 'code-hits-compression' docs/embedding.md covers S1
- [x] V1.2 grep -n 'code-hits-compression' changelog.d/code-hits-compression.md covers S2

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/code-hits-compression/` and passes `finish-propose` before the documentation lines change.
- C2 Rule 2: plan, code and archive in one PR → the plan, the documentation lines and the archive go in the first push.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 grep one slug in one file each.
- C4 Rule 4: edits use the Edit tool and never chain with a test, commit or push → each task edits with the Edit or Write tool and checks in a separate command.
- C5 Rule 5: long runs go in the background → None: no long run.
- C6 Rule 6: leave no useless folders → the worktree `../sdd-code-hits-compression` is removed once the branch lands.

## Review

- R1 D1 "about 10 characters of data per file" understated the path, which is unbounded → D1 now says path, line number and one-word source tag.
- R2 D2,D3 "a snippet only adds output tokens" against a reopen on read saving → D2 now says the rule measures only qrtx's output and the read saving is outside qrtx, which D3 asks to be shown.
- R3 K1,D3 "never checked" against a condition nobody measures → the risk says recorded, not monitored; D3 says whoever proposes reopening supplies the outside measurement.
- R4 D3 "source text" read as the `Source` field → D3 says file contents (code lines); D1 says source tag.
- R5 C1,C2,D4 order of plan, docs and archive → not a conflict because all go in the first push.
- R6 C3,C5,C6,A2 → not a conflict: V1.1 and V1.2 are one slug in one file each, C5 has no long run, C6 names this worktree, A2 matches the untouched code.
