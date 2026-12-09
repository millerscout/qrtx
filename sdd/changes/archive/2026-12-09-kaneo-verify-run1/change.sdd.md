```change
name: kaneo-verify-run1
status: complete
packages: []
```

## Why

`kaneo-bearer-oidc-verify` shipped a runbook and an empty "Verified against" table. The first run is done, against the team's IAP-fronted sandbox Kaneo, and the table should say what it showed. The result also exposed a trap in the runbook: a deployment with a key-injecting proxy in front can pass the read-only check without Kaneo accepting the token, so the runbook needs a control step.

## User request

"Run the probe", then "Find version, record": run the bearer probe against the sandbox Kaneo and record the outcome and Kaneo version in the "Verified against" table in `docs/providers.md`, with the runbook fix in `examples/kaneo/README.md`.

## Acceptance

- The "Verified against" table in `docs/providers.md` has one row for Kaneo 2.50.0, route `helper`, date 2026-12-09, outcome `rejected`, with no real host, token, email or project id; a one-sentence note under the table gives the reason.
- The runbook in `examples/kaneo/README.md` tells a tester to send the same token to a route a key-injecting proxy forwards with the caller's own token (`/api/auth/get-session`), and its outcome table classes a passed read-only check whose control shows no user as `rejected`, not `accepted`.
- The "does not accept a token yet" and "no released Kaneo is known to meet it" wording is unchanged, because no `accepted` row exists.
- `sdd-wtbeau` stays open: it is the run against a Kaneo that does accept a token.

## Requirements

- Q1 The results table SHALL record this run as `rejected` for Kaneo 2.50.0, and a note under it SHALL give the reason in one sentence, using placeholders for anything that names a real host, user or project.
- Q2 The runbook SHALL name the control that separates Kaneo accepting a token from a proxy admitting it, and its outcome table SHALL have a row for a pass whose control shows no user.
- Q3 The docs wording about Kaneo not accepting tokens SHALL stay as it is.

## Scenarios

- S1 (Q1) WHEN a reader opens the "Verified against" table THEN it holds a row `2.50.0 | 2026-12-09 | helper | rejected` and no row says `accepted`.
- S2 (Q1) WHEN a reader greps the changed lines for a token, an email, or the real host and project id read from the tester's own `oidc.yaml` THEN there is none.
- S3 (Q2) WHEN a tester follows the runbook against a deployment whose proxy serves list routes with a shared key THEN the runbook's control (the same token on `/api/auth/get-session`) shows a 403 or no user, and the outcome table's new row tells the tester to record `rejected`, not `accepted`.
- S4 (Q3) WHEN a reader greps `docs/providers.md` and `examples/kaneo/README.md` for OIDC "accepts/supports" statements about Kaneo THEN each assertion that Kaneo takes a token still carries "not yet", "does not accept" or "for a Kaneo that"; the two other hits (README line 65, about a stock Kaneo taking only its own key, and line 98, a question the runbook sets out to answer) assert no acceptance and are unchanged.

## Decisions

- D1 Record the outcome as `rejected` although the read-only check passed, because the same token got 403 on `/api/auth/get-session` and `/api/workspace`, and the deployment answers `kaneo proxy: this method and path are not served with the shared key` on other routes, so the pass came from the proxy's shared key. Rejected: `accepted`, because the contract needs Kaneo to record the token's own user and no such user appeared.
- D2 Take the version from the deployment's Dockerfile pin (`ghcr.io/usekaneo/kaneo:2.50.0`), not from the running service, because the proxy serves no version route. Rejected: leave the version blank, because the table needs one to mean anything.
- D3 Skip the writing step (`check --allow-writes`): the only project reachable is the real backlog, and the runbook says to use a throwaway project. Rejected: run it there, because it would create and archive a task in the team's backlog for a result already settled by the control.

## Risks

- A later Kaneo release changes the answer → the row is dated and versioned; a new row is added, none is edited.
- A tester reads the proxy-admitted pass as `accepted` → the control step and S3.

Deploy: n/a (docs only)

Rollback: n/a (docs only; revert the commit)

## Observed

- `qrtx tracker check --json` on 2026-12-09, with a scratch `QRTX_OIDC` binding the sandbox host by `helper` (bearer) and an empty `QRTX_CREDENTIALS`, passed `capabilities`, `list_issues` (5 issues) and `review_status`.
- `curl` with the same minted token: `GET /api/task/tasks/<project>` returned 200 in `Authorization` or `Proxy-Authorization`; `GET /api/auth/get-session` and `GET /api/workspace` returned 403; `/api/config`, `/api/health` and `/api/version` returned the proxy message above; no credentials returned 302; a bogus key returned 401.
- Kaneo version: `FROM ghcr.io/usekaneo/kaneo:2.50.0@sha256:03ad…` in the deployment's `backlog-tracker/Dockerfile`.
- Table and runbook as merged: `docs/providers.md` "Verified against" (a row reading `_no run recorded yet_`), `examples/kaneo/README.md` "Verify a bearer route".

## Assumptions

