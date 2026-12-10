```change
name: test-evidence
status: complete
packages: []
issues: ["kaneo:lfutvrj6d2a9wy3hgurofi9y"]
```

## Why

`qrtx docs features` writes `features/<slug>.feature` with each scenario tagged `@S<n> @Q<n>`, but nothing records whether a scenario's check passed, or keeps a screenshot of it. A reader of the product wiki, or an auditor, cannot go from a requirement to a scenario to a result. The product plan names that traceability report as the strongest buyer pitch. This change makes the evidence exist, as small deterministic files committed in git beside the change that owns the scenario. Joining it to the `.feature` files and the wiki is the later `wiki-evidence-links`; this change gives that change a stable `qrtx evidence list --json` to read.

## User request

{: id="user-request"}
Record test results and screenshots per scenario so they can later be joined to the `.feature` files and the wiki. Decided in the thread (2026-12-09): the evidence is committed as files in git, not stored in the tracker; a new command writes it (not only `run-validate`); screenshots are in this change, attached by path with a size cap.

Tracker: `kaneo:lfutvrj6d2a9wy3hgurofi9y`

## Acceptance

- `qrtx evidence record --change <slug> --scenario S<n> -- <command>` runs the command and leaves one small JSON file per named scenario in the change, saying pass or fail, the command, its exit status and the commit it ran against.
- `run-validate` writes the same file for each line it runs that says `covers S<n>`.
- `qrtx evidence attach --change <slug> --scenario S<n> --file <image>` stores a screenshot with the scenario, refuses a file over the size cap or that is not an image, and is a no-op when repeated.
- `qrtx evidence list [--change <slug>] [--json]` shows each scenario's result, whether its text changed since the evidence was recorded, and its screenshots, for every active change, or for one change named with `--change`, active or archived.
- Recording twice with the same command, result, commit and tree state leaves the file byte-identical; the file never holds command output, a time, or the value of an `NAME=value` prefix.
- Nothing else changes: `finish-apply` does not require evidence, and a change without evidence behaves as before.

## Requirements

- Q1 `evidence record` SHALL run the command and write one deterministic file per named scenario, with the result taken from the exit status, and exit non-zero, naming the command's status, when the command fails.
- Q2 `evidence record` SHALL refuse, writing nothing, a scenario the change does not have, a change that does not exist, an empty command and a command `run-validate` would not run.
- Q3 `run-validate` SHALL record evidence for each line it runs that covers a scenario, including a failing line, and SHALL record nothing for a skipped, ticked or uncovered line.
- Q4 Recording again SHALL leave a file byte-identical when the command, result, base commit, `dirty` flag, line id and scenario hash are the same, and SHALL keep the screenshots already attached.
- Q5 `evidence attach` SHALL store an image content-addressed under the scenario, enforce the size cap and the image type by content, and be idempotent.
- Q6 `evidence list` SHALL report per scenario its result, staleness and screenshots, in a stable JSON form, for every active change and, when named, an archived one.
- Q7 Evidence SHALL stay with its change when the change is archived.
- Q8 A change with no evidence SHALL behave exactly as before.
- Q9 `evidence record` and `attach` SHALL leave a file unchanged that is unreadable or from a newer schema, and `list` SHALL report it instead of failing.
- Q10 `evidence record` SHALL NOT store the value of a leading `NAME=value` assignment of the command.

## Scenarios

