```change
name: audit-token-trims
status: complete
packages: []
issues: ["kaneo:jcnzg1j359po9j9st1dxc2z6", "kaneo:wjneqrmexsxnfce81czg7mlc"]
```

## Why

A token audit of this repo's sessions (2026-12-29) found the cost is mostly context size times requests. One session that built two small changes cost 37.3M tokens over 188 requests, 97% of it cache reads, with a peak of 294k. The prepare line fired at 203k. After `handoff-closes-old-chat` was archived, the same session went on into `update-list-no-skills-label` and re-read that context on every request. `qrtx change archive` already prints "start the next change in a new session", but nothing repeats it when the next prompt arrives.

qrtx's own output adds avoidable bytes too. 72% of the `propose-context` text is backlog, and it includes the change's own card. Each `--json` backlog entry carries a ~150-character Kaneo URL. The components block repeats its callers and callees as a Mermaid diagram. The review and critic packets pass through the session and are pasted into the reviewer's prompt. `sdd-apply` runs the 2s `propose-context` only to read `pr_mode`. The Kaneo list also fetches every deferred description one at a time, before it filters.

The approach: a one-time hook line on the first prompt after an archive, leaner propose-context output, packets written to a file with a short summary on stdout, `qrtx config get pr_mode` in `sdd-apply`, and a Kaneo list that fetches descriptions only for the tasks it returns. Build with Sonnet through the handoff (`handoff_model` is `claude-sonnet-5-6`).

## User request

{: id="user-request"}
"do check for optimizations and token optimization", then, after the audit report: "do plan all and handoff to be fixed with sonnet". Plan all the qrtx-code findings of the audit as one change:

1. The rotate hook prints the handoff line right after a change is archived, so the next change starts in a fresh session.
2. The propose-context backlog drops the change's own linked cards, shortens cards linked by other active changes, and drops the per-entry `url` in `--json`. The components block drops the Mermaid diagram that repeats callers and callees.
3. `review-packet --out <file>` (and `critic-packet`), so the cold reviewer reads the packet from a file instead of the session pasting it.
4. `sdd-apply` reads `pr_mode` with `qrtx config get pr_mode` instead of `propose-context`.
5. The Kaneo list fetches deferred descriptions only for tasks that pass the filter (card `kaneo:wjneqrmexsxnfce81czg7mlc`).

The build is done by Sonnet sessions started through `qrtx change handoff`. The plan was approved in plan mode on 2026-12-29, with push, PR as `millerscout`, starting build and validation sessions, and archiving the children that hand back.

Tracker: `kaneo:jcnzg1j359po9j9st1dxc2z6`, `kaneo:wjneqrmexsxnfce81czg7mlc`

## Acceptance

- A1 After `qrtx change archive <slug>` in a session, the next prompt in that session gets one hook line. The line names the archived change and the context size, and asks to start other work in a fresh session. It shows once, unless the ceiling line is due on that prompt; that line asks for a new session anyway.
- A2 `qrtx change propose-context` lists no backlog card that the change itself links. A card linked by another active change shows as one line naming that change, with no description. `--json` backlog entries have no `url`. Components show callers and callees, with no Mermaid diagram.
- A3 `qrtx change review-packet` and `critic-packet` take `--out`. The packet goes to a file in qrtx's state folder, and stdout holds only the path, the size, and what the author must still answer: the hints and uncited touches, or the critic's truncation note.
- A4 `/sdd-apply` reads `pr_mode` with `qrtx config get pr_mode`. The propose and apply skills tell the session to give the reviewer the packet's path, not its text.
- A5 The Kaneo list fetches a deferred description only for tasks that pass the filters that do not read text, a few at a time, and returns the same issues as before.

## Requirements

- Q1 `qrtx change archive` SHALL mark the session that ran it. The next prompt-submit hook of that session that can read the context size SHALL print one archived line and clear the mark, unless the ceiling line is due on that prompt, in which case it prints the ceiling line and clears the mark.
- Q2 The propose-context backlog SHALL leave out cards the change links, SHALL show cards linked by other active changes as one line naming that change, and SHALL carry no per-entry `url`.
- Q3 Propose-context components SHALL carry callers and callees with no diagram.
- Q4 `review-packet` and `critic-packet` SHALL write the packet to a file when given `--out`, and SHALL print only the path, the size and what the author must still answer. Without `--out`, the output SHALL stay as it is today.
- Q5 The `sdd-propose`, `sdd-apply` and `sdd-archive` skills SHALL tell the agent to use `--out` with the path, `qrtx config get pr_mode`, and the archived line, within the size limits of `TestSkillsSlim`.
- Q6 The Kaneo list SHALL fetch a deferred description only for a task that passes every filter except the text filter, and SHALL return the same issues as before.

