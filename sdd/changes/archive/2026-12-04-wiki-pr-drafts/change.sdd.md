```change
name: wiki-pr-drafts
status: complete
packages: []
issues: ["file:sdd-n3hhwc"]
```

## Why

`qrtx docs` writes generated chunks straight into the wiki directory. When that directory is tracked in git, a team wants to review generated docs like any other change, not find them already in the working tree. This change adds a `pr` mode: publishing commits the changed pages and assets on a branch cut from the base branch, pushes it and opens a draft pull request, without touching the user's checkout.

## User request

{: id="user-request"}
wiki-pr-drafts: generated chunks proposed as a pull request instead of written directly.

`wiki-pr-drafts`: generated chunks proposed as a pull request instead of written directly.

Deferred from qrtx change `docs-gen-wiki-adapter`.

Tracker: `file:sdd-n3hhwc`

Answer from the user: the pull request goes to this same repository, with a tracked wiki directory.

## Acceptance

- With `docs.wiki.mode: pr` and a `docs.wiki.root` set in `.sdd.yaml` that git does not ignore, publishing a change pushes a branch `docs/<slug>` holding only the changed pages and assets and opens a draft pull request; the current branch, the index and every tracked file stay as they were, except the `## Wiki` tick in the change's manifest.
- When nothing changed against the base branch, no branch and no pull request is made, and the publish counts as done.
- A failed push or a missing `gh` leaves the publish queued, the checkout untouched, and names the command that retries it; a retry never opens a second pull request for the same slug.
- Without `docs.wiki.mode`, or with `direct`, publishing behaves exactly as before.

## Requirements

- Q1 In `pr` mode, publish SHALL write the generated pages and assets to a branch `docs/<slug>` in a temporary worktree, push it and open a draft pull request, and SHALL NOT change the user's current branch, index or any tracked file other than the `## Wiki` tick; local ignored output (`docs/generated`, docs state) is still written.
- Q2 In `pr` mode, publish SHALL make no branch and no pull request when the generated content equals the base branch's wiki content, SHALL tick `## Wiki`, and SHALL remove the queue entry.
- Q3 In `pr` mode, publish SHALL refuse when `docs.wiki.root` is unset, is ignored by git (`git check-ignore`) or lies outside the repository, or when `docs.wiki.mode` is not `direct` or `pr`, and SHALL write nothing. A root with no tracked file yet is allowed.
- Q4 A failure at any git or `gh` step SHALL leave the queue entry in place, remove the temporary worktree, and print the retry command; the `## Wiki` task SHALL be ticked only after the pull request exists or nothing needs one.
- Q5 Publishing a slug that already has an open `docs/<slug>` pull request SHALL reuse it: it pushes a normal (never forced) commit when content changed, opens nothing when the branch already holds the content, and reports the same URL. A slug whose earlier pull request is closed or merged SHALL get a fresh branch, never a reused one.
- Q6 `direct` mode, and a repository with no `docs.wiki.mode`, SHALL behave as before and SHALL NOT run `git` or `gh`.
- Q7 `qrtx docs status` SHALL show the wiki mode.
- Q8 `qrtx docs gen` SHALL keep writing the wiki root in the working tree in every mode, and in `pr` mode SHALL NOT retry the publish queue, so no branch or pull request comes from `docs gen`.

## Scenarios

- S1 (Q1) WHEN mode is `pr`, the wiki root is tracked and publish runs for slug X with changed content THEN the remote has branch `docs/X` with one commit touching only files under the wiki root, a draft pull request URL is printed, `git branch --show-current` is unchanged, and `git status` differs only by the `## Wiki` tick in the manifest.
- S2 (Q2) WHEN the generated content equals the base branch's wiki files THEN no branch is pushed, no pull request is opened, the output says the wiki is up to date, `## Wiki` is ticked and the queue entry is removed.
- S3 (Q3) WHEN mode is `pr` and `docs.wiki.root` is unset or ignored by git, as the default `docs/wiki` is THEN publish fails naming `docs.wiki.root` and `docs.wiki.mode`, writes nothing, and the entry stays queued.
- S12 (Q3) WHEN mode is `pr`, the root is not ignored and no file under it is tracked yet THEN publish proceeds and the pull request adds the files.
- S4 (Q3) WHEN `docs.wiki.mode` is `draft` THEN the command fails naming `docs.wiki.mode` and the two valid values.
- S5 (Q4) WHEN the push fails, or `gh` is not on PATH THEN the entry stays queued, no temporary worktree is left, the checkout is unchanged, `## Wiki` is not ticked, and the output names `docs publish --retry`.
- S6 (Q5) WHEN slug X is published again (queued again, or retried after the pull request opened but the tick or queue removal failed) and an open pull request exists for `docs/X` and content changed THEN one new commit is pushed on top of the branch without force, no second pull request is created, and the same URL is printed.
- S7 (Q5) WHEN the open pull request already has this content THEN nothing is pushed and the URL is reported.
- S13 (Q5) WHEN the pull request for `docs/X` is closed or merged and X is published again THEN a new branch `docs/X-2` is cut from the base and gets its own draft pull request, and the old branch is untouched.
- S14 (Q5) WHEN `docs/X` is on the remote with this content but no open pull request exists, because `gh pr create` failed earlier THEN the pull request is opened with no new commit.
- S8 (Q6) WHEN mode is unset or `direct` THEN publish writes the wiki root as before and no `git` or `gh` process starts.
- S9 (Q4) WHEN the pull request is opened THEN the `## Wiki` task of the change is ticked and the queue entry is removed.
- S11 (Q8) WHEN mode is `pr` and `qrtx docs gen` runs with a queued publish THEN the wiki root in the working tree is written as before, no `git` or `gh` process starts, and the queue entry is still there.
- S10 (Q7) WHEN `qrtx docs status` runs with mode `pr` THEN it prints `wiki mode: pr`, and with no setting it prints `wiki mode: direct`.