- S1 (Q1) WHEN `qrtx evidence record --change c --scenario S1 -- go test ./x -run T` runs a command that exits 0 THEN `sdd/changes/c/evidence/S1.json` exists with `"result": "pass"`, the command, `"exit": 0`, the base commit and a `dirty` flag, holds no output text and no time, and the command exits 0.
- S2 (Q1) WHEN the command exits 3 THEN `S1.json` says `"result": "fail"` and `"exit": 3`, and `qrtx evidence record` exits non-zero.
- S3 (Q1) WHEN `--scenario S1,S2` is given THEN both files are written, each listing the requirements of its own scenario.
- S4 (Q2) WHEN the scenario id is not in the change, or the change does not exist, or nothing follows `--` THEN the command exits non-zero, names the problem and writes no file.
- S5 (Q2) WHEN the command is not allowlisted for `run-validate` THEN `evidence record` refuses it the same way and writes no file.
- S6 (Q3) WHEN `run-validate` runs an unchecked line that says `covers S1` THEN `S1.json` is written; a failing line writes `fail` and `run-validate` still fails; a `manual:` line or a line with no `covers` writes nothing.
- S7 (Q3) WHEN a Validate line is already ticked THEN `run-validate` runs nothing and writes nothing, and `evidence record` is the way to record it.
- S8 (Q4) WHEN the same command is recorded again at the same commit and tree state with the same exit THEN the file is byte-identical; WHEN the scenario has screenshots THEN they are still listed after a record.
- S9 (Q6) WHEN the WHEN or THEN text of a scenario is edited after its evidence was recorded THEN `evidence list` marks that scenario stale.
- S10 (Q5) WHEN `evidence attach --scenario S1 --file shot.png` is given a PNG under the cap THEN the file is copied to `evidence/S1/<12 hex of its sha256>.png` and listed in `S1.json` with its sha256, byte count and note, and attaching it again changes nothing.
- S11 (Q5) WHEN the file is over the cap (2 MiB, or `evidence_max_bytes` in `.sdd.yaml`), or its content is not PNG, JPEG, GIF or WebP even though its name ends `.png` THEN `attach` exits non-zero naming the size and cap or the detected type, and writes nothing.
- S12 (Q6) WHEN `evidence list --change c` runs THEN each scenario shows `pass`, `fail` or `none`, `stale` and its screenshot count, and `--json` gives the same fields under a `schema` field.
- S13 (Q7) WHEN a change with evidence is archived THEN `sdd/changes/archive/<date>-c/evidence/S1.json` exists and `evidence list --change c` still reads it.
- S14 (Q8) WHEN a change has no `evidence/` folder and no Validate line that covers a scenario THEN `finish-apply`, `run-validate`, `archive`, `change verify` and `change lint-active` behave as before and create no file; WHEN a change has an `evidence/` folder THEN `change verify` and `change lint-active` still pass.
- S15 (Q9) WHEN an evidence file is not valid JSON or has a newer `schema` THEN `list` reports it as unreadable and `record` and `attach` exit non-zero and leave it unchanged.
- S16 (Q10) WHEN the command is `TOKEN=abc go test ./x` THEN the stored `command` is `TOKEN=<value> go test ./x` and the file holds no `abc`.

## Decisions

