# Dropped: orca-orchestrator

This change was built and tried in real Orca, then dropped on 2026-12-28. PR #284 was closed unmerged and Kaneo card `e9va05gfh8gcv90slcpq9btb` was cancelled. This branch keeps the plan and code only as a record; it is not meant to merge.

## Why

The user judged that it "does not work well for us". They gave no further detail. What the live test in a sandbox project showed:

- **Approval is a claim.** `qrtx orchestrate launch --approved` cannot prove that the user said yes (D5). In the test, a plain request such as "validate hello if it needs it" was passed on as approval.
- **A waiting orchestrator looks busy.** While it waits on `qrtx orchestrate wait`, its chat shows as `working` in Orca. A second orchestrator in the same checkout made `launch` refuse with `busy`, and `status --json` kept only the reason code, not which agent was working.
- **Cost.** An agent that stays open and talks spends tokens whenever it runs; the cost was never measured (Risks).
- **Orca limits.** `orca agent launch` cannot pass `claude --agent`, so the agent's tool list did not bind (D1), and Orca cannot close a session.

## If it is picked up again

Ask what failed in use before reviving it. Related work that was not dropped: `orca-parallel-fanout`, `orca-orchestration-backend`, and `chain-on-daemon-events` (listed under Deferred, with no card).