## Decisions

- D1 A new setting `docs.wiki.mode` (`direct` default, `pr`), with an optional `docs.wiki.base`. Rejected: a new wiki driver, because the pages are still written by the `fs` engine and only where they land differs.
- D2 The write goes through a temporary `git worktree` on a new branch cut from the base, with the existing `PublishDocs` writing to an `fs` store rooted in that worktree. Rejected: switching branches in the user's checkout, because it would disturb uncommitted work.
- D3 The base is `docs.wiki.base` when set, else the branch `origin/HEAD` points at; with neither, publish fails naming `docs.wiki.base`. It does not reuse the `main`/`master` fallback of `defaultBranchRef`, and it runs `git fetch origin <base>` before the cut and the comparison. Rejected: assuming `main`, because a repository may use another name.
- D4 The pull request is opened with `gh pr create --draft`, and an existing one is found with `gh pr list --head docs/<slug>`. Rejected: calling the GitHub API directly, because `gh` already holds the user's login and qrtx stores no token.
- D5 A branch is never force-pushed, and no local branch is created: the worktree is detached and pushed by refspec. A remote branch is adopted only when its open pull request carries the title qrtx gives this slug, or, with no pull request, when its last commit has qrtx's subject for this slug and its diff stays under the wiki root; any other docs/<slug>-<n> is skipped. A branch with an open pull request is checked out from the remote and receives a new commit, and stays on its old base. A branch whose pull request is closed or merged is left alone and the next publish uses `docs/<slug>-<n>` with the next free number. Rejected: recreating the branch each time, because that would discard a reviewer's commits, and deleting old branches, because qrtx does not remove what others may hold.
- D6 Generation still reads the user's checkout; only the write goes to the worktree. Rejected: generating inside the worktree, because the archived change being documented may exist only on the current branch.
- D7 The `## Wiki` tick and the queue removal wait for the pull request to exist, or for the check that nothing changed. The tick edits the manifest in the user's checkout, and `WriteDocsHTML` and `RecordDocsState` still write their ignored local output. Rejected: ticking on commit, because a local branch is not a proposal.
- D8 `docs gen` stays a local write and skips the queue retry in `pr` mode. Rejected: routing `docs gen` through the pull request path, because it runs often, takes no slug of its own to name a branch, and is how a user previews pages before any review.

## Risks

- Two slugs published back to back both change the shared architecture and workflow pages, so their pull requests can conflict → each new branch is cut from the current base; a conflict is resolved by merging one and closing the other, and the next publish of that slug cuts a fresh branch (D5); automatic rebasing and a command to re-queue a slug are Non-goals.
- `gh` is missing or not logged in → the entry stays queued and the message names the cause and the retry command (S5).
- A crash leaves a temporary worktree → it is created under a name qrtx owns and `git worktree prune` plus a removal at the start of the next run clear it.

Deploy: n/a (the setting is off unless set; an older qrtx ignores `docs.wiki.mode`).

Rollback: n/a (`git revert` removes the mode; branches and pull requests already opened stay and are closed by hand).

## Observed

New names this plan adds, absent from the repository today: `Mode`, `Base`, `WikiMode`, `PublishDocsPR`, `docs.wiki.base`, `docs_pr.go`, `docs_pr_test.go`, `git fetch`. `docs_config.go` defines `DocsWikiConfig` with `Driver` and `Root` and `OpenDocsWiki`, which opens the `fs` store at `docs/wiki` by default; `.gitignore` ignores `/docs/wiki/`, so the default root cannot be committed. `docs_queue.go` has `RetryDocsQueue` and `publishOne`, which call `OpenDocsWiki`, `GenerateDocs` and `PublishDocs`, then `TickWikiTask`; an entry is removed only after the wiki accepted the pages. `docs_gen.go` has `PublishDocs(store, out)`, which skips content that already matches. `cli/docs.go` `runDocsGen` opens the store with `OpenDocsWiki`, calls `RetryDocsQueue` and then `PublishDocs` directly, so `docs gen` is a second writer of the wiki root. `cli/docs.go` also has `publishDocsAfterArchive` (queues and tries once at archive) and the `docs status` printer. `diffcheck.go` has `gitOut(dir, args...)`, the existing git helper. No Go file in the repository runs `gh`. `docs/config.md` and `docs/wiki-protocol.md` document `docs.wiki`, and `CHANGELOG.md` has an Unreleased section. `cli/docs_test.go` holds the docs command tests.

