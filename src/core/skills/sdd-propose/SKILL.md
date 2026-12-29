---
name: sdd-propose
description: Propose a new SDD-native change (planning only) under sdd/changes/<slug>/ in the open project. Use when the user runs /sdd-propose.
---

Propose a new **SDD-native** change under `sdd/changes/<slug>/`. Planning only — do not edit production implementation code in this workflow.

**Input**: Kebab-case slug after `/sdd-propose`, or a short description (derive slug from it), or a tracker issue ref (`file:sdd-k3f9qa`, `github:123`, or a bare id for the configured backend).

**From an issue:** when the input is an issue ref, first run `qrtx sync claim <ref>`. If another session holds it, stop and tell the user. If it prints `sync not enabled; claim skipped`, carry on. Then, pick the slug from the issue's outcome and run `qrtx tracker start <ref> <slug>` instead of `qrtx change new <slug>`. It creates the change, fills **User request** from the issue, links the issue under `issues:` and marks it started. `qrtx tracker list` shows the open backlog, and `qrtx change propose-context` lists it as `backlog` (in the text report and in `--json`): reuse a matching issue instead of planning the same work twice; a card shown `(linked by <slug>)` is already taken by that change.

**From a slug:** when the input is a slug or a description, step 5 runs `qrtx change new <slug>`. On a hosted tracker it also creates the card (To Do), links it under `issues:` and starts it (In Progress), so the change shows on the board; `finish-propose` does the same for a change that still has none. When a warning says no card was made (the tracker was unreachable, or the slug already has a finished card), the change is not blocked: run `qrtx tracker card <slug>` later. With `tracker.auto_card: false` or the file backend no card is made.

**With no argument:** run `qrtx tracker next --session <your session id>` (the flag is optional when `QRTX_SESSION` is set). It prints the open issue to do next: not started, not blocked, not assigned and not claimed by another live session, highest priority first. Ask one question with `AskUserQuestion` (Yes, No): "Plan `<ref>` <title>?" Only on yes, continue as for an issue ref above: `qrtx sync claim <ref>` first (stop and tell the user when another session holds it), then `qrtx tracker start <ref> <slug>`. Do not claim the issue before they answer. When `next` prints nothing (stderr says `no ready task`) or fails (the tracker is unreachable or the login is missing), say so and ask the user for a slug or description instead; do not fall back to another tracker.

**Planning claim:** before `qrtx change new` or `qrtx tracker start` (in plan mode, once the plan is accepted), run `qrtx sync claim <slug>/plan`, so other chats see the change as held. When it fails naming another session, stop before the scaffold, name the holder and write no plan files; `sync not enabled; claim skipped` carries on. A session that continues a plan claims it again. Release it and each issue claim you took (`qrtx sync claim <key> --release`) when the plan is dropped, before any next session starts (a rotation one included), and otherwise at a yes to the go-ahead (in plan mode, after `finish-propose` passes). Keep them while the user asks for changes.

**Planning boundary**: Author or update `change.sdd.md`, linked `contract.sdd.md` packages, and tasks. Stop when planning artifacts are coherent. Implementation is `/sdd-apply`. Create and switch no branch while planning: other work may share this folder, and `change handoff` moves the change to a workspace of its own when the folder is busy.

**Where the plan lives:** `sdd/changes/<slug>/` is created in the open project so that project's git tracks it. The `qrtx` CLI must be on `PATH` (`go install github.com/millerscout/qrtx/src/qrtx@latest`). Run every `qrtx` command with your shell tool from the project root. Do not set `QRTX_REPO` and do not `cd` elsewhere. If `qrtx` is not on `PATH`, stop and tell the user how to install it.

```bash
qrtx change list
```

Empty output and exit 0 means no active changes; scaffold next. Do not initialise a new project.