## Scenarios

- S1 (Q1) WHEN `qrtx change archive x` runs with `QRTX_SESSION` set THEN the next `qrtx sync inbox --hook` of that session prints one line that starts with `RotationPrefix` (`qrtx: this session's context is about <n>k tokens (…).`) and goes on `This session archived x: finish its push, PR and CI here; before you start any other work, ask …`, and the one after it does not.
- S2 (Q1) WHEN `qrtx sync rotate --hook` (Edit or Write) runs between the archive and the next prompt THEN it prints no archived line and the mark stays for the prompt hook.
- S3 (Q1) WHEN `session_rotate_at` or `session_rotate_at_phase` is `off`, or the archive runs with no session id, THEN no archived line is printed, and the archive output is the same as today. With `session_rotate_at_phase: off`, the prompt hook clears the mark without printing. With `session_rotate_at: off`, the hook returns before it reads the marker, so the mark stays until `pruneRotationMarkers` removes the marker.
- S16 (Q1) WHEN the prompt hook has no `transcript_path` or cannot read the context size THEN it prints nothing and keeps the mark, and the next prompt that can read the size prints the archived line.
- S17 (Q1) WHEN a compaction happens between the archive and the next prompt THEN the compacted reset (`compactedLine`, `src/core/cli/compact.go:58-64`) keeps the `archived` line, and the next prompt still prints it.
- S4 (Q1) WHEN a rotation marker written by an older qrtx (no `archived` line) is read, or an older qrtx reads a marker with an `archived` line, THEN both parse with no error, and the other fields keep their values.
- S5 (Q1) WHEN the ceiling line is due on the same prompt as the archived line THEN only the ceiling line is printed, and the archived mark is cleared.
- S6 (Q2) WHEN the change links card A and another active change `y` links card B THEN the backlog has no A, and B shows as `<id> [<status>] <title> (linked by y)` with no description. The text report and `--json` (`backlog_linked: {"<id>": "y"}`) agree. This holds for the file backend (manifest ref `file:sdd-<hash>`, backlog id `sdd-<hash>`), for Kaneo (`kaneo:<id>` and bare ids), and for a scoped ref (`kaneo@<scope>:<id>`).
- S7 (Q2) WHEN `propose-context --json` runs on a report with backlog entries whose issues have URLs THEN no backlog entry has a `url` key, and `qrtx tracker get <ref>` still prints it.
- S8 (Q3) WHEN propose-context reports components (the report built by `TestProposeContextComponents`, `src/core/docs_gen_test.go:504`) THEN the text has no `diagram:` block and the JSON `components[]` entries have no `diagram` key. The JSON golden file, which has no components and no backlog, is unchanged, because `backlog_linked` is `omitempty`.
- S9 (Q4) WHEN `qrtx change review-packet --change x --out` runs THEN the packet is written to `review-x.md` in the state folder (`qrtx.EnsureStateDir`); `--out` takes no path. Stdout is `wrote <path> (<n> bytes)` followed by one line per hint and one per uncited touch path. Without `--out`, stdout is the same as today.
- S10 (Q4) WHEN `qrtx change critic-packet --change x --out` runs THEN the packet is written to `critic-x.md` in the state folder, and stdout is the path and size, plus `diff truncated` when the diff was cut.
- S11 (Q4) WHEN the state folder or the packet file cannot be written THEN the command exits non-zero, the error names the path, and stdout is empty.
- S12 (Q5) WHEN the skills are read THEN `sdd-propose` step 6b and `sdd-apply` step 5 say to run the packet with `--out` and give the reviewer the path to read. The `sdd-apply` PR split reads `qrtx config get pr_mode`. `sdd-propose` step 2 promises no Mermaid diagram for components. `sdd-archive` and the `sdd-apply` rotation paragraph name the archived line. `sdd-propose` stays at or under 27,500 B and `sdd-apply` at or under 19,000 B.
- S13 (Q6) WHEN a list page holds tasks with deferred descriptions and the filter has categories THEN the description is fetched only for the tasks in those categories, and the issues returned are the same as the old loop's (`UpdatedAt` included).
- S14 (Q6) WHEN the filter has a text that only a deferred description contains THEN the task is still returned.
- S15 (Q6) WHEN one description fetch fails for a task that passes the filter THEN the list returns that error, as it does today. A task that the filter drops is no longer fetched, so its fetch cannot fail the list.