## Assumptions

- The user's remote is on GitHub and `gh` is installed and logged in; other hosts are not supported in `pr` mode.
- Archive in `pr` mode opens the pull request once, from the queue, like any publish.

## Non-goals

- A separate wiki repository, and the object-store drivers.
- Rebasing or merging conflicting `docs/<slug>` pull requests.
- Marking the pull request ready, merging it, or deleting its branch.
- Hosts other than GitHub.
- A command to re-queue a slug by hand.

## Deferred

- None beyond the backlog items `wiki-object-store`, `docs-gen-drawio` and `wiki-llm-enrich`.

## Tasks

### Phase 1 Publish as a draft pull request accepted

- [x] 1.1 In `docs_config.go` add `Mode` and `Base` to `DocsWikiConfig`, a `WikiMode` helper that returns `direct` or `pr` and errors on any other value naming `docs.wiki.mode`; verify: `go test . -run DocsPR`; covers S4,S8
- [x] 1.2 Add `docs_pr.go` with `PublishDocsPR` that checks the root is set, not ignored and inside the repository, resolves the base after `git fetch`, creates the temporary `git worktree`, writes through `PublishDocs` into an `fs` store at the worktree root, picks `docs/<slug>` or the next free `docs/<slug>-<n>`, commits only if something changed, pushes without force, finds or opens the draft pull request with `gh`, and always removes the worktree; verify: `go test . -run DocsPR`; covers S1,S2,S3,S5,S6,S7,S12,S13,S14
- [x] 1.3 Make `publishOne` in `docs_queue.go` call `PublishDocsPR` when the mode is `pr`, keep the direct path untouched, and tick `## Wiki` and drop the entry only after the pull request exists or nothing changed; verify: `go test . -run DocsPR`; covers S2,S5,S8,S9
- [x] 1.4 Add `docs_pr_test.go` with a temporary git repository, a bare remote and a stub `gh` script on PATH; verify: `go test . -run DocsPR`; covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S12,S13,S14
- [x] 1.5 In `cli/docs.go` print `wiki mode:` in `docs status`, skip the queue retry in `runDocsGen` when the mode is `pr`, and add tests in `cli/docs_test.go`; verify: `go test ./cli -run Docs`; covers S10,S11
- [x] 1.6 Document `docs.wiki.mode` and `docs.wiki.base` in `docs/config.md` and `docs/wiki-protocol.md`, and add the Unreleased entry to `CHANGELOG.md`; verify: manual: the entry names `docs.wiki.mode`; covers S1

## Validate

- [x] V1.1 `go test . -run DocsPR` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S12,S13,S14
- [x] V1.2 `go test ./cli -run Docs` covers S10,S11

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `wiki-pr-drafts`, planned before any code.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same PR as the code, after task 1.6 and V1.2.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 use `-run` filters.

## Review

- R1 Q2,Q4,D7,S2 a no-change publish would stay queued because the tick waits for a pull request → Q2, Q4, D7 and S2 now remove the entry and tick when nothing needs a pull request.
- R2 Q1,A1,S1,D7 the publish path also writes `docs/generated`, docs state and the `## Wiki` tick in the checkout → Q1, A1, S1 and D7 now name the tick and the ignored local output.
- R3 K1,D5,S13 an existing branch is not re-cut, and a closed pull request's branch would be reused → D5 and Q5 say the old base stays and a closed or merged branch gets a fresh `docs/<slug>-<n>`; S13 added; K1 rewritten; re-queue by hand is a Non-goal.
- R4 Q3,A1,S3,S12 `tracked` refuses a first publish → Q3 and A1 require a root that is set and not ignored; S12 added.
- R5 D3 `defaultBranchRef` falls back to main or master → D3 says it is not reused and that publish fetches first.
- R6 Q5,S6,S7,S14 retry wording and a push that succeeded before `gh pr create` failed → S6 and S7 reworded; S14 added.
- R7 Q3,M2 archive publishes only when `docs.wiki.driver` or `docs.wiki.root` is set → Q3 refuses `pr` mode without `docs.wiki.root`.
- R8 cli/docs.go:116 the `docs/generated` line → not a conflict because `docs gen` keeps writing it (Q8); the publish case is covered by R2.
- R9 Q8,S11 `docs gen` retries the queue before generating → not a conflict because D8 and task 1.5 skip the retry in `pr` mode.
- R10 C2,C3 constitution rules → not a conflict because V1.1 and V1.2 use `-run` filters and the archive step follows task 1.6.
- R11 D5,S13 the critic found slug-suffix collisions, foreign content on a branch, a stale worktree and a user's own local branch → D5 now names the adoption test, detached worktree and refspec push; tests `TestDocsPRForeignBranches` and `TestDocsPRStaleWorktreeAndLocalBranch` added.
