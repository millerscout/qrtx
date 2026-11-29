```change
name: disable-windows-ci
status: complete
packages: []
```

## Why

The `test (windows-latest, go stable, cgo 0)` CI job fails now and then with `TestDaemonTwoRoots: daemon pid N still running after stop`. That turns pull requests red when they don't touch sync: PR #11 (help flags) and pushes #7 and #8 on main. Windows releases are being deferred, so a red Windows job blocks work without guarding anything shipped. Removing the job from the `ci` matrix keeps CI meaningful until Windows comes back. The Windows source files and the `windows:` test skips stay in place, so turning the job back on later is just re-adding one matrix entry.

## User request

After PR #11's only failure was the Windows job, the user decided to defer Windows releases and asked for the Windows CI job to be disabled.

## Acceptance

- CI on a pull request and on pushes to main runs no `windows-latest` job.
- The Linux and macOS test, race, fuzz and e2e jobs run as before.

## Requirements

- Q1 The `ci` workflow SHALL NOT run any job on `windows-latest`.
- Q2 The Linux and macOS jobs SHALL keep their current matrix and steps.
- Q3 The workflow SHALL say where the Windows entry went and how to restore it.

## Scenarios

- S1 (Q1) WHEN the non-comment lines of `.github/workflows/ci.yml` are searched for `windows-latest` THEN none match.
- S2 (Q2) WHEN the workflow is compared with `origin/main` THEN only the Windows `include` entry changed, to a comment.
- S3 (Q3) WHEN a reader opens the `test` matrix THEN a comment names the removed entry and the deferral.

## Decisions

- D1 Delete the `include` entry and leave a comment that shows the entry to restore. Keep the `core.autocrlf false` step: it does nothing on Linux and macOS, Windows needs it when it returns, and the restore comment names it. Rejected: `continue-on-error` on Windows, because the user asked to disable the job, and a red job that is allowed to fail still costs minutes and attention. Also rejected: skipping `TestDaemonTwoRoots` on Windows, because the cause is being fixed separately (`daemon-stop-latency`, planned on branch `fix-daemon-stop-race` and not merged yet) and other Windows-only failures would go unnoticed in the same way.
- D2 Keep the Windows source files (`*_windows.go`, `lock_windows_test.go`) and `skipOnWindows`. Rejected: removing them, because Windows is deferred, not dropped.

## Risks

- Windows-only regressions go unnoticed while the job is off, and `//go:build windows` files are not compiled in CI → the restore comment sits in the matrix and says to restore it before a Windows release. No workflow enforces that, because there is no release workflow yet.

Deploy: n/a (CI config only).

Rollback: restore the `include` entry from the comment.

## Observed

- `.github/workflows/ci.yml` `test` job: `matrix.os: [ubuntu-latest, macos-latest]` plus one `include` of `os: windows-latest, go: stable, cgo: "0"`. No other job and no other workflow (`nightly.yml`) uses Windows.
- PR #11 run 46278132275: every job passed except Windows, where only `TestDaemonTwoRoots` failed (`cli/daemon_test.go:58`).
- Main `ci` runs: #7 and #8 failed and #9 and #10 passed.
- `gh api repos/millerscout/qrtx/branches/main/protection` returns 404 `Branch not protected`, so no required check names the Windows job.

## Assumptions

- No release workflow builds Windows binaries (only `ci.yml` and `nightly.yml` exist), so there is no Windows release job to turn off.

## Non-goals

- Fixing `TestDaemonTwoRoots` (`daemon-stop-latency` owns that).
- Removing Windows support from the code.

## Deferred

- daemon-stop-latency: the daemon stop race behind the Windows failure.

## Tasks

- [x] 1.1 Replace the Windows `include` entry in `.github/workflows/ci.yml` with a comment that names the deferral and the entry to restore (D1). verify: `! grep -v '^\s*#' .github/workflows/ci.yml | grep -q windows-latest`. covers S1,S2,S3

## Validate

- [x] V1.1 `! grep -v '^\s*#' .github/workflows/ci.yml | grep -q windows-latest` covers S1
- [x] V1.2 `git diff origin/main -- .github/workflows/ci.yml` shows only the `include` block changed covers S2,S3

## Constitution

- C1 Rule 1 → planned here with `qrtx change new` and `finish-propose` before the edit, then applied and later archived with the same tool.

## Review

- R1 S2,D1 vs `.github/workflows/ci.yml:34-36` The `core.autocrlf` step exists only for Windows → D1 keeps it, and the restore comment names it.
- R2 S1 A commented-out entry still matches a plain grep → S1 and the checks look only at non-comment lines.
- R3 D1 `daemon-stop-latency` is not under `sdd/changes` on main → it is planned on the unmerged branch `fix-daemon-stop-race`, and D1 now says so.
- R4 Risks Nothing enforces the restore before a Windows release → the risk says so; the comment carries the reminder.
- R5 C1 → not a conflict because the qrtx tool and sdd file names are split on purpose.
- R6 A2,Q2 `ci.yml` e2e, race, fuzz → not a conflict because those jobs are already Linux and macOS only.
- R7 Deploy, Rollback → not a conflict because the `include` entry is self-contained and the autocrlf step stays (R1).
- R8 D2 `lock_windows_test.go:1` → not a conflict because D2 holds; Windows-only files going unchecked is covered in Risks.