**Plan mode:** when the session may only read, these `qrtx` commands are safe because they write nothing: `change list`, `change status`, `propose-context` (without `--refresh-graph`), `review-packet` and `critic-packet` (both without `--out`, which writes a file), `constitution show`, `config get <key>`, `verify-ast`, `docs status`, `docs status --graph`, `docs lint`, `docs preview`, `sync status`, `skills list`, `install --check`. `qrtx install` lets `change list`, `change status`, `review-packet`, `constitution show`, `sync status`, `skills list` and `install --check` run without a prompt, and with `--plan-writes` also `change new`; `sync inbox` consumes events, so do not run it to look. These write files, so run them only after the plan is accepted: `change new`, `tracker start`, `sync claim`, `docs gen`, `propose-context --refresh-graph`, and `finish-propose` (it mirrors to the tracker when `tracker.mirror` is `phases`). In plan mode, draft the change in the plan file, then scaffold and finish it once the plan is accepted. A new change has no scenario view to preview. Skip plan mode when the request names one file and one check (the `simple` band): write the one-task plan, run `finish-propose`, then edit. The score exists only after `change new`, so if `propose-context` then prints a score other than `simple`, stop and enter plan mode. Every other change keeps plan mode and one `ExitPlanMode`; that approval is the one go-ahead of Rule 7 and stands in for `accepted` on every phase line.

**Intent first (required before Discover)**

1. From the **full thread**, write the **user request** (what they wanted done or to experience).
2. Write **acceptance**: user-visible checks that would satisfy the requester (not “we changed file X”).
3. If they said “fix that” after a UX complaint, anchor acceptance on **their goal**, not only the last technical diagnosis.

**Steps**

1. **Slug** — From the **outcome**, not subsystem jargon; unused kebab-case (`qrtx change list`).

2. **Discover** (read-only) — Code, tests, docs, existing `sdd/changes/`, contracts. Read source by search and range: find a symbol with a search and read the lines around it; read a whole file only when it is short (about 300 lines) or about to be rewritten, and do not print several files with one command. Separate **Observed** from **Assumptions**. When the thread reports a failure, run the failed check and record the command and its result in **Observed** before writing tasks. A retelling is not that result. `finish-propose` rejects a failure-shaped **User request** whose **Observed** section has no path, backtick command, or HTTP or exit result. After step 5 scaffolds the slug, run `qrtx change propose-context --change <slug>` (optional `--refresh-graph`; `--json` for agents). Treat overlap warnings as merge/defer signals when filling **Observed** and `packages:`. A `code_hits` row marked `text` is a ranked guess from the request's words: open the file before citing it, and search as usual when it is not what you need. Read `existing_behaviour`: what earlier archived changes promised for the packages you touch. A new scenario that changes such a promise says so, as in `- S4 (Q2) MODIFIES old-slug/S3 WHEN … THEN …`, and the change goes in Decisions. Read `components`: the Go packages the change touches (under `packages:`, or named in tasks) with their callers and callees, to see what else the change reaches before you fill **Observed**.
   - **Mappings from data, not docs:** when the change alters who can do what, or any other mapping kept as data (roles to permissions, plans to limits, flags to users), build the current mapping from where it is stored: seed files, migrations or the table. Docs and audits can be stale. Put the before and after for each party in **Observed**, and list every access or value a party loses in Decisions or Non-goals.
   - **See the picture:** read the diagrams with commands that write nothing. `qrtx docs status --graph` draws the package call graph. `qrtx docs preview` lists the pages `docs gen` would write; `qrtx docs preview --page architecture`, `--page workflow` or `--page spec-<slug>` prints one page (Mermaid blocks are cut to 40 lines unless you add `--full`), and `qrtx docs preview --diagram <id>` prints one diagram. To check a proposed diagram, pipe its JSON to `qrtx docs lint --hand -` or `qrtx docs preview --spec -`; `opens` targets are not checked on stdin. `qrtx docs gen` writes the wiki, `docs/generated` and the docs state, so it is not for planning. To check an accepted change's diagrams, run `qrtx docs gen --local-only --no-llm`, which leaves the wiki alone, and show the user the files it lists (path and `file://` address), not only that it wrote them. A diagram of existing code is drawn from the code after reading it, with one flow per behaviour a scenario names, not one sequence per file. A box or step known only from a report is marked `reported` in its label or note. A plan may carry the Mermaid that `docs preview` prints in a fenced `mermaid` block.
   - **Already done?** For each task you plan, check whether the code already does it, and cite where in **Observed**. A task whose behaviour already exists becomes a test-only task.

