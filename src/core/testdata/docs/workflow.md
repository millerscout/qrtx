### Change workflow

| Node | Role | Source |
|---|---|---|
| Planner | user |  |
| /sdd-propose | orch | `src/core/skills/sdd-propose/SKILL.md` |
| propose-context | compute | `src/core/propose_context.go` |
| change.sdd.md | compute | `src/core/change.go` |
| /sdd-apply | orch | `src/core/skills/sdd-apply/SKILL.md` |
| finish-apply | compute | `src/core/finish.go` |
| /sdd-archive | orch | `src/core/skills/sdd-archive/SKILL.md` |
| contract.sdd.md | vector | `src/core/living.go` |
| Issue tracker | ext | `src/core/tracker_lifecycle.go` |
| Sync daemon | seed | `src/core/sync_daemon.go` |
| Wiki | ext | `src/core/wiki/wiki.go` |

**Propose a change**

1. Planner → /sdd-propose: asks for a change
2. /sdd-propose → propose-context: reads packages, overlap, past promises
3. propose-context → change.sdd.md: writes the plan and its phases
4. change.sdd.md → Issue tracker: links or opens the issue

**Apply the accepted phases**

1. change.sdd.md → /sdd-apply: a phase is accepted
2. /sdd-apply → finish-apply: implements, runs each task's check
3. finish-apply → /sdd-archive: exits 0: verify, coverage, diff check

**Archive and publish**

1. /sdd-archive → contract.sdd.md: appends requirements and scenarios
2. contract.sdd.md → Wiki: docs are regenerated and published
3. Wiki → Issue tracker: the issue is closed and commented

**Coordinate sessions**

1. Planner → Sync daemon: claims a task
2. Sync daemon → change.sdd.md: keeps the lease, reports progress
3. change.sdd.md → Issue tracker: mirrors status

![Propose a change](assets/generated/workflow__propose.svg)

```mermaid
flowchart LR
  planner["Planner"]
  propose["/sdd-propose"]
  context["propose-context"]
  plan["change.sdd.md"]
  tracker["Issue tracker"]
  planner -->|1 asks for a change| propose
  propose -->|2 reads packages, overlap, past promises| context
  context -->|3 writes the plan and its phases| plan
  plan -->|4 links or opens the issue| tracker
```

![Apply the accepted phases](assets/generated/workflow__apply.svg)

```mermaid
flowchart LR
  plan["change.sdd.md"]
  apply["/sdd-apply"]
  finish["finish-apply"]
  archive["/sdd-archive"]
  plan -->|1 a phase is accepted| apply
  apply -->|2 implements, runs each task's check| finish
  finish -->|3 exits 0: verify, coverage, diff check| archive
```

![Archive and publish](assets/generated/workflow__archive.svg)

```mermaid
flowchart LR
  archive["/sdd-archive"]
  contracts["contract.sdd.md"]
  tracker["Issue tracker"]
  wiki["Wiki"]
  archive -->|1 appends requirements and scenarios| contracts
  contracts -->|2 docs are regenerated and published| wiki
  wiki -->|3 the issue is closed and commented| tracker
```

![Coordinate sessions](assets/generated/workflow__sync.svg)

```mermaid
flowchart LR
  planner["Planner"]
  plan["change.sdd.md"]
  tracker["Issue tracker"]
  sync["Sync daemon"]
  planner -->|1 claims a task| sync
  sync -->|2 keeps the lease, reports progress| plan
  plan -->|3 mirrors status| tracker
```

[Edit in draw.io](assets/generated/workflow.drawio)
