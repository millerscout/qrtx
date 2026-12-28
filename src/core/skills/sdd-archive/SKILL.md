---
name: sdd-archive
description: Archive a completed SDD change. Use when the user runs /sdd-archive.
---

Archive after all **Tasks** and **Validate** are `- [x]` and manifest `status: complete`.

**CLI:** run `qrtx …` with your shell tool from the project root, with no `QRTX_REPO` and no `cd` elsewhere. The archive stays in the open project's git. If `qrtx` is not on `PATH`, stop and tell the user to install it (`go install github.com/millerscout/qrtx/src/qrtx@latest`).

**Steps**

1. `qrtx change status --change <slug>` — confirm complete.
2. Optional: `qrtx change run-validate --change <slug>` if V1.x not yet run.
3. Run the project's local check, as its constitution or contributor docs name it (its test suite where they name none), when runtime code changed, and do not run a whole suite that they leave to CI (the local check or a whole-tree run that passed in this session after the last code edit is not repeated), plus any check the constitution (`qrtx constitution show`) or the change's **Constitution** lines require before a change is done.
4. Archive: `qrtx change archive <slug> --run-validate`. Add `--quick-check` to run the `quick_check` command from `.sdd.yaml` before the move (opt-in; may be slow).
5. Report path under `sdd/changes/archive/`, and the package contracts that gained a `## Behaviour` block. Tell the user to start the next change in a new session: the archive removes the change's `handoff.md`, and a fresh session does not carry this change's context. Where the project sets `handoff_in_app: true` in `.sdd.yaml`, only the root starts sessions, one for each phase that needs one and one for validation, under the one go-ahead. A child, started by the root to build or validate, starts no session and archives nothing: it reports to the root and stops, and once the PR is open its last message starts with the PR link and then lists the follow-ups left, and the root continues and archives it. Inside Orca no session archives another: an Orca session closes its own chat by `handoff_close` (default `always`; see the sdd-apply skill), and the go-ahead need not name archiving for that.
6. **Claims:** release this change's claims with `qrtx sync claim <key> --release` (keys `<slug>/<task id>` and the issue refs under `issues:`), so other sessions see the work as free. `sync not enabled; claim skipped` means there is nothing to release.
7. **Tracker:** when the manifest lists `issues:`, archive comments on each linked issue and, unless another active change still links it, marks it completed. When `tracker.review_status` is set (for example `In Review`), archive moves the card there instead, because the PR is not merged yet; after the merge, run `qrtx change cleanup <slug>` from the main checkout, once any child sessions have ended their turns: it lands the card, releases the claims and removes the merged worktree and local branch. When it refuses or a step fails, read the reason and tell the user; do not work around it by hand. (`qrtx tracker land` still completes the cards of archived changes by itself.) A tracker failure never stops the archive. If the output says `tracker: <n> pending`, report it and show `qrtx tracker outbox`; the next `qrtx tracker` command retries.

8. **Sync the base** (when `.sdd.yaml` sets `pr_sync: rebase` or `merge`; constitution Rule 9): commit the archive move and the contract edits, then run `qrtx change sync-base`. It fetches origin and rebases onto or merges the default branch, and prints `up to date with <ref>` when there is nothing to do. On a conflict it stops with git mid-rebase or mid-merge and lists the files: fix each one, finish it in git (`git rebase --continue` or `git commit`), run `qrtx change sync-base` again, and then re-run the local check of step 3, since the change is archived and `finish-apply` no longer finds it. `pr_sync: rebase` refuses once the branch is pushed; use `merge` then. Never force-push to publish a rebase. Do this before the PR is opened.

**Questions:** when you need an answer from the user and the work can go on without it, offer to defer it: `qrtx change defer --change <slug> "<question>"` adds an unchecked `ask later:` task. `finish-apply` and `archive` do not pass while one is open. Ask directly when the answer would change what you do next.

**Living specs:** archive appends the change's Requirements and Scenarios, with ids prefixed by the slug, to the `## Behaviour` section of each touched package's `contract.sdd.md`. Touched packages are those in `packages:` plus the dirs of cited files that have a contract. It is idempotent, and the `sdd` export block is left untouched. Commit those contract edits with the archive move, on the branch that holds the code, so the same PR carries both. Only a change that already merged unarchived is archived in its own follow-up PR. The next `qrtx change propose-context` shows them as `existing_behaviour`.

**Note:** `archive` always runs manifest **verify** inside the CLI; `--run-validate` executes unchecked allowlisted V1.x commands.
