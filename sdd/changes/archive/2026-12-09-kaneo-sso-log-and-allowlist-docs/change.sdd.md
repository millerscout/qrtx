```change
name: kaneo-sso-log-and-allowlist-docs
status: complete
packages: []
issues: ["kaneo:lj5z5cqipee4mu99zz7k47cl"]
```

## Why

`docs/kaneo-sso.md` tells an admin that the proxy log is the only per-person audit trail, yet it names no destination, gives no retention default and does not say what a `@domain` allowlist entry covers. A reader of the bearer probe result (`docs/providers.md`, "Verified against") can see a shared-key route answer with only an IAP token and cannot tell from the page whether the allowlist or the log is set up as the page intends. The fix is two short additions to the page, with the facts taken from the proxy code.

## User request

{: id="user-request"}
Close two gaps in `docs/kaneo-sso.md` found while checking the sandbox proxy's shared-key routes (backlog item `kaneo:wq0s622iergus8yjewedegxc`): the page does not say where the proxy log goes or who sets its retention, and it does not say how broad a `@domain` allowlist entry is.

Tracker: `kaneo:lj5z5cqipee4mu99zz7k47cl`.

## Acceptance

- The "Audit limit" paragraph of `docs/kaneo-sso.md` says the log is written to stderr as one line per request except the health path, that qrtx sets no retention, and tells the admin to set and check the retention of wherever the deployment sends stderr, with Cloud Run's Cloud Logging as an example and no number of days.
- Admin step 2 (the allowlist) says a `@domain` entry admits every account at that exact domain, not its subdomains, and recommends listing addresses for a small team.
- No file changes except `docs/kaneo-sso.md`, this change's own `sdd/changes/` folder and its archive move, and a changelog fragment only if task 1.2 shows one is needed. No source, example or script file changes. Every old sentence in the edited lines of the page survives with the same meaning.

## Requirements

- Q1 The Audit limit paragraph SHALL say where the proxy log is written, which requests it covers, what one line holds, and that its retention is the operator's to set.
- Q2 The allowlist step SHALL say what a `@domain` entry matches and what it does not.
- Q3 The page SHALL keep its existing headings, steps, troubleshooting rows and every claim it makes today.

## Scenarios

- S1 (Q1) WHEN an admin reads the Audit limit paragraph THEN it names stderr as the destination, says the health path is not logged, lists address (`-` when the request has no valid identity), method, path and status as the line's fields, tells them to set the retention of their log destination, names Cloud Run's Cloud Logging as an example, and gives no number of days.
- S2 (Q2) WHEN an admin reads allowlist step 2 THEN it says `@example.com` matches every account at `example.com` and not `sub.example.com`, and that case is ignored.
- S3 (Q3) WHEN the diff of `docs/kaneo-sso.md` against `origin/main` is read THEN the changed lines are exactly step 2, the "Each request is one log line" bullet and the Audit limit paragraph, each a superset of its old text, and `git diff --stat origin/main` lists no file besides the page, this change's sdd folder and, if task 1.2 needs one, a `changelog.d/` fragment.

## Decisions

- D1 Add the text to the existing step 2 and Audit limit paragraph. Rejected: a new page or section because the reader looks for it where the allowlist and the audit trail are already described.
- D2 Tell the admin to check the retention of their log destination and name Cloud Run's Cloud Logging as the example, without a default number of days. Rejected: stating Cloud Logging's default retention because the repo cannot show it and a number in the page goes stale.
- D3 Change the docs only, not the proxy. Rejected: a start-up warning for `@domain` entries because that changes behaviour the request did not ask for and needs its own scenarios.

## Risks

- A statement about Cloud Run or Cloud Logging is wrong or out of date → the page names the product only as an example and gives no figure, and every other claim cites the proxy code.
- A reader takes the `@domain` rule to include subdomains → S2 states the exact-domain rule that `src/qrtx-kaneo-proxy/proxy.go` implements.

Deploy: n/a (docs only; nothing runs or persists).

Rollback: n/a (docs only; revert the commit).

## Observed