3. **Scope fit** — Primary tasks must meet **Acceptance**. Plumbing-only work either supports that or goes in a **second slug** named in **Deferred**. Do not plan only a transport tweak when acceptance needs a full answer to the user’s directive unless deferred is explicit.

4. **Clarify** — One question (`AskUserQuestion`, one option per split) when acceptance or split would change; else assume in **Assumptions**. An unknown may stay open only if its answer would not change any scenario, decision or task. If it would change one, ask now instead of guessing.

5. **Scaffold** — run these commands (the **Planning claim** first; stop when it is refused), then batch the reads in one message: read `sdd/changes/<slug>/change.sdd.md`, run `qrtx change propose-context --change <slug>` and run `qrtx constitution show`.
   ```bash
   qrtx sync claim <slug>/plan
   qrtx change new <slug>
   qrtx change status --change <slug>
   ```

5a. **Requirements, then scenarios** — First fill `## Requirements` with one `- Q<n> <subject> SHALL <behaviour>.` bullet per concern from the categories below that this request can actually hit: each concern is a promise the change makes. Then fill `## Scenarios` with `- S<n> (Q<n>) WHEN <condition> THEN <observable result>` bullets, at least one per requirement, each naming the requirement it proves. Leave out the categories the request cannot hit, and do not write "n/a" bullets. Spend scenarios on how the change behaves over its life, not on its command-line surface. finish-propose rejects a requirement with no scenario and a scenario with no requirement.
   - **Misfire on normal use:** the new mechanism must leave healthy use near its limit alone (a long but live stream is not reclaimed, a valid old file is not rejected).
   - **Steady state kept:** the everyday path the change touches still works under crash and concurrent use (normal saves stay atomic and serialized, not only during the new operation).
   - **During the operation:** reads, writes and new arrivals while it runs; what each sees.
   - **Every party, every state:** for each client or process, each state it can be in (queued, holding, finished) crossed with cancel, crash, timeout or disconnect.
   - **Crash or failure midway:** what state is left, and how it recovers or is rolled back (including the rollback itself failing).
   - **After the operation:** backup retention, cleanup, finalize, the undo window, re-running it.
   - **Operator view:** what status, log or health shows mid-operation and after a recovery.
   - **Existing data and other writers:** older formats, unknown newer versions, other programs using the same data.
   - **Output contract:** what must stay stable for consumers.
   - **Authorization:** who may call each new or changed path, ownership scope (own records vs any), clients that bypass row-level security (service-role or admin keys), and the difference between reaching a route and seeing its data.
   - **Surface:** empty input, unknown flag, env unset or invalid, feature disabled. Write at most one scenario for these together, unless the request is itself about the CLI or config.

   Each THEN must be observable without reading code (output, exit code, file state, UI). Before writing a scenario, read the code it depends on (struct tags, existing filters, error helpers), and record what you read in **Observed**.

5b. **Decisions and risks** — Under `## Decisions`, write one `- D<n> <choice>. Rejected: <alternative> because <reason>.` bullet for each real choice. Write `- None: <reason>` only when the request leaves no choice. Under `## Risks`, write `- <risk> → <mitigation>`, then a `Deploy:` line and a `Rollback:` line.
   - `Deploy:` gives the order in which binaries, scripts and data move, and which old version must keep working during that window: for example, ship the reader that understands both formats, then the writer, then run the migration. It reads `n/a (<reason>)` when nothing persists and no other process is involved.
   - `Rollback:` says how to undo the change if it fails midway, or reads `n/a (<reason>)` when nothing persists. finish-propose requires a `Deploy:` line whenever `Rollback:` is not n/a.