- The pass is the proxy's shared key, not Kaneo accepting the token; this is inferred from the 403s and the proxy message, not from reading the proxy's code.
- The version in the Dockerfile is the version deployed; the image tag in the manifest is `bootstrap`, so this is unconfirmed at runtime.

## Non-goals

- The writing step and the `accepted` / `accepted-but-wrong-user` classification.
- Any change to qrtx code or to the sandbox deployment.

## Tasks

- [x] 1.1 In `docs/providers.md` replace the placeholder row of the "Verified against" table with `| 2.50.0 | 2026-12-09 | helper | rejected |` and add under the table one sentence: the read-only check passed through a proxy that serves some routes with a shared key, and the same token was refused on `/api/auth/get-session`; verify: `grep -n '2.50.0' docs/providers.md`, covers S1
- [x] 1.2 In `examples/kaneo/README.md` "Verify a bearer route" add after step 2 a control (send the same token to `/api/auth/get-session`) and add to the outcome table a `rejected` condition: the read-only check passed but the control returns 403 or no user, so a proxy, not Kaneo, admitted the call; verify: `grep -n 'get-session' examples/kaneo/README.md`, covers S3
- [x] 1.3 Add `changelog.d/kaneo-verify-run1.md` in the fragment format the folder's README describes, noting the first recorded run; verify: file exists, covers S1
- [x] 1.4 Run `qrtx change finish-apply --change kaneo-verify-run1` and `/sdd-archive kaneo-verify-run1`, commit the archive with the edits; verify: finish-apply exits 0 and the change sits under `sdd/changes/archive/`, covers S1

## Validate

- [x] V1.1 `go test ./src/core -run 'TestDocsCredentialHardening|TestDocsCredentialFollowups' -count=1`, covers S4
- [x] V1.2 manual: `grep -n -i 'accepts\|supports' docs/providers.md examples/kaneo/README.md` and check each hit that asserts Kaneo takes a token still carries "not yet", "does not accept" or "for a Kaneo that" (README lines 65 and 98 assert none), covers S4
- [x] V1.3 manual: `git diff origin/main -- docs examples changelog.d | grep -i -E 'eyJ|@'` prints nothing, and `grep -c -F` of the host and of the project id, each read from the tester's own `~/.config/qrtx/oidc.yaml` at run time, over the same diff prints 0 (they are never written in the repo), covers S2

## Constitution

- C1 Rule 1 → this plan is the sdd plan for the docs change; it is not a typo-only edit.
- C2 Rule 2 → a docs-only change is its own implementation; plan, edits and archive land in one PR (task 1.4).
- C3 Rule 3 → Validate lines are one targeted test and two greps.
- C4 Rule 6 → no new folder beyond the change's own, archived with it; after the PR merges the worktree and the scratch probe folder are removed.
- C5 Rule 7 → the user's "Find version, record" covers scope; it names no push or PR, so the agent asks once, naming both, after `finish-propose` and before pushing.
- C6 Rule 8 → no credential, token or project id appears in the docs; S2 and V1.3 check it.
- C7 Rule 4 → every edit uses the Edit tool and no edit is chained with a test, commit or push.
- C8 Rule 5 → V1.1 is one `-run` filter on one package; it runs in the background if it passes a minute.

## Review

- R1 D1,README outcome table: the `rejected` row requires a failed `list_issues` and this run passed it → add a `rejected` condition for a pass whose control shows no user (task 1.2, Q2, S3).
- R2 Q1,S1,task 1.1: a reason in the table cell breaks the "outcome only" row rule → the cell holds `rejected` only; the reason is a note under the table (Q1, A1, task 1.1).
- R3 task 1.2,S3: the control had no outcome row and "no user" overlapped `accepted-but-wrong-user` → the new `rejected` condition names the control (`get-session` 403 or no user) and the test-task rows stay for the write step (task 1.2).
- R4 A2,Observed: `get-session` was forwarded and refused, not answered with the proxy's own message → A2 now says a route the proxy forwards with the caller's token.
- R5 S2,C6,V1.3: the grep could not match a real host or project id → V1.3 reads them from the tester's own `oidc.yaml` at run time.
- R6 S4,V1.2: README lines 65 and 98 match the grep but assert no acceptance → S4 and V1.2 name them; not a conflict.
- R7 S4,V1.1: both named tests are in `src/core/tracker_docs_test.go` → not a conflict because both named tests exist.
- R8 C1,Rule 1: the plan is an sdd plan and finish-propose runs before any edit → not a conflict because it is not typo-only and is planned first.
- R9 C2,Rule 2: no task archived the change → task 1.4 runs finish-apply and `/sdd-archive`.
- R10 C3,Rule 3: V1.1 is one `-run` filter and V1.2, V1.3 are greps → not a conflict because each is targeted.
- R11 C4,Rule 6: `changelog.d/` exists, so task 1.3 adds a file; worktree and scratch cleanup were uncovered → C4 and task 1.5.
- R12 C5,Rule 7: the go-ahead named no push or PR → C5 asks once, naming both, before pushing.
- R13 C6,Rule 8: the planned row, control text and Observed hold no token, email or real host → not a conflict in content; the weak check is R5.
- R14 Rules 4 and 5: no C claim → C7 and C8.