- D1 The recorder is its own command, and `run-validate` reuses its writer. Rejected: recording only from `run-validate`, because it skips ticked lines and both changes archived on 2026-12-09 ran it with `ran=0`, so it would have recorded nothing for them.
- D2 Evidence lives under `sdd/changes/<slug>/evidence/`. Rejected: a top-level `evidence/` beside `features/`, because it does not move with the change on archive (`os.Rename` of the folder) and nothing would tie it to the plan that owns the scenario.
- D3 One JSON file per scenario, `S<n>.json`, replaced by the latest run, with older runs in git history. Rejected: one shared file or an append-only log, because two pull requests would conflict on it and it grows without bound.
- D4 The file holds the command, exit status, base commit, a `dirty` flag, the Validate line id (set by `run-validate`, or by `--line` on `evidence record`), and a hash of the scenario text; it holds no output and no time. Rejected: an output tail or a timestamp, because they change on every run and output can carry a credential into a commit (Rule 8).
- D5 `base` is `HEAD` when the command ran and `dirty` says whether the tree had uncommitted changes outside the whole folder `sdd/changes/<slug>/`. Rejected: counting the plan files, because the plan stays uncommitted until its code is ready (Rule 2), so `dirty` would be true on every record and carry no information; and refusing to record on a dirty tree, because `sdd-apply` always runs with uncommitted work.
- D12 The stored command has the value of each leading `NAME=value` assignment replaced by `<value>`, so `TOKEN=abc go test ./x` is stored as `TOKEN=<value> go test ./x`. `allowedValidateCommand` lets such an assignment through, so without this a credential passed that way would be committed. Rejected: refusing every command with an assignment, because Validate lines legitimately use one (`QRTX_REPO=… go run …`); and storing the command as given. A credential in an argument (`--token abc`) is not caught; the Risks name it.
- D6 Staleness is the sha256 of the scenario's WHEN and THEN text compared with the one recorded. Rejected: comparing commits, because every later commit would make all evidence stale.
- D7 `evidence record` uses `run-validate`'s allowlist (`allowedValidateCommand`, with `validate_allow` and the `QRTX_RUN_VALIDATE=1` escape). Rejected: running any typed command, because an agent calls this command and the allowlist is the rule that bounds what an agent may run.
- D8 Screenshots are copied to `evidence/<S>/<12 hex of sha256>.<ext>`, accept only PNG, JPEG, GIF and WebP by detected content and a readable header (the decoder reads its size, or the WebP container length fits), and are capped at 2 MiB (`evidence_max_bytes` in `.sdd.yaml`). Rejected: SVG, because it can carry script; trusting the file extension; and Git LFS or external storage, which the user did not ask for.
- D9 `qrtx evidence list --json` is the read contract for `wiki-evidence-links`. Rejected: that change reading the files directly, because the layout would then be a public format.
- D10 `finish-apply` does not require evidence. Rejected: a gate, because it is a product the user did not name.
- D11 The command is `qrtx evidence` with `record`, `attach` and `list`. Rejected: putting them under `qrtx change`, because `change` subcommands take a `--change` slug of an active change and `list` also reads archived ones.

## Risks

- A command typed after `--` holds a credential as an argument (`--token abc`) → a leading `NAME=value` is redacted (D12); an argument value is stored as given, exactly as a Validate line holds it. The docs say to pass a credential by reference (Rule 8), and the `secrets` workflow scans every committed record. That is a check, not a guarantee.
- A screenshot shows a secret or personal data and gitleaks cannot read images → the docs say to review an image before committing it; image content is a Non-goal, not scanned.
- Repeated screenshots grow the repository → the 2 MiB cap and the content-addressed name (no duplicates); Git LFS is a Non-goal.
- The `commit` named in a record is the parent of the commit that carries it → `dirty` says so; the field is `base`, not `commit`, and the docs say what it means.
- An older `qrtx` meets an `evidence/` folder → it reads only the files it knows (`change.sdd.md`, `phases/`, `diagrams/`); task 1.6 runs `change verify` and `lint-active` on a change that has an `evidence/` folder.

Deploy: n/a (a new command and new files; nothing persists that an older binary must read; ship the binary and the docs together).

Rollback: n/a (revert the commit; committed evidence files stay as inert JSON and images that nothing else reads).

## Observed

