```change
name: propose-context-print-backlog
status: complete
packages: []
issues: ["file:sdd-bkzklx"]
```

## Why

The propose skill tells the planner that `qrtx change propose-context` "lists the backlog" so it can reuse a matching issue instead of planning the same work twice. Only the `--json` output does. The default human output prints no backlog, so an agent that runs the command without `--json` never sees the open issues and the skill's instruction cannot be followed. The fix is to print the same issues in the human output.

The issue also asked for a stable-prefix reorder, a constitution cap and a behaviour dedupe. Measuring them (see Observed) found no problem for any of the three, so this change does not touch them.

## User request

{: id="user-request"}
Propose context: stable-prefix order, cap constitution, dedupe behaviour block, print Backlog

Papers: System Optimizations for Cost-Efficient Agent Harnesses 2611.12122; Cache Engineering for Agents 2610.28577 (analogue: stable prefix); Evaluating AGENTS.md 2602.11988 (newsletter-only). Measure bytes/tokens on 3 archived changes before and after.

Tracker: `file:sdd-bkzklx`

## Acceptance

- `qrtx change propose-context --change <slug>` without `--json` prints the same open issues the JSON lists, in the same order, with each issue's id, status category, priority, title and trimmed description when it has one.
- When the tracker has no open issues, or cannot be read, the human output on stdout stays as it is today, and the existing warning still goes to stderr (`cli/cli.go:380-382`, both output modes).
- `--json` output is byte-for-byte unchanged.

## Requirements

- Q1 The human propose-context report SHALL list each backlog issue the JSON report lists, in the same order, with id, status category, priority, title and trimmed description.
- Q2 The human report SHALL print nothing new, and no empty `backlog:` heading, when the backlog is empty.
- Q3 The JSON report SHALL stay unchanged, including the backlog key and its 20-issue cap.

## Scenarios

- S1 (Q1) WHEN the tracker holds three open issues with priorities and one has a description THEN the human output has a `backlog:` section with three lines in tracker order, and the described issue shows its description under its line.
- S2 (Q2) WHEN the tracker has no open issues THEN the human output has no `backlog:` line.
- S3 (Q2) WHEN the tracker cannot be read THEN the report's warnings hold `tracker backlog unavailable: …` and the human output has no `backlog:` line.
- S4 (Q3) WHEN the same report is written as JSON before and after this change THEN the two outputs are identical.
- S5 (Q1) WHEN an issue has no priority THEN its line is printed without a priority and without an empty marker.

## Decisions

- D1 Print the backlog in the human report as a `backlog:` section after `known fixes:` and before the constitution, in the order of the JSON struct. Rejected: appending it last, because the constitution and existing behaviour are long and a planner reading top-down would see the backlog only after them.
- D2 Reuse the already trimmed `rep.Backlog` (160-character descriptions, bookkeeping fields cleared by `proposeBacklog`) instead of a second trim in the printer. Rejected: printing from the raw tracker list, because it would show fields the JSON hides and drift from it.
- D3 Leave stable-prefix order, the constitution cap and the behaviour dedupe out. Rejected: planning them as asked, because the measurements show no gain and the paper's cache result does not reach a tool result (Observed). They can come back if a project shows the problem.

## Risks

- The human output grows by up to 20 short lines, so every propose pass pays for them → each line is one id/title with a trimmed description, and the section is skipped when empty. The JSON already carries the same content, so agents that use `--json` see no change.
- A test that matches the whole human output exactly could break → the existing tests match on substrings of `code_hits:` and `existing_behaviour:`, so they are not affected.

Deploy: n/a (a read-only report format, nothing persists and no other process depends on the human text).

Rollback: n/a (revert the commit; nothing persists).

## Observed