## Decisions

- D1 The archived line goes out on the next prompt-submit hook (`sync inbox --hook`), never on the Edit/Write `sync rotate --hook`. Rejected: the rotate hook, because the archive turn still edits files (sync base, PR) and would use the line up before the user's next prompt.
- D2 The line goes out once at any context size. `session_rotate_at: off` silences it, as it silences every rotation line (`rotationAdviceFor` returns at `ceiling <= 0`), and so does `session_rotate_at_phase: off`, as it does the prepare and phase lines. A prompt hook that cannot read the context size keeps the mark for the next prompt. Rejected: a new threshold key, because `sdd-archive` already asks for a new session per change. The line carries the size, so the user can judge.
- D10 The archived line starts with `RotationPrefix` and its size sentence, then `This session archived <slug>: …`. It is the fourth kind of line in the `sdd-apply` rotation paragraph, and the test helpers `advice` and `promptLine` (`src/core/cli/rotation_test.go`) count it like the others. Rejected: a new prefix, because the `RotationPrefix` comment, the skill's opening sentence and the one-line-per-hook count all key on the prefix.
- D11 `compactedLine` (`src/core/cli/compact.go:58-64`) keeps the `archived` line when it resets the marker after a compaction. Rejected: letting the compaction drop it, because a compacted session is still the one that should not carry the next change.
- D3 The line tells the agent to finish the archived change's push, PR and CI in this session. Before it starts any other work, it asks with `AskUserQuestion` (Start fresh, Continue here), or in prose where the host has no such tool, and goes on in this session only on "Continue here". The line stays in context, so printing it once is enough even when the next prompt is a background notification or "push it". Rejected: asking at once, because under Rule 2 the push, PR and CI come after the archive, and a notification fires the prompt hook too. Rejected: refusing the work outright, because a follow-up to the archived change belongs in this session.
- D4 A card linked by another active change stays as one line with `(linked by <slug>)` and no description. Rejected: dropping it, because the planner would then miss that the work is taken, and could make a duplicate card.
- D5 The linked-by data is a report field `backlog_linked` (a map from issue id to slug), and `Backlog` stays `[]Issue`. Rejected: a propose-only struct that embeds `Issue` with a `linked_by` field, because `Issue` has its own `MarshalJSON` (`src/core/tracker/issue.go:104`, `issueFields`). The embedded method would marshal the whole struct and drop the new field.
- D6 The `Diagram` field and `componentDiagram` are removed from `src/core/docs_components.go`. No production code reads them: the only uses are `docs_components.go:79` and the text writer at `propose_context.go:435`. The test `TestProposeContextComponents` (`src/core/docs_gen_test.go:504-505`) asserts `flowchart LR` and changes to assert that no diagram is printed. Rejected: a `--diagram` flag, because no reader exists.
- D7 `--out` takes no value and always writes to `<state folder>/review-<slug>.md` (or `critic-<slug>.md`) via `qrtx.EnsureStateDir`. Rejected: `--out <path>`, because `qrtx install` allowlists `Bash(qrtx change review-packet:*)`, so a command that runs without a prompt could overwrite any file. Rejected: a file under `/tmp`, because sandboxed hosts and parallel sessions clash there.
- D8 Kaneo list: build each issue with its deferred description empty and check it against the filter without `Text`. For the tasks that pass, fetch the descriptions at most 4 at a time, then rebuild each issue (`updatedAt` hashes `body()`) and apply the full `matches`. Rejected: leaving deferred descriptions empty, because `updatedAt` and the text filter need them.
- D9 A manifest ref and a backlog issue are compared as `t.Ref(t.ResolveRef(ref))` against `t.Ref(t.Backend, "", is.ID)`, the way `orderOverlaps` already does (`src/core/tracker_open.go:371-375`). This handles scoped refs (`kaneo@<scope>:<id>`) and tracker moves. Backlog ids are bare for both the file backend (`sdd-<hash>`, `src/core/tracker_file.go:348-363`) and Kaneo, while manifests carry `file:` or `kaneo:`. Rejected: `ParseIssueRef` or plain string compares, because a scoped ref fails `ValidBackendName` and would stay in the backlog.

## Risks