- `src/core/finish.go:159-208` `RunValidateTasks` executes only Validate lines that are still unchecked (`if box.done { continue }`), passes the command's output to the terminal, and keeps no result. Both changes archived on 2026-12-09 (`secrets-sdd-prs`, `gherkin-docs-current`) printed `run-validate: OK (...) ran=0 skipped=0`, because their lines were run by hand and ticked first.
- `src/core/finish.go:257-260` `allowedValidateCommand(cmd, escape, extra)` is the allowlist; `RunValidateEnv` and `RepoConfig.ValidateAllow` (`src/core/repoconfig.go:20`) feed it.
- `src/core/docs_bdd.go:22` `coversRE` parses `covers S<n>` and `ParseScenarios` (`:55-60`) reads `- S<n> (Q<n>) WHEN … THEN …`; a second parser is not written.
- `src/core/docs_features.go:34-49` tags each exported scenario `@S<n>` plus one `@Q<n>` per requirement; `:115` `writeFileAtomic` writes a file atomically and is reused.
- `src/core/living.go:55-68` `behaviourBlock` writes archived Behaviour lines as `<slug>/<the whole bullet>` (`- %s/%s`); the `evidence list --json` key `<slug>/S<n>` is the same slug prefix with the scenario id alone, a new form that this change defines.
- `src/core/change.go:338-380` `ArchiveChange` does `os.Rename(src, dest)` (line 380) of the whole folder to `archive/<date>-<slug>`, so a file under the change folder moves with it (Q7 is already true; a test is all that is needed).
- `src/core/docs_handspec.go:25-42` `findChangeDir` returns the active folder or the newest archived copy by the glob `archive/*-<slug>`.
- `src/core/diffcheck.go:220-221` exempts paths under `sdd/` from the diff check, so evidence files do not need to be named by a task.
- Code that reads inside a change folder reads only known names: `taskFiles` (`src/core/change.go:181`) `phases/*.md`, `src/core/docs_links.go:168` and `docs_handspec.go:60` `diagrams/*.json`, `src/core/docs_queue.go:207` `change.sdd.md`; `ListChanges` lists only top-level folders with a `change.sdd.md`. The whole-repository scanners skip `sdd` or read only code extensions. So an `evidence/` folder of `.json` and images is not read by them (second reader's check).
- `src/core/finish.go:257-275` `allowedValidateCommand` strips leading `NAME=value` assignments before its prefix check, so a command with an inline credential is allowed.
- `src/core/cli/cli.go:220` `runChange` is the dispatch for `qrtx change …`; a new top-level `evidence` command is added beside it.
- `src/core/diffcheck.go:28` `gitOut` runs git with `--no-optional-locks` and is reused for `rev-parse` and `status`.
- Nothing in the repo produces a screenshot (`git grep -i screenshot -- src ':!*_test.go'` finds only prompt text); screenshots come from a downstream project.
- `docs/tracker-protocol.md` ("Gherkin export and evidence tags") says evidence is still planned; `docs/testing.md` lists the test layers; `docs/config.md:9` lists `.sdd.yaml` keys and README.md:108 shows them.

## Assumptions

- Evidence is committed as files in git (the user's decision); it is not stored in the tracker.
- The scenario ids in a change are unique, so `S<n>.json` is a safe name (`BuildFeature` already skips a duplicate id).
- `bash -lc` runs the command the same way as in `run-validate`, with the repository root as the working directory.
- A 2 MiB cap fits a typical screenshot; the number is a default the user can change in `.sdd.yaml`.

## Non-goals

- Joining evidence to `.feature` files or the wiki (`wiki-evidence-links`).
- Producing screenshots, or driving a browser.
- Scanning image content for secrets, Git LFS, or storing evidence outside git.
- A `finish-apply` gate that requires evidence.
- Recording command output or timing.

## Deferred

- `wiki-evidence-links`: join `features/<slug>.feature` scenarios to the evidence files through `qrtx evidence list --json` (own slug).

## Tasks

### Phase evidence recorder, run-validate and list
{: id="phase-01" status="accepted" file="phases/01-recorder.md"}

### Phase screenshots
{: id="phase-02" status="accepted" file="phases/02-screenshots.md"}

### Phase docs and changelog
{: id="phase-03" status="accepted" file="phases/03-docs.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestEvidenceFile|TestEvidenceRecord' -count=1` covers S1,S2,S3,S4,S5,S8,S15,S16
- [x] V1.2 `go test ./src/core -run 'TestRunValidateEvidence' -count=1` covers S6,S7,S14
- [x] V1.3 `go test ./src/core -run 'TestEvidenceList|TestEvidenceArchive' -count=1` covers S9,S12,S13
- [x] V1.4 `go test ./src/core/cli -run 'TestEvidenceCLI' -count=1` covers S1,S2,S4,S10,S11,S12
- [x] V1.5 `go test ./src/core -run 'TestEvidenceAttach|TestEvidenceFolderIgnored' -count=1` covers S10,S11,S14

## Constitution

- C1 Rule 1 → this is the change plan, written with `qrtx change` and `finish-propose`.
- C2 Rule 2 → plan, code and archive go in one pull request; the plan stays uncommitted until its code is ready.
- C3 Rule 3 → every Validate line is a targeted `-run` filter or one package; none runs `go test ./...`.
- C4 Rule 4 → the plan and the code are edited with the Edit and Write tools, never chained with a test, commit or push.
- C5 Rule 5 → the test filters are short; a longer run goes in the background.
- C6 Rule 6 → the worktree `qrtx-test-evidence` is removed after the merge, after changing directory out of it, and `git worktree list` is checked.
- C7 Rule 7 → one go-ahead covers scope, the implementation session, push, the pull request and accepting every phase; it has not been given yet.
- C9 Rule 9 → `pr_sync` is not set in `.sdd.yaml`, so the rule does not apply; the branch was rebased onto `origin/main` before the push anyway.
- C8 Rule 8 → the record stores a command as a Validate line does and no output or credential value; D4 and the Risks name what the scanner does and does not cover.

## Review

- R1 S14, S6, Q8, task 1.4 → run-validate writing a file for a `covers` line contradicts "creates no file" → fixed: S14 now says no folder and no covering line.
- R2 D5, C2, K4 → plan files are uncommitted during apply, so `dirty` would always be true → fixed: D5 excludes the whole `sdd/changes/<slug>/` folder.
- R3 Q4, S8, D4, task 1.2 → byte-identical needs more than the same commit → fixed: Q4, S8 and the Acceptance bullet name command, result, base, dirty, line and scenario hash.
- R4 D4, task 1.3 → `--line` was in the command but not in D4 → fixed: D4 says `run-validate` or `--line` sets it.
- R5 K5, V1.5, task 1.6 → a folder-present case was untested → fixed: task 1.6 and S14 cover it with `TestEvidenceFolderIgnored`.
- R6 verify lines → tasks did not say they create the tests → fixed: each task names the test it creates; tasks 3.1-3.3 are marked as doc checks.
- R7 V1.4, S12, tasks 1.3, 1.5 → no CLI task covered `list` → fixed: task 1.5 adds the `list` command and a CLI test, and covers S12.
- R8 C8, K1, D7, task 1.2 → `allowedValidateCommand` allows `TOKEN=abc go test`, so a credential would be committed → fixed: D12, Q10 and S16 redact a leading assignment's value; an argument value is named in Risks.
- R9 A4, Q6, task 1.5 → default `list` scope was active changes only → fixed: Acceptance and Q6 say active by default, archived when named.
- R10 Observed (living.go) → archive writes `<slug>/<whole bullet>`, not `<slug>/S<n>` → fixed: Observed says `<slug>/S<n>` is a new form this change defines.
- R11 uncited-writer (`sdd/changes` users, D2, D9) → not a conflict because D2 and D9 still hold: none of those files reads inside a change folder beyond `phases/`, `diagrams/` and `change.sdd.md`, and whole-repository scanners skip `sdd` or read only code extensions (Observed); `ListChanges`, `roadmap.go` and `smoke.go` only list, write phase files or make the folder.
- R12 Observed (finish.go, docs_bdd.go, change.go, docs_handspec.go, diffcheck.go) → true; line references drifted → fixed: references updated.
- R13 D7, S5, S7, D1, key form vs file name → not a conflict because `QRTX_RUN_VALIDATE` is `EnvRunValidate`, S7 and D1 agree, and the file sits inside its slug's folder.
- R14 C1-C7 → not a conflict because each matches its rule; Rule 6 holds because `evidence/` is created only on write.
