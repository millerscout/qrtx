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
4. Complete **Validate** (`V1.x`) harnesses before `status: complete` (use backticks around shell commands in manifest lines for `run-validate`).
5. **Independent critic (larger changes only).** When the diff touches more than three files (`git diff --name-only` against the merge-base, plus untracked), and you can start a reviewer agent with a clean context, run `qrtx change critic-packet --change <slug>` and give that reviewer only its output: not the manifest, your notes or this conversation, and tell it not to open anything under `sdd/`. The packet lists the promised behaviour (Acceptance, Requirements, Scenarios), the checks the plan named, and the diff, and leaves out Decisions, Assumptions and Risks on purpose.
   - Give the reviewer a shell in the working tree. The research behind this step found the gain comes from a critic that runs the deliverable and tries cases the author missed, not from one that only reads the diff. It must not edit tracked files or run commands that write plan state, and it runs narrow checks, not a whole suite, following the project's docs for anything with side effects.
   - When you can choose, use a different and cheaper model than the one that wrote the change. The reported cost saving assumes that; with a critic as costly as the author, expect a larger bill.
   - The reviewer answers with `- F<n> … → <fix>` lines or `- None: …`. Fix each finding that names a promise the diff does not deliver or breaks, and say in your report which findings you set aside and why.
   - Do this once per apply, not once per phase. Skip it for a small change or when you cannot start a separate reviewer: asking yourself is not independent. The three-file gate and running it by default are this project's choices, not results of that research; keep a note of its findings and cost on the first few changes.
6. **Finish apply** — `qrtx change finish-apply --change <slug>` (verify, scenario coverage, the diff check, verify-ast when `packages:` set, run-validate for pending V1.x). Apply is **not** done until exit 0.
   - **Diff check:** it compares the files git shows as changed (against the merge-base with the default branch, plus uncommitted and untracked files) with the file paths your tasks name. It prints `diff check:` lines for a ticked task that names a file the diff leaves alone, and for a changed file no task names. Name each file you change in a task, in backticks, so the plan matches the work. A task that touches no file takes a `{: nodiff}` line under it. `diff_check: warn|fail|off` in `.sdd.yaml` sets whether a finding only warns (the default), fails, or the check is off. When it flags something, tick or fix the task, or add the file to a task, then run `finish-apply` again.
7. When all tasks are checked and status is **complete**, run `/sdd-archive <slug>` on this same branch **before the PR is opened for review or merged**, so one PR carries the code, the archive move and the contract edits. Do not leave the archive for a later commit or PR.

**Guardrails:** stay scoped to the manifest; the project's constitution is binding; follow the project's own docs (README, CONTRIBUTING, AGENTS.md, CLAUDE.md) for build, test and deploy.
