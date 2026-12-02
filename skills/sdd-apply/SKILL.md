---
name: sdd-apply
description: Implement tasks from an SDD change manifest. Use when the user runs /sdd-apply or asks to build an active SDD slug.
---

Implement tasks from `sdd/changes/<slug>/change.sdd.md`.

**CLI:** run `qrtx …` with your shell tool from the project root, with no `QRTX_REPO` and no `cd` elsewhere. `sdd/changes/` lives in the open project so that project's git tracks it. Allow long timeouts for test commands. If `qrtx` is not on `PATH`, stop and tell the user to install it (`go install github.com/millerscout/qrtx/cmd/qrtx@latest`).

**Steps**

1. Resolve slug — confirm manifest exists; `qrtx change status --change <slug>`.
   - **Claim the work** so other sessions on this machine do not pick it up: `qrtx sync claim <slug>/<task id>` for the task you start (and `qrtx sync claim <backend>:<id>` for each issue under `issues:`). If it prints `sync not enabled; claim skipped`, carry on. If it fails naming another session, stop and tell the user who holds it instead of working on it. Release each claim with `qrtx sync claim <key> --release` when its task is done or you stop.
2. Read the spec before coding. When the manifest has these sections, read **Scenarios** (`- S<n> WHEN … THEN …`), **Decisions** (`- D<n> … Rejected: …`), **Risks** (including any `Deploy:` and `Rollback:` lines) and **Review**.
   - For each task or Validate line that cites `covers S<n>`, write or extend the test that proves that scenario's THEN, and mark the line `- [x]` only when that test passes. `finish-apply` fails with `scenarios not covered by a checked task: S…` while any scenario is cited only by unchecked lines.
   - Never implement against a Decision, and never use an approach the Decision lists as `Rejected:`. If a Decision proves wrong during apply, stop and ask the user; do not silently change the design.
   - Follow the `Deploy:` line when you deploy, and keep the `Rollback:` path working. Treat **Review** findings as constraints on the code.
   - Treat each **Constitution** line (`- C<n> <rule> → …`) like a Decision: do the work it names. When `qrtx constitution show` lists rules, re-read them before coding; if implementing a task would break one, stop and ask the user.
3. Implement — read **User request**, **Acceptance**, **Validate**, and `open_phase` from `qrtx change status`. A `review` phase is not open. Implement the phase only when its roadmap line says `accepted`. Read the roadmap and that phase file. Run the test named in the phase, then mark its tasks `- [x]`. When the test passes, the phase is complete: read status again and implement the next open phase in the same apply. Keep going until no phase is open. A failed test stays on that phase; do not start the next one, and do not ask the user to continue.
   - **Route each open phase** — before implementing it, run `qrtx change route --change <slug> --json` and take the entry whose `phase` equals `open_phase`. A change without phase files has one entry with an empty `phase`: treat its open tasks as one phase. Then follow the first case that applies:
     - **The command fails:** apply as above and record nothing. Tell the user what failed, unless the error only says the subcommand is unknown (an older `qrtx`).
     - **`configured` is false:** apply as above and record nothing.
     - **`enabled` is false:** apply as above, in this session. Record each attempt without `--model`.
     - **`enabled` is true and you cannot start a subagent on a chosen model:** apply as above, tell the user the tier was not applied, and record each attempt without `--model`.
     - **`enabled` is true and you can:** start a subagent on the entry's `model` and wait for it. It sees only your brief, so give it the manifest path, the phase file, the User request and Acceptance, the Decisions with their `Rejected:` alternatives, the Risks, Review and Constitution lines, the scenarios its tasks cover, and the guardrails below. Tell it to implement only this phase, and not to mark tasks, run `finish-apply`, commit, or claim and release work: you keep the claims. When it returns, run the phase test yourself, mark the tasks only if it passes, and record the attempt with `--model`.
   - **Record an attempt** after you run the phase test: `qrtx change route-log --change <slug> --phase <id> --attempt <1|2> --result <pass|fail>`, plus `--model <name>` for the model the subagent ran on and `--agent <id>` when you know the subagent's id. `<id>` after `--phase` is the entry's `id`; omit `--phase` when it is empty. If recording fails, tell the user and carry on.
   - **Retry once** — only when a `standard` phase whose tier was applied fails its test: start one more subagent on `models.strong` from the same route output. Keep the first attempt's edits, add the failing test output to the brief, and record it as `--attempt 2`. If that also fails, or a `strong` phase fails, stop the apply as for any failed test.
4. Complete **Validate** (`V1.x`) harnesses before `status: complete` (use backticks around shell commands in manifest lines for `run-validate`).
5. **Finish apply** — `qrtx change finish-apply --change <slug>` (verify, scenario coverage, the diff check, verify-ast when `packages:` set, run-validate for pending V1.x). Apply is **not** done until exit 0.
   - **Diff check:** it compares the files git shows as changed (against the merge-base with the default branch, plus uncommitted and untracked files) with the file paths your tasks name. It prints `diff check:` lines for a ticked task that names a file the diff leaves alone, and for a changed file no task names. Name each file you change in a task, in backticks, so the plan matches the work. A task that touches no file takes a `{: nodiff}` line under it. `diff_check: warn|fail|off` in `.sdd.yaml` sets whether a finding only warns (the default), fails, or the check is off. When it flags something, tick or fix the task, or add the file to a task, then run `finish-apply` again.
6. When all tasks are checked and status is **complete**, run `/sdd-archive <slug>` on this same branch **before the PR is opened for review or merged**, so one PR carries the code, the archive move and the contract edits. Do not leave the archive for a later commit or PR.

**Guardrails:** stay scoped to the manifest; the project's constitution is binding; follow the project's own docs (README, CONTRIBUTING, AGENTS.md, CLAUDE.md) for build, test and deploy.
