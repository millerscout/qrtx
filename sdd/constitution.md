# Constitution

Standing rules for changes to `github.com/millerscout/qrtx`. Each `##` heading is
a rule; a plan's `## Constitution` section says how it meets each rule it touches
(`qrtx constitution show`).

## Rule 1: sdd plans with sdd

Every change to this repository starts as an sdd plan in this repository:
`sdd/changes/<slug>/change.sdd.md`, written with `/sdd-propose` (or
`qrtx change new` plus `propose-context`) and passed through
`qrtx change finish-propose` before any code changes. Apply it with `/sdd-apply`
and file it with `/sdd-archive`, so the finished change lands in
`sdd/changes/archive/` and its promises reach the package contract.

This holds when the request comes from another project. A project that needs a
qrtx change (a new flag, a bench row, a fixture) names it in its own plan as a
dependency; the work itself is planned here, not as task lines in that
project's plan. The other project picks it up with `go get` after the release.

Exempt: release tags, CHANGELOG entries for a change already archived here, and
typo-only edits to docs. Say which exemption applies in the commit message.

## Rule 2: plan, code and archive in one PR

A change's plan, its code and its archive land together, on one branch and in
one pull request. Do not commit, push or open a PR that holds only the plan: a
plan stays uncommitted (or a local commit that is never pushed) until its code
is ready, and the first push carries all three. Exempt: a plan whose whole
change is the plan (a constitution edit, a docs-only change) is its own
implementation.

A change is archived on the same branch, and in the same pull request, that
implements it. After `qrtx change finish-apply` exits 0, run `/sdd-archive <slug>`
and commit the archive move and the contract `## Behaviour` edits with the code,
before the PR is opened for review or merged. A PR that merges code while its
plan still sits active in `sdd/changes/` breaks this rule.

Fallback: a change that already merged unarchived is archived in its own
follow-up PR, which says so in its title.

## Rule 3: Validate lines are targeted

A change's Validate lines name a targeted test: a `-run` filter or one package,
and in `src/core` and `src/core/cli` always a `-run` filter.
`qrtx change finish-apply` re-runs every Validate line, so a line that runs
`go test ./...` re-runs the whole suite on every apply. The full suite is left
to CI and the nightly job: on a developer's machine neither an agent nor a
Validate line runs it, or all of one of those two packages. The local check is
`go run ./scripts/shorttest`, which tests what changed.

## Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push

An agent edits files with the Edit tool, not scripted find-and-replace heredocs, and never chains an edit with a test run, git commit or git push in one command. A chained command hides which step was slow and where it failed.

Mass edits and renames use a proper tool too, by job:

- Many occurrences in one file: the Edit tool with `replace_all`.
- Renaming or moving a file: `git mv`, so history follows it.
- Renaming a symbol across files: `gopls rename`, or `gofmt -r` for a rewrite rule.
- The same exact pattern in many files: `sed` or a similar tool only as its own command, followed by reading the diff before anything else runs.

An ad-hoc `python3` or shell script that rewrites files is not one of these.

## Rule 5: Long test runs go in the background

A test run longer than about a minute runs in the background while the agent keeps working, and the agent reads the result when it finishes.

## Rule 6: Leave no empty or useless folders

An agent removes the folders it created when its work ends: a worktree folder (`git worktree remove`, then the folder itself if anything is left, such as `.sdd` state that a hook wrote into it), scratch and temporary directories, and any folder that is empty or holds only generated state nobody reads. Before reporting its work done the agent checks `git worktree list` and a listing of the parent folder, and removes what it finds that it created. It changes directory out of a worktree before removing it, because a hook run with the removed folder as the working directory can write the folder back. A folder the agent did not create is left alone and mentioned.

## Rule 7: One go-ahead per change between plan and PR

A change needs at most one go-ahead between its accepted plan and its pull request. That one go-ahead covers scope, starting the implementation session, pushing, opening the PR and accepting every phase of the plan; the agent writes `accepted` on each roadmap line when it arrives. It names push and PR in the user's own words, or the agent asks once, naming both. It is void when scope grows or a Decision is changed, and the agent asks again. It never covers a Decision that proves wrong, a task that would break a rule, or a waiting constitution proposal: those stop and ask, as `sdd-apply` says. A request that names one file and one check (the simple band) skips plan mode: the agent writes the one-task plan, runs `finish-propose`, then edits.

## Rule 8: Credentials are saved by reference, never by value

A credential is named, never written down. A file, flag, URL, log line, outbox entry, plan or doc holds a reference to where the value lives, and core fetches the value at the moment of use. The places, in order of preference:

1. No stored secret: a gateway or workload identity (`oidc.yaml`, `login.yaml`, CI workload identity).
2. A person's static key: the OS keychain (`token_keychain`), or a `token_command` that reads their own manager (`op read`, `gcloud secrets versions access`, `vault kv get -field`, `pass show`).
3. A server's shared key: the platform secret manager, mounted as a file (a rotating mount, or a pinned version when it is an environment variable).

Files that name credentials are mode 0600 in a 0700 directory and are written through one helper. A key never travels in a command-line flag, a URL or a plan. A static secret carries an owner, an expiry and a rotation note where it is named. A plan that adds or moves a credential says where it lives in a `C8 -> ...` line, and CI runs a secret scanner so the rule is more than words.

Exempt: a clearly fake value in a test (for example one starting `fake-`, allowed in `.gitleaks.toml`). Fallback: when no keychain exists (a headless server), use a mounted file or `token_command`; never an inline value.

## Rule 9: Sync the base before the PR

When `.sdd.yaml` sets `pr_sync` to `rebase` or `merge`, the agent runs `qrtx change sync-base` after the archive commit and before the PR is opened or the branch is pushed for review. The command fetches origin and brings the branch up to date with the default branch. If it stops on a conflict, the agent fixes the conflicted files, finishes the rebase or merge in git, runs `qrtx change sync-base` again until it says the branch is up to date, and re-runs the project's tests, because the change is archived by then and `finish-apply` no longer finds it. The agent never force-pushes to publish a rebase. With `pr_sync` unset or `off` the rule does not apply.
