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

#### Propose a change

1. Planner → /sdd-propose: asks for a change
2. /sdd-propose → propose-context: reads packages, overlap, past promises
3. propose-context → change.sdd.md: writes the plan and its phases
4. change.sdd.md → Issue tracker: links or opens the issue

#### Apply the accepted phases

1. change.sdd.md → /sdd-apply: a phase is accepted
2. /sdd-apply → finish-apply: implements, runs each task's check
3. finish-apply → /sdd-archive: exits 0: verify, coverage, diff check

#### Archive and publish

1. /sdd-archive → contract.sdd.md: appends requirements and scenarios
2. contract.sdd.md → Wiki: docs are regenerated and published
3. Wiki → Issue tracker: the issue is closed and commented

#### Coordinate sessions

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

_Not in this flow:_ [/sdd-apply](generated/workflow.md#apply-the-commands) · [finish-apply](generated/workflow.md#apply-the-accepted-phases) · [/sdd-archive](generated/workflow.md#archive-the-commands) · [contract.sdd.md](generated/workflow.md#archive-and-publish) · [Sync daemon](generated/workflow.md#coordinate-sessions) · [Wiki](generated/workflow.md#archive-and-publish)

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

_Not in this flow:_ [Planner](generated/workflow.md#propose-a-change) · [/sdd-propose](generated/workflow.md#propose-the-commands) · [propose-context](generated/workflow.md#propose-a-change) · [contract.sdd.md](generated/workflow.md#archive-and-publish) · [Issue tracker](generated/workflow.md#propose-a-change) · [Sync daemon](generated/workflow.md#coordinate-sessions) · [Wiki](generated/workflow.md#archive-and-publish)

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

_Not in this flow:_ [Planner](generated/workflow.md#propose-a-change) · [/sdd-propose](generated/workflow.md#propose-the-commands) · [propose-context](generated/workflow.md#propose-a-change) · [change.sdd.md](generated/workflow.md#propose-a-change) · [/sdd-apply](generated/workflow.md#apply-the-commands) · [finish-apply](generated/workflow.md#apply-the-accepted-phases) · [Sync daemon](generated/workflow.md#coordinate-sessions)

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

_Not in this flow:_ [/sdd-propose](generated/workflow.md#propose-the-commands) · [propose-context](generated/workflow.md#propose-a-change) · [/sdd-apply](generated/workflow.md#apply-the-commands) · [finish-apply](generated/workflow.md#apply-the-accepted-phases) · [/sdd-archive](generated/workflow.md#archive-the-commands) · [contract.sdd.md](generated/workflow.md#archive-and-publish) · [Wiki](generated/workflow.md#archive-and-publish)

[Edit in draw.io](assets/generated/workflow.drawio)


**Opens**

- /sdd-propose opens [Propose: the commands](generated/workflow.md#propose-the-commands)
- /sdd-apply opens [Apply: the commands](generated/workflow.md#apply-the-commands)
- /sdd-archive opens [Archive: the commands](generated/workflow.md#archive-the-commands)

### Propose: the commands

| Node | Role | Source |
|---|---|---|
| /sdd-propose | orch | `src/core/skills/sdd-propose/SKILL.md` |
| qrtx change new | compute | `src/core/change.go` |
| qrtx change propose-context | compute | `src/core/propose_context.go` |
| qrtx docs preview | compute | `src/core/cli/docs.go` |
| qrtx change review-packet | compute | `src/core/review.go` |
| qrtx change finish-propose | compute | `src/core/finish.go` |

#### Propose a change

1. /sdd-propose → qrtx change new: scaffolds the plan
2. qrtx change new → qrtx change propose-context: reads overlap and past promises
3. qrtx change propose-context → qrtx docs preview: reads the diagrams, writing nothing
4. qrtx docs preview → qrtx change review-packet: plan written, a second reader checks it
5. qrtx change review-packet → qrtx change finish-propose: findings applied; exits 0 when coherent

![Propose a change](assets/generated/propose_steps__propose.svg)

```mermaid
flowchart LR
  skill["/sdd-propose"]
  new["qrtx change new"]
  context["qrtx change propose-context"]
  preview["qrtx docs preview"]
  review["qrtx change review-packet"]
  finish["qrtx change finish-propose"]
  skill -->|1 scaffolds the plan| new
  new -->|2 reads overlap and past promises| context
  context -->|3 reads the diagrams, writing nothing| preview
  preview -->|4 plan written, a second reader checks it| review
  review -->|5 findings applied; exits 0 when coherent| finish
```

[Edit in draw.io](assets/generated/propose_steps.drawio)

### Apply: the commands

| Node | Role | Source |
|---|---|---|
| /sdd-apply | orch | `src/core/skills/sdd-apply/SKILL.md` |
| qrtx sync claim | compute | `src/core/sync.go` |
| qrtx change status | compute | `src/core/change.go` |
| qrtx change critic-packet | compute | `src/core/critic.go` |
| qrtx change finish-apply | compute | `src/core/finish.go` |

#### Apply the accepted phases

1. /sdd-apply → qrtx sync claim: takes the task
2. qrtx sync claim → qrtx change status: finds the open phase
3. qrtx change status → qrtx change critic-packet: implements; a large diff gets an independent reader
4. qrtx change critic-packet → qrtx change finish-apply: findings fixed; exits 0 when done

![Apply the accepted phases](assets/generated/apply_steps__apply.svg)

```mermaid
flowchart LR
  skill["/sdd-apply"]
  claim["qrtx sync claim"]
  status["qrtx change status"]
  critic["qrtx change critic-packet"]
  finish["qrtx change finish-apply"]
  skill -->|1 takes the task| claim
  claim -->|2 finds the open phase| status
  status -->|3 implements; a large diff gets an independent reader| critic
  critic -->|4 findings fixed; exits 0 when done| finish
```

[Edit in draw.io](assets/generated/apply_steps.drawio)

### Archive: the commands

| Node | Role | Source |
|---|---|---|
| /sdd-archive | orch | `src/core/skills/sdd-archive/SKILL.md` |
| qrtx change status | compute | `src/core/change.go` |
| qrtx change archive | compute | `src/core/change.go` |
| qrtx sync claim --release | compute | `src/core/sync.go` |

#### Archive a finished change

1. /sdd-archive → qrtx change status: confirms the change is complete
2. qrtx change status → qrtx change archive: runs the Validate lines, moves it, writes the contracts
3. qrtx change archive → qrtx sync claim --release: releases the claims

![Archive a finished change](assets/generated/archive_steps__archive.svg)

```mermaid
flowchart LR
  skill["/sdd-archive"]
  status["qrtx change status"]
  archive["qrtx change archive"]
  release["qrtx sync claim --release"]
  skill -->|1 confirms the change is complete| status
  status -->|2 runs the Validate lines, moves it, writes the contracts| archive
  archive -->|3 releases the claims| release
```

[Edit in draw.io](assets/generated/archive_steps.drawio)