5c. **Constitution** — Run `qrtx constitution show`. If it prints `no constitution`, skip this step. Otherwise read every rule file it lists; those rules bind every change. Under `## Constitution`, write one `- C<n> <rule> → <how this plan complies>` line for each rule the change touches, citing the rule by its heading or the part before its colon (`Rule 1`, `Article IX`). Point at the task, Validate line or Decision that satisfies it. Write a single `- None: <why no rule applies>` only when no rule touches the change. A rule the plan cannot meet is not an exception to write down: ask the user, and record their answer as a Decision. finish-propose rejects a plan without this section, a line that names no rule, and a line without `→`.

6. **Plan** — `change.sdd.md` holds the roadmap: one `### Phase` per feature the request names, marked `review` or `accepted`, plus the path of that phase’s task file. Checkbox tasks live in `sdd/changes/<slug>/phases/<nn-name>.md`. A feature the request says comes later goes under **Deferred**. The first pass writes headings and one question. Before the answer, do not invent outcomes. After the answer, write the outcome bullets, copy them to Assumptions, and do not add a product the request did not name. The second pass writes the steps and the check for that phase, not a copy of the heading.

   When every section is decided, write `change.sdd.md` and the phase files whole, in one message. Write plan files with the Write or Edit tool, never a shell heredoc or `sed`, and run `finish-propose` as its own call (it may go out in the same message as the writes, not chained to them in one command).

   Each task line ends with its own check (`verify: <command or observable result>`). Do not leave all checking to a final task. Every scenario id is cited by a Validate line or a task (`covers S1,S2`). finish-propose rejects an uncited scenario.

   - **PR split:** `qrtx change propose-context --change <slug>` prints `pr_mode:` (the `pr_mode` key of `.sdd.yaml`; when the line is missing, read the key from `.sdd.yaml` yourself, and no key means `change`; a value other than `change` or `phase` is also treated as `change`, and tell the user). `change` (the default) ships every phase in one PR. `phase` ships one PR per phase, so each phase must be mergeable alone: its tasks and `verify:` lines pass without a later phase, the code it leaves behind works, and a phase never uses something only a later phase creates. Order the phases so each one stands on the ones before it. Write the mode in `## Risks` on a `PRs:` line (`PRs: one for the change` or `PRs: one per phase`).

6a. **Consistency pass** — Before finishing, compare every Assumption and Decision with every Acceptance bullet and Scenario, and with the code cited in Observed. Typical misses: reusing a struct whose `omitempty` tag drops a field that an acceptance check says is always present; a `Rollback:` that restores a backup while a scenario promises no write made during the change is lost; a scenario that promises no starvation while a decision accepts it; a store helper whose save also bumps a timestamp the plan relies on staying fixed. Each contradiction you find becomes a Decision that resolves it, or a changed Acceptance bullet.