- `cli/cli.go:380-382` prints each `rep.Warnings` entry to stderr before choosing the output mode; `WriteProposeContextHuman` itself prints no warnings.
- `WriteProposeContextHuman` in `propose_context.go:352-427` prints slug, score, domain, code_hits, packages, overlap, graph_neighbors, issues, known fixes, constitution and existing_behaviour. It never reads `rep.Backlog`, which `ProposeContext` fills at `propose_context.go:161-165` and the JSON writer at `propose_context.go:452-456` emits.
- `skills/sdd-propose/SKILL.md:10` tells the planner that `qrtx change propose-context` lists the backlog as `backlog`. That is only true for `--json`.
- `proposeBacklog` (`tracker_open.go:268-291`) returns at most `maxBacklog` = 20 issues, descriptions cut to `maxBacklogDescRunes` = 160, and bookkeeping fields cleared.
- Existing tests for the human writer match substrings: `propose_context_text_test.go:47-52`, `living_test.go:83`, `domain_test.go:56-60` and `:78-80` (`Contains` on `domain_id`), `propose_context_order_test.go:53-56` (`Contains` on `goes first:`). No fixture outside Go files holds the text `known fixes:` (searched the repository), so no stored output is compared in full.
- There is no root `contract.sdd.md`, and every archived qrtx change from `2026-12-02-sync-notice-scope` to `2026-12-03-tracker-domains` has `packages: []`, so this change promotes nothing into a package contract on archive.
- Measured on this repository: no `contract.sdd.md` has a Behaviour section, so there is nothing to dedupe. Measured read-only on Aurora (`/Users/aurora/projects/mimile/Aurora`): one package has a Behaviour section (`internal/pathguard/contract.sdd.md`, 2254 characters) and no block appears in more than one package. Dedupe has no case to fix.
- Constitution: `LoadConstitution` (`constitution.go:41-61`) returns rule headings only. The three Aurora rule files are 54.7 KB, but their 42 headings total 1210 characters, which is all propose-context prints. `citedRule` (`constitution.go:112-`) checks plan bullets against those headings, so a cap would also break citation checks.
- Cache Engineering for Agents (2610.28577, full text read at `/private/tmp/claude-501/-Users-aurora-projects-mimile/53e4b8a7-4322-4dae-b121-f1c66a9a77c6/scratchpad/papers-txt2/2610.28577.txt`, lines 149, 176, 195 and 244): the paper's contribution is agents dropping or repositioning KV-cache entries through a serving engine (AKV), and it says editing earlier context changes the prefix and forces re-prefill. That is a statement about what precedes a request, and qrtx has no serving engine. `propose-context` output is one tool result appended after everything already in the conversation, so reordering sections inside it changes no earlier prefix and cannot raise cache reuse. The paper gives no support for a reorder here.

## Assumptions

- The planner reads the human output more often than JSON when running propose-context by hand, so the gap matters in practice. Not measured.
- Printing the id, status category, priority and title is enough, with the description as a second line only when present. Same fields the JSON carries.

## Non-goals

- Reordering the report for a stable prefix: the cited paper is about serving-engine cache control, not output text.
- Capping or truncating the constitution section: it prints only rule headings (1210 characters on Aurora), and plan checks cite them.
- Deduplicating the behaviour block: no duplicated block exists in either project measured.
- Changing the JSON shape or the backlog cap of 20.

## Deferred

(none)

## Tasks

- [x] 1.1 Add a `writeBacklog` helper in `propose_context.go` and call it from `WriteProposeContextHuman` between known fixes and the constitution; skip the section when `rep.Backlog` is empty (`covers S1,S2,S3,S5`; verify: `go test . -run TestProposeContextHumanBacklog`)
- [x] 1.2 Add `TestProposeContextHumanBacklog` in `propose_context_text_test.go` with a file tracker holding three issues (one with a description, one without a priority), the empty case, the unreadable case (warning in the report, no section), and a JSON equality check (`covers S1,S2,S3,S4,S5`; verify: `go test . -run TestProposeContextHumanBacklog`)
- [x] 1.3 Add one line to `CHANGELOG.md` and make `skills/sdd-propose/SKILL.md:10` say the backlog shows in both output modes (`covers S1`; verify: `go test ./skills/...`)
- [x] 1.4 After `qrtx change finish-apply` exits 0, run `/sdd-archive propose-context-print-backlog` and commit the archive move and the contract Behaviour edits with the code (verify: `qrtx change list` no longer shows this slug)

## Validate

- [x] V1.1 `go test . -run 'TestProposeContext|TestWriteProposeContext'` covers S1,S2,S3,S5
- [x] V1.2 `go test ./cli/... -run Golden` covers S4
- [x] V1.3 `go test ./...` covers S1,S2,S3,S4,S5

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/propose-context-print-backlog/` and `qrtx change finish-propose` passes before any code changes; apply runs under `/sdd-apply`.
- C2 Rule 2: archive in the implementing PR → archive is a final task on the same branch after `finish-apply` (task 1.4).

## Review

- R1 A2,S3 The claim said the human output still shows the backlog warning, but `WriteProposeContextHuman` prints no warnings; the CLI sends them to stderr for both modes (`cli/cli.go:380-382`) → changed A2 and S3 to say the warning is in the report and on stderr, and the human stdout has no `backlog:` line.
- R2 packet hints The packet listed no mechanical hints → not a conflict because the packet had none; the Constitution lines were checked against the two rules in `sdd/constitution.md`.