- `docs/kaneo-sso.md:16` is admin step 2. It describes `@domain` entries as `One address or @domain per line` and only says to keep the list shorter than the IAP access list.
- `docs/kaneo-sso.md:49` is the Audit limit paragraph. It says the proxy log holds the address, method, path and status of each request and to keep it "for as long as you need the trail". It gives no destination and no retention.
- `src/qrtx-kaneo-proxy/proxy.go:282` (`parseAllowlist`) lowercases each line, stores a line starting with `@` in `domains` without the `@`, and any other line in `emails`.
- `src/qrtx-kaneo-proxy/proxy.go:302` (`has`) matches an exact address, or the text after the last `@` against `domains` as a whole string. A subdomain therefore does not match a parent domain entry.
- `src/qrtx-kaneo-proxy/proxy.go:92` writes one line per request with `p.logf("%q %s %q %d", email, r.Method, r.URL.Path, rec.status)`. The health path returns at `proxy.go:82` before that line, so it is never logged, and `email` starts as `"-"` (`proxy.go:89`) until an identity is verified. `main.go:132` also writes a `listening on …` line at start.
- `docs/kaneo-sso.md:45` says "Each request is one log line", which is wrong for the health path.
- `src/qrtx-kaneo-proxy/main.go:115` builds the logger as `log.New(os.Stderr, "", log.LstdFlags|log.LUTC)`, so the destination is stderr and each line starts with a UTC timestamp.
- `examples/kaneo-proxy/service.yaml` has no log or retention setting, and `grep -n -i "log\|retention" examples/kaneo-proxy/service.yaml` returned no retention line.
- `docs/kaneo-sso.md` has no test that reads it. `grep` over test and script files found none that cite `kaneo-sso`.

## Assumptions

- The operator of the sandbox runs the reference proxy, so the stderr destination applies to it. The page says what the code does and does not claim anything about the sandbox.
- A docs-only change needs no changelog fragment. This is checked in task 1.2 against `scripts/changelog-collect.sh --check`.

## Non-goals

- Answering the sandbox operator's questions (allowlist contents, log retention, service-user access). Those stay a question to the operator, outside this repo.
- Any change to `src/qrtx-kaneo-proxy`.

## Deferred

(None.)

## Tasks

- [x] 1.1 Edit `docs/kaneo-sso.md` with the Edit tool: add the `@domain` sentence to step 2, correct the "Each request is one log line" bullet to exclude the health path, and add destination, line fields and retention instruction to the Audit limit paragraph. verify: `git diff origin/main -- docs/kaneo-sso.md` shows changes only on those three lines and each old sentence survives. covers S1,S2,S3
- [x] 1.2 Run the repo's changelog fragment check for a docs-only change; its guide gives no rule for docs-only edits, so no fragment is added. verify: the check exits 0
  {: nodiff}

## Validate

- [x] V1.1 `grep -n "Audit limit" docs/kaneo-sso.md | grep -c "stderr"` prints 1 and the same line has no `[0-9] days`. covers S1
- [x] V1.2 `grep -n "@example.com" docs/kaneo-sso.md | grep -c "sub.example.com"` prints 1, on the step 2 line. covers S2
- [x] V1.3 `git diff --stat origin/main` lists only `docs/kaneo-sso.md`, this change's `sdd/changes/` paths and at most one `changelog.d/` fragment. covers S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/kaneo-sso-log-and-allowlist-docs/`, passed through finish-propose before the docs edit.
- C2 Rule 2: plan, code and archive in one PR → the plan, the docs edit and the archive move are pushed together in one PR (task 1.1 and the archive step).
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 each run one grep or one diff on the one file.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → task 1.1 is made with the Edit tool, and each check runs as its own command.
- C5 Rule 6: Leave no empty or useless folders → the only new folder is `sdd/changes/kaneo-sso-log-and-allowlist-docs/`, which archive moves; before reporting done I run `git worktree list`, change directory out of `sdd-kaneo-sso-docs` and remove it. Rule 1's typo-only exemption does not apply to this change and is not claimed.
- C6 Rule 7: One go-ahead per change between plan and PR → the user chose the full flow for this change, which is the one go-ahead.
- C7 Rule 8: no credentials by value → the added text uses `example.com` placeholders and names no key, host or token.

## Review

- R1 A3,C1,C2 "every other file is unchanged" ignores the plan folder, its archive move and a possible changelog fragment → A3 and S3 now name exactly those paths and forbid source, example and script changes.
- R2 A1,S1,proxy.go:82-93 "one line per request" is false for the health path, the email is `-` before identity is verified, and the page's own "Each request is one log line" bullet has the same gap → A1, S1, Q1 and task 1.1 cover the health path and `-`, and the old bullet is corrected.
- R3 S3,A3,Q3 "only adds text" conflicted with rewriting two lines, and Q3 keeps every old claim → S3 says the changed lines are exactly three and each is a superset of its old text; V1.3 checks scope and task 1.1 checks the diff.
- R4 D2,A1,S1 the Cloud Logging example and the no-number rule were in a Decision but in no Acceptance or Scenario → A1 and S1 require both, and V1.1 checks no `<digit> days` on the Audit limit line.
- R5 S2,A2,proxy.go:275-310 matching is exact-domain and case-insensitive, with `#` comments stripped first → not a conflict because the code matches S2; the small-team recommendation is worded as advice, not behaviour.
- R6 V1 lines greps over the whole page could pass on text elsewhere → V1.1 and V1.2 now match on the specific line and V1.3 uses the diff stat.
- R7 C5,Rule 1,Rule 6 the typo-only exemption does not apply, and C5 cleaned up later than Rule 6 asks → C5 says the exemption is not claimed and the worktree is removed before reporting done.