6b. **Cold review**: the author's own consistency pass misses contradictions, so a second reader checks the plan. This is the last step that writes plan sections, after every other section is written; the gap check of step 9 is written while the reviewer reads and recorded after the first `finish-propose`. A gap fix that adds or changes a claim means running `qrtx change review-packet --change <slug> --out` again and answering any new hint in `## Review`.
   1. Run `qrtx change review-packet --change <slug> --out` (without `--out` in plan mode, because it writes a file). It writes the packet and prints its path, the mechanical hints and the uncited files. The packet holds numbered claims, the cited code, the hints, and other code that uses the same on-disk data or symbols (scripts writing the same files, other callers of a constructor). Code marked `(uncited)` was never read by the plan. Open it before deciding a design still holds: a lock per instance does not protect files that another process or a second instance also writes. Two hints need special care:
      - `setting-unwired`: a new setting whose package is built in more than one way. Find the path production actually uses (the server's own constructor call), and make sure the setting and its off switch reach it.
      - `all-callers`: a claim that something holds for every caller. The packet shows each call site; check them one by one. A release that happens when a response body closes is not a `defer`.
      - `soft-mitigation-vs-promise`: a risk handled only by a warning, a log or a deferral while a check promises no loss. A warning does not prevent the loss: prevent it, or narrow the promise and name the case in Non-goals.
      - `used-before-created`: a new identifier (a code, key or symbol) is used by a phase before the phase that creates it. Move the creating task earlier, or say what the earlier phase does until it exists.
      - `unknown-ref`: an identifier the code does not have, or a pattern such as `x.manage.*` used where the code compares one exact value. Name the exact existing value, or add a task that creates it.
      - `existing-siblings`: a new identifier next to existing ones of the same family (`records.read` beside `records.view.any`). Reuse one, or say in a Decision why a new one is needed and how it relates to the old ones.
      - `uncovered-sites`: a task replaces or removes something used in files the plan never names, or its check searches a narrower path than the real sites. Cover every site, or widen the check.
   2. Give the packet to a reader with fresh context and no stake in the plan. Where you can start a subagent, give it the packet's path (in plan mode, the packet text) and the cited files only, tell it to read the packet, and to answer in the packet's format; while the reviewer reads, run `qrtx change finish-propose --change <slug>`, repair its faults and write the gap check of step 9, then apply the reviewer's findings and run `finish-propose` once more. Where you cannot start one, say in one line why (no agent tool, or a refusal) and re-read only the packet and the cited files, not your own notes.
   3. Apply each fix to the plan: a new or changed Decision, Acceptance bullet or Scenario, or a `needs user:` task. A fix may not defer or merely warn about a case that an Acceptance bullet, or a scenario promising no loss, still promises. Either handle the case, or narrow that bullet and name the case in Non-goals or Deferred. finish-propose rejects a `→ deferred` fix on a promised case that Non-goals and Deferred do not mention.
   4. Write `## Review` with one `- R<n> <claim ids> <conflict> → <fix>` line per finding. Every hint in the packet needs its own R line, even when it is not a conflict (`→ not a conflict because …`). Write `- None: <what was checked>` only when the reader found nothing and the packet had no hints. finish-propose rejects an unanswered hint.

7. **Verify contracts** when packages touched: `qrtx verify-ast`.

8. **Finish propose** — run `qrtx change finish-propose --change <slug>`. A run lists every fault; repair all of them before the next run. Propose is **not** done until this exits 0 (runs propose-context warnings, **verify**, and **score** JSON), and the gap check in step 9 has run.

9. **Gap check** — Once `finish-propose` exits 0, and before summarizing, run this check on the plan: "check for gaps, improvements, oversights and opportunities". Re-read the **User request**, **Acceptance**, Requirements, Scenarios, Decisions, Risks, Review and every phase file as one whole, then look for:
   - **Gaps**: an Acceptance bullet no task actually delivers, a requirement category from 5a that the request can hit but no scenario covers, a file or caller the tasks never name.
   - **Oversights**: an ordering problem between phases, a missing migration, doc, config or test task, a `verify:` line that cannot fail, an assumption nobody confirmed.
   - **Improvements**: a task that is too large to verify alone, a simpler design that meets the same Acceptance, a duplicated task.
   - **Opportunities**: nearby work worth doing now because the change already touches it, or work to defer on purpose.

   Record each finding in the plan as one line of a `## Gaps` section placed after `## Review`: `- G<n> <section> <finding> → applied: <what changed>`, `→ deferred: <where>` or `→ none: <why no change>`; write `- None: <what was checked>` when the check finds nothing. `finish-propose` checks that format and prints `gap check not recorded` while the section is missing. Apply those that fix the plan (a changed Decision, Scenario, Acceptance bullet or task). A finding that widens scope goes under **Deferred** or Non-goals, not into tasks, unless the user asks for it. Do not invent findings: when there are none, say so in one line. After any edit, run `qrtx change finish-propose --change <slug>` again until it exits 0. Skip this step for the `simple` band, and for `context` and `goldfish` passes that stop on a `needs user:` task, since they do not reach `finish-propose`.

10. **Summarize** — Slug, acceptance one-liner, gap-check findings (the `## Gaps` lines: applied and deferred), deferred slugs, next task; suggest `/sdd-apply`. When **Deferred** names work for later, offer `qrtx tracker from-deferred --change <slug>` to put it in the backlog.

    Before you ask for the go-ahead, run `qrtx config get pr_account`. When it prints a login, the go-ahead (plan approval or question) also names that account, and the go-ahead covers it for this change's PR only: the setting alone is not approval. Whoever opens the PR runs each `gh` write with that account's token for that one command, `t=$(gh auth token -u <login>) && GH_TOKEN="$t" gh …`, never runs `gh auth switch` and never prints the token, and asks the user when the account is not logged in or is not the one approved. An empty line means no account is set: the active one is used.

    Where `.sdd.yaml` sets `handoff_in_app: true`, read `references/handoff.md` in this skill's folder before you ask for the go-ahead: it says what that question names and what happens after it. Otherwise (the default) the question names push and PR only (and the PR account, when one is set), and after the go-ahead you suggest `/sdd-apply` and stop.

    **Native buttons:** in plan mode the `ExitPlanMode` approval is the go-ahead: the plan names push, PR, any PR account and sessions (run `qrtx config get pr_account` and read `handoff_in_app` first), and you ask no go-ahead question after it. In the `simple` band ask it with `AskUserQuestion`. Asking for a slug or description stays in prose; where the host has no `AskUserQuestion`, ask in prose.

**Deferring a question:** offer the user `qrtx change defer --change <slug> "<question>"` when a question needs an answer. It adds an unchecked `ask later:` task, which passes `finish-propose` but blocks `finish-apply` and `archive` until answered. Defer only a question whose answer would change no scenario, decision or task, and write the default you assume under Assumptions. Ask now when it would change one.

**No plannable goal**: answer in prose; offer slug + goal; scaffold after confirm.

**Score bands**

Read `score:` and `domain:` from propose-context.

- `simple`: the request names one file. One task and one validate line. No `### Phase` and no question.
- `context`: the request names no file. The reply asks one question about the open task. The only task in that pass is `needs user:` for that question. Do not run `finish-propose`.
- `goldfish`: the request itself states two checks, or another change overlaps. Ask the same way as `context`. The second reader still waits until no task is `needs user:`.
- A phase is one planned feature. The full list can be long. It is split across phases, not piled into one phase. The old 1-to-3 cap is not a storage limit.
- Before the answer, do not invent outcomes. After the answer, write the outcome bullets, copy them to Assumptions, and do not add a product the request did not name. Do not finish while a task starts with `needs user:`. Each phase stays `review` until the user accepts it. Apply implements a phase only when the roadmap line says `accepted`.
- `qrtx` classifies each paragraph and each file token. A line that already says `later`, `accept`, or a file name is classified by rule. `goes first` or `first thing` is a sequence note on the previous phase, not a phase and not Deferred. Other lines go to the classifiers the host configures, if any; with none, each becomes a phase. Do not add a phase the classifier did not return.

**Guardrails**

- Manifest must show whether the **original request** would be addressed.
- The project's constitution (`qrtx constitution show`) is binding; its own contributor docs (README, CONTRIBUTING, AGENTS.md, CLAUDE.md) say how to build and test.