- An agent ignores the archived line → it is a question with buttons, not a prose aside, and a test pins its text.
- A reader of `diagram` or the backlog `url` breaks → none found in `scripts/` or `src/qrtx*`; the changelog names both removals; `tracker get` keeps `url`.
- The rebuilt Kaneo issue differs from the old loop's → S13 compares the full issues, `UpdatedAt` included, against the old path.
- The skills grow past their limits → S12 runs `TestSkillsSlim`. `sdd-propose` has about 2 KB of room and `sdd-apply` about 2.4 KB.

Deploy: one release. The marker line `archived <slug>` is additive. An older qrtx ignores unknown marker lines (`ParseRotationState`, `src/core/rotation.go:135`), so a mixed install during the update keeps working.

Rollback: revert the release. A leftover `archived` line in a marker is ignored by the older code, and `pruneRotationMarkers` removes old markers.

PRs: one for the change

## Observed

- `src/core/cli/cli.go:750-806`: the `archive` case prints `This change is done: start the next change in a new session, so it does not carry this one's context.` and records nothing for the session.
- `src/core/cli/rotation.go:290-342` `rotationAdviceFor` reads the marker `rotationMarker(root, who.ID)` (`:147`, a hash of the session id in `qrtx.StateDir`) and calls `qrtx.RotationDecide`. It is called from the inbox hook (`src/core/cli/sync.go:1228-1280`, UserPromptSubmit `qrtx sync inbox --hook --brief`) and from `runRotate` (PostToolUse `Edit|Write`, `~/.claude/settings.json`).
- `src/core/rotation.go:135-165`: `ParseRotationState` reads `<step>`, `phase <n>` and `prepare 1` and ignores other lines; `RotationInput` (`:167`) has `Tokens, Point, Ceiling, PhaseLimit, Slug, Root, Boundary, State, InApp`.
- `src/core/sync.go:433-447` `ResolveSession`: the flag, then the hook's session id, then `QRTX_SESSION`, else `Unattributed`. `QRTX_SESSION` is set in agent shells here (`echo $QRTX_SESSION` printed this session's id).
- The transcript of session `3f774977`: the only rotation line was `qrtx: this session's context is about 203k tokens (55% of the 367k …). Prepare the handoff now` (request ~102 of 188). `go run ./scripts/buildbench --change update-list-no-skills-label` gives 188 requests, 36,127,186 cache-read tokens, 37,338,373 in all, and a 293,895 peak.
- `qrtx change propose-context --change orca-parallel-fanout`: 7,740 B of text, 5,603 B of it backlog, 1,270 B components. Its backlog includes its own card `ie11j0zo9lhzrq469kv3qy6r`, and `--json` (15,257 B) has a `url` on each of 17 entries.
- `src/core/tracker_open.go:318-341` `proposeBacklog` already trims `ClientRef`, `UpdatedAt`, `Refs`, `Extra` and `AssigneeIDs`, and caps descriptions at `maxBacklogDescRunes = 160`, but keeps `URL`. `src/core/propose_context.go:79` `Backlog []Issue`; `:482` `writeBacklog`. `src/core/tracker/issue.go:81-104` `Issue` with `URL string json:"url,omitempty"` and a custom marshaller over `issueFields`.
- `src/core/propose_context_text_test.go:134` `TestProposeContextJSONBacklogUnchanged` pins the backlog `id, title, description, priority` and order, with `file:a`-style ids.
- `src/core/docs_components.go:18-24` `Component{Package, Callers, Callees, Diagram, Truncated}`; `:79` sets `Diagram`; `src/core/propose_context.go:425-439` prints `diagram:`.
- `src/core/cli/cli.go:388-436`: `review-packet` and `critic-packet` take only `--change` and `--json`. `src/core/review.go:41-59` `ReviewHint{Kind, Claims, Text}` and `ReviewPacket.Touches` (`ReviewTouch.Cited`, `src/core/review_touch.go:28`); `src/core/critic.go:35-46` `CriticPacket.Truncated`. `qrtx.EnsureStateDir` is at `src/core/compactpoint.go:147`. `qrtx change review-packet --change orca-parallel-fanout` printed 12,884 B.
- `src/core/skills/sdd-apply/SKILL.md:40` (PR split) reads `pr_mode` from `propose-context`; `:32` (step 5) gives the reviewer "only its output". `src/core/skills/sdd-propose/SKILL.md:38` promises "a Mermaid diagram" in components; `:85-86` (6b) has the session give the packet text to the subagent. `qrtx config get pr_mode` printed `change` in 0.03s; `propose-context` took 2.07s.
- `src/core/skills/skills_test.go` `TestSkillsPRSplit` pins `one PR`, `default branch`, `last phase` in the `sdd-apply` PR split bullet; `TestSkillsSlim` limits are `sdd-propose` 27,500 B and `sdd-apply` 19,000 B (PR #307). Sizes on `origin/main`: 25,514 B and 16,628 B.
- `src/qrtx-tracker-kaneo/provider/model.go:396-408`: the list loop calls `p.task(t.ID)` for each `DescriptionDeferred` task, one at a time, before `matches(is, f)`. `matches` (`:472-503`) checks categories, labels, `Change` (from `Refs`, which come from custom fields: `d.Refs`, `toIssue` `:255-271`), `Text` (title and description) and assignee. `updatedAt` (`:234-252`) hashes `t.body()`. `together` is at `src/qrtx-tracker-kaneo/provider/kaneo.go:284`. `fakeapi.go:725` defers descriptions over `deferBytes`.
- `qrtx tracker get` took 1.59s and `tracker list` 2.02s, so a per-process overhead dominates. That overhead stays with card `hgoqp9cev0ph4y41m93z8hdu`.

## Assumptions

- `QRTX_SESSION` (or the hook's session id) is set when an agent runs `qrtx change archive`; where it is not, the archive marks nothing (S3).
- The Kaneo fake API (`src/qrtx-tracker-kaneo/provider/fakeapi`) can count calls to the task detail route, or a test can wrap the transport to count them, for S13.

## Non-goals

- The tracker's per-process latency (card `hgoqp9cev0ph4y41m93z8hdu`).
- Measuring the token saving in a later session; a follow-up can run `buildbench`.
- User config (connectors, plugins, `session_rotate_at` values) and the fixed harness prefix.

## Deferred

- None.

## Tasks

### Phase fresh session after archive
{: id="phase-01" status="accepted" file="phases/01-archive-fresh-session.md"}

### Phase lean propose-context
{: id="phase-02" status="accepted" file="phases/02-lean-propose-context.md"}

### Phase packets to a file and pr_mode from config
{: id="phase-03" status="accepted" file="phases/03-packets-to-file.md"}

### Phase Kaneo list fetches only what it returns
{: id="phase-04" status="accepted" file="phases/04-kaneo-deferred.md"}

## Validate

- [ ] V1.1 `go test ./src/core/ -run 'TestRotationArchived|TestProposeBacklog|TestProposeContext' -count=1` covers S4,S5,S6,S7,S8
- [ ] V1.2 `go test ./src/core/cli -run 'TestSyncInboxArchived|TestRotateHook|TestRotationAdvice|TestCompactHook|TestChangeArchiveMarksSession|TestReviewPacketOut|TestCriticPacketOut' -count=1` covers S1,S2,S3,S9,S10,S11,S16,S17
- [ ] V1.3 `go test ./src/core/skills/ -count=1 -short` covers S12
- [ ] V1.4 `go test ./src/qrtx-tracker-kaneo/provider -run 'TestListDeferred|TestListPaging' -count=1` covers S13,S14,S15
- [x] V1.5 manual: with the built binary, `qrtx change propose-context --change audit-token-trims` shows neither its own cards nor a `diagram:` block, and `qrtx change review-packet --change audit-token-trims --out` prints a path and its hints; record the before and after byte counts in the PR covers S6,S8,S9

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned with `/sdd-propose` and built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change` under Risks; archive on the same branch.
- C3 Rule 3: Validate lines are targeted → V1.1–V1.4 run named tests or one package; V1.3 is the skills package only.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → stated in each phase's brief; every `verify:` runs on its own.
- C5 Rule 5: Long test runs go in the background → no whole-tree run locally; CI runs the rest.
- C6 Rule 7: One go-ahead per change between plan and PR → the plan-mode approval of 2026-12-29 named push, PR as `millerscout`, the sessions and archiving.
- C7 Rule 9: Sync the base before the PR → `pr_sync: rebase`; run `qrtx change sync-base` before the PR.

## Review

- R1 D2,S3,A1 `session_rotate_at: off` and the early returns of `rotationAdviceFor` (no transcript, unreadable size) also keep the line from printing, and D2 named only `session_rotate_at_phase` → D2 and S3 name both keys; new S16 keeps the mark when the size cannot be read; task 1.2 leaves the marker untouched on early returns.
- R2 Q1,A1 vs S5: "shows once" broke when the ceiling line wins → Q1 and A1 name the ceiling exception.
- R3 D6 `TestProposeContextComponents` (`src/core/docs_gen_test.go:504-505`) reads `Diagram` → D6, S8 and task 2.2 change that test to assert no diagram.
- R4 S8 the JSON golden has no components or backlog, so it proves nothing about the removals → S7 and S8 assert on reports with backlog entries and components; `backlog_linked` stays `omitempty`, so the golden is unchanged.
- R5 D9,S6 file-backend backlog ids are bare `sdd-<hash>`, and `ParseIssueRef` does not handle scoped refs or tracker moves → D9 uses `t.Ref(t.ResolveRef(ref))` like `orderOverlaps`; S6 and task 2.1 fixtures use bare ids and a scoped ref.
- R6 Q1 `compactedLine` (`src/core/cli/compact.go:58-64`) drops the whole marker, `archived` line included → new D11 keeps the line; S17 and task 1.2 cover it. Settled as a Decision rather than a question, because keeping the mark matches A1 and changes no other promise.
- R7 S1,S12 the archived line did not start with `RotationPrefix`, which the comment, the `sdd-apply` paragraph and the test helpers `advice`/`promptLine` key on → new D10: it starts with the prefix; S1 and task 1.1 say so, and task 1.2 updates the helpers.
- R8 D8,Q6,A5,S13-S15 → not a conflict because `matches` reads the description only in its `Text` check, and rebuilding after the fetch gives the same `UpdatedAt`; S15 now says that a task the filter drops is no longer fetched.
- R9 D7,S9-S11 → not a conflict because neither packet command takes a positional argument, and `warnWorkspaceLock` writes to stderr; `--out` with `--json` is already defined in task 3.1 (the JSON goes to the file).
- R10 A4,S12 → not a conflict because `qrtx config get pr_mode` exists and prints only the value; both skills have room under their limits; `QRTX_SESSION` is exported by `BeginSession`.
- R11 [omitempty-vs-presence] S8 `key` vs `src/core/sync.go:51` → not a conflict because "key" in S8 means the JSON `diagram` key, not `SyncEvent.Key`.
- R12 [omitempty-vs-presence] S8 `components` vs `src/core/propose_context.go:75` → not a conflict because S8 applies only when components are reported, and it asserts a key's absence.
- R13 [omitempty-vs-presence] S8 `text` vs `src/core/tracker/issue.go:271` → not a conflict because "text" means the human report, not `IssueFilter.Text`.
- R14 [omitempty-vs-presence] S8 `backlog` vs `src/core/propose_context.go:79` → not a conflict because S8 says the golden report has no backlog and must stay unchanged; `omitempty` dropping the empty backlog is exactly what keeps it unchanged. S7 asserts on a report that has backlog entries.

## Gaps

- G1 Phase 4 the docs check `grep -c 'archived' docs/sync.md` already passes on today's file (8 hits), so it could not fail → applied: it greps `This session archived` instead.
- G2 Phase 1 the ceiling and archived lines both target the same prompt hook, and an old marker must keep parsing → none: S4, S5 and D10 cover it.
- G3 Phase 2 the Kaneo plugin still fetches deferred descriptions for phase subtasks, which `listWithoutPhases` drops only in core (`src/core/tracker_mirror.go:472-491`) → none: those are few, the provider cannot tell a phase card without the core rule, and S13 already cuts the fetches for tasks in other categories.
- G4 Opportunity: the review packet's claim lines repeat their id (`Q1 (Requirements) Q1 …`) → none: a few bytes per claim, and the reviewer cites the ids; not part of the audit's findings.
- G5 Phase 3 the install allowlist lets `qrtx change review-packet:*` run without a prompt, so `--out <path>` would let it overwrite any file → applied: `--out` takes no path and writes only to qrtx's state folder (D7, A3, S9, S11, task 3.1).
- G6 Phase 3 `sdd-apply` step 5 tells the critic not to open anything under `sdd/`, and the packet lives in the git common dir's `sdd/` state folder → applied: task 3.2 exempts the packet's own path.
- G7 Phase 1 the archived line could ask its question while the archived change still has push, PR and CI to do, because a background notification fires the prompt hook too → applied: D3, S1 and task 1.1 tell the agent to finish those first.
