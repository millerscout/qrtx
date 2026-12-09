### Change workflow

| Node | Role | Source |
|---|---|---|
| Planner | user |  |
| /sdd-propose | orch |  |
| propose-context | compute |  |
| change.sdd.md | compute |  |
| /sdd-apply | orch |  |
| finish-apply | compute |  |
| /sdd-archive | orch |  |
| contract.sdd.md | vector |  |
| Issue tracker | ext |  |
| qrtx tracker land | compute |  |
| Sync daemon | seed |  |
| Wiki | ext |  |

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

#### Close the issue

1. /sdd-archive → Issue tracker: comments on the issue; closes it, or moves it to In Review when tracker.review_status is set
2. Issue tracker → qrtx tracker land: after the merge, completes the card

#### Coordinate sessions

1. Planner → Sync daemon: claims a task
2. Sync daemon → change.sdd.md: keeps the lease, reports progress
3. change.sdd.md → Issue tracker: mirrors status

![Propose a change](../../assets/generated/workflow__propose.svg)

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

_Not in this flow:_ [/sdd-apply](workflow.md#apply-the-commands) · [finish-apply](workflow.md#apply-the-accepted-phases) · [/sdd-archive](workflow.md#archive-the-commands) · [contract.sdd.md](workflow.md#archive-and-publish) · [qrtx tracker land](workflow.md#close-the-issue) · [Sync daemon](workflow.md#coordinate-sessions) · [Wiki](workflow.md#archive-and-publish)

![Apply the accepted phases](../../assets/generated/workflow__apply.svg)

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

_Not in this flow:_ [Planner](workflow.md#propose-a-change) · [/sdd-propose](workflow.md#propose-the-commands) · [propose-context](workflow.md#propose-a-change) · [contract.sdd.md](workflow.md#archive-and-publish) · [Issue tracker](workflow.md#propose-a-change) · [qrtx tracker land](workflow.md#close-the-issue) · [Sync daemon](workflow.md#coordinate-sessions) · [Wiki](workflow.md#archive-and-publish)

![Archive and publish](../../assets/generated/workflow__archive.svg)

```mermaid
flowchart LR
  archive["/sdd-archive"]
  contracts["contract.sdd.md"]
  wiki["Wiki"]
  archive -->|1 appends requirements and scenarios| contracts
  contracts -->|2 docs are regenerated and published| wiki
```

_Not in this flow:_ [Planner](workflow.md#propose-a-change) · [/sdd-propose](workflow.md#propose-the-commands) · [propose-context](workflow.md#propose-a-change) · [change.sdd.md](workflow.md#propose-a-change) · [/sdd-apply](workflow.md#apply-the-commands) · [finish-apply](workflow.md#apply-the-accepted-phases) · [Issue tracker](workflow.md#propose-a-change) · [qrtx tracker land](workflow.md#close-the-issue) · [Sync daemon](workflow.md#coordinate-sessions)

![Close the issue](../../assets/generated/workflow__close.svg)

```mermaid
flowchart LR
  archive["/sdd-archive"]
  tracker["Issue tracker"]
  land["qrtx tracker land"]
  archive -->|1 comments on the issue; closes it, or moves it to In Review when tracker.review_status is set| tracker
  tracker -->|2 after the merge, completes the card| land
```

_Not in this flow:_ [Planner](workflow.md#propose-a-change) · [/sdd-propose](workflow.md#propose-the-commands) · [propose-context](workflow.md#propose-a-change) · [change.sdd.md](workflow.md#propose-a-change) · [/sdd-apply](workflow.md#apply-the-commands) · [finish-apply](workflow.md#apply-the-accepted-phases) · [contract.sdd.md](workflow.md#archive-and-publish) · [Sync daemon](workflow.md#coordinate-sessions) · [Wiki](workflow.md#archive-and-publish)

![Coordinate sessions](../../assets/generated/workflow__sync.svg)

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

_Not in this flow:_ [/sdd-propose](workflow.md#propose-the-commands) · [propose-context](workflow.md#propose-a-change) · [/sdd-apply](workflow.md#apply-the-commands) · [finish-apply](workflow.md#apply-the-accepted-phases) · [/sdd-archive](workflow.md#archive-the-commands) · [contract.sdd.md](workflow.md#archive-and-publish) · [qrtx tracker land](workflow.md#close-the-issue) · [Wiki](workflow.md#archive-and-publish)

[Edit in draw.io](../../assets/generated/workflow.drawio)


**Opens**

- /sdd-propose opens [Propose: the commands](workflow.md#propose-the-commands)
- /sdd-apply opens [Apply: the commands](workflow.md#apply-the-commands)
- /sdd-archive opens [Archive: the commands](workflow.md#archive-the-commands)

### Propose: the commands

| Node | Role | Source |
|---|---|---|
| /sdd-propose | orch |  |
| qrtx change new | compute |  |
| qrtx change propose-context | compute |  |
| qrtx docs preview | compute |  |
| qrtx change review-packet | compute |  |
| qrtx change finish-propose | compute |  |

#### Propose, command by command

1. /sdd-propose → qrtx change new: scaffolds the plan
2. qrtx change new → qrtx change propose-context: reads overlap and past promises
3. qrtx change propose-context → qrtx docs preview: reads the diagrams, writing nothing
4. qrtx docs preview → qrtx change review-packet: plan written, a second reader checks it
5. qrtx change review-packet → qrtx change finish-propose: findings applied; exits 0 when coherent

![Propose, command by command](../../assets/generated/propose_steps__propose.svg)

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

[Edit in draw.io](../../assets/generated/propose_steps.drawio)

### Apply: the commands

| Node | Role | Source |
|---|---|---|
| /sdd-apply | orch |  |
| qrtx sync claim | compute |  |
| qrtx change status | compute |  |
| qrtx change critic-packet | compute |  |
| qrtx change finish-apply | compute |  |

#### Apply, command by command

1. /sdd-apply → qrtx sync claim: takes the task
2. qrtx sync claim → qrtx change status: finds the open phase
3. qrtx change status → qrtx change critic-packet: implements; a large diff gets an independent reader
4. qrtx change critic-packet → qrtx change finish-apply: findings fixed; exits 0 when done

![Apply, command by command](../../assets/generated/apply_steps__apply.svg)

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

[Edit in draw.io](../../assets/generated/apply_steps.drawio)

### Archive: the commands

| Node | Role | Source |
|---|---|---|
| /sdd-archive | orch |  |
| qrtx change status | compute |  |
| qrtx change run-validate | compute |  |
| qrtx constitution show | compute |  |
| qrtx change archive | compute |  |
| qrtx sync claim --release | compute |  |
| qrtx tracker outbox | compute |  |
| qrtx tracker land | compute |  |

#### Archive, command by command

1. /sdd-archive → qrtx change status: confirms the change is complete
2. qrtx change status → qrtx change run-validate: runs the Validate lines not yet run
3. qrtx change run-validate → qrtx constitution show: reads the rules the change must meet
4. qrtx constitution show → qrtx change archive: runs the Validate lines, moves it, writes the contracts, comments on the issue
5. qrtx change archive → qrtx sync claim --release: releases the claims
6. qrtx sync claim --release → qrtx tracker outbox: shows tracker calls still pending
7. qrtx tracker outbox → qrtx tracker land: after the merge, completes the card

![Archive, command by command](../../assets/generated/archive_steps__archive.svg)

```mermaid
flowchart LR
  skill["/sdd-archive"]
  status["qrtx change status"]
  validate["qrtx change run-validate"]
  constitution["qrtx constitution show"]
  archive["qrtx change archive"]
  release["qrtx sync claim --release"]
  outbox["qrtx tracker outbox"]
  land["qrtx tracker land"]
  skill -->|1 confirms the change is complete| status
  status -->|2 runs the Validate lines not yet run| validate
  validate -->|3 reads the rules the change must meet| constitution
  constitution -->|4 runs the Validate lines, moves it, writes the contracts, comments on the issue| archive
  archive -->|5 releases the claims| release
  release -->|6 shows tracker calls still pending| outbox
  outbox -->|7 after the merge, completes the card| land
```

[Edit in draw.io](../../assets/generated/archive_steps.drawio)
