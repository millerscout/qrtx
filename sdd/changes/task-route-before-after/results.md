# Results: routing off against on

Written before any run. Numbers are filled in after the measured phase.

## Conditions (fixed 2026-12-02)

- Runner and task: `scripts/telemetrybench` and `scripts/telemetrybench/testdata/route-task` at the commit of the pull request that adds this file. The file hashes (sha256) of the task:

| File | sha256 |
|---|---|
| `prompt.md` | `8f666576abc3866e9ef203332099d24d04aa9ff94e965dc580689705f4fa9fd0` |
| `task.json` | `d06566752c50ee4444c63793d796a937d1ee7a71fbab99f39d0515805777da95` |
| `hidden/zzcheck/zz_test.go` | `2fdbc3bab3f0780f21bf21968ef4a894f7913bf77f880a5f29c5358a40465af2` |
| `start/sdd/changes/tally/change.sdd.md` | `41c24ce2edd4169ee4683f6fc2271422589fad500c3785ecfa4ba44caeb6f333` |
| `start/.claude/skills/sdd-apply/SKILL.md` | `83e3357654f5db3d32574e2c3ca40d3ff99e2753ac69904ebd6300871fbe9be1` |
| `versions/off/.sdd.yaml` | `61c8e364d56eccfdc2cfc47d7dc49e8c3772a4a68231b6420e6a0a05ba4fb502` |
| `versions/on/.sdd.yaml` | `58b8597ce64a49c830c82a2224ec4b747c25713de0a465f276aec320b105fc06` |

- `qrtx` on `PATH`: module `github.com/millerscout/qrtx` at a build after v0.9.0 (`v0.9.1-0.20261201185649-b655b94a258d`), built with go1.27.1. Claude Code 2.1.332 with `DISABLE_AUTOUPDATER=1`; the version is checked before each command.
- Both sides: `model=opus,effort=medium`; routing `standard` on `sonnet`, `strong` on `opus`; the advisor tool disabled by the runner. Side `off` has `routing.enabled: false`, side `on` has `true`.
- Decisions D2 to D5: the `compare` rule is unchanged, calibration is `off` alone for 5 runs, then `off` and `on` alternate 5 each. Only `improvement` supports recommending routing; `no difference` or `regression` leaves it off and stands. One full rerun is allowed only as D3 says, decided before the verdict is seen.

## Pre-checks (task 3.0)

- Sync claim: checked in a scratch copy without spending usage. `qrtx sync claim` wrote a real claim to the live sync daemon and `--release` removed it. The task prompt now tells runs not to claim, the same for both sides.
- Hooks: the telemetry export variables and the receiver hook exist only in the user settings, so runs load the user settings. `qrtx sync inbox --hook --brief` printed nothing in a scratch project. The pilot confirmed it: no inbox text in either stream.
- Join: the pilot confirmed it. `routes` found the records of both phases on both sides and judged both runs followed; neither run executed `qrtx sync claim`.
- Pilot (not counted): both passed; `off` cost 0.2261 USD, `on` 0.3193 USD (0.2536 opus, 0.0657 sonnet), at API prices; utilization 0.06 and 0.07.

## Commands

All from a clone of the repository with `QRTX_TELEMETRY_BENCH=1` and `DISABLE_AUTOUPDATER=1`. T is `scripts/telemetrybench/testdata/route-task`. Folders are outside any repository and new.

```
go run ./scripts/telemetrybench smoke --model haiku
go run ./scripts/telemetrybench run --task T --runs 1 --out <new folder>/pilot \
  --version name=off,model=opus,effort=medium,files=T/versions/off \
  --version name=on,model=opus,effort=medium,files=T/versions/on
go run ./scripts/telemetrybench run --task T --runs 5 --out <new folder>/cal \
  --version name=off,model=opus,effort=medium,files=T/versions/off
go run ./scripts/telemetrybench run --task T --runs 5 --out <new folder>/ab \
  --version name=off,model=opus,effort=medium,files=T/versions/off \
  --version name=on,model=opus,effort=medium,files=T/versions/on
go run ./scripts/telemetrybench routes --task T --runs <new folder>/cal/runs.jsonl --runs <new folder>/ab/runs.jsonl --off off --on on
qrtx telemetry compare --calibration <new folder>/cal/runs.jsonl --runs <new folder>/ab/runs.jsonl --a off --b on
```

The pilot is read with `routes` and is not counted. The runner stops starting runs at 70% of the five-hour window.

## Outcome rules

As D2 and D3: the verdict is the `compare` output with the store the user settings name, kept as first read; a rerun happens only when decided before the verdict is seen.

## Outcome

Run on 2026-12-02 with Claude Code 2.1.332 (checked before each command), smoke first (all four checks it ran passed, subagent included). Every run ended `ok`, passed, and `routes` judged all 15 followed (two attempts each, no retries, no stopped run), so no rerun was made.

Verdict, from `qrtx telemetry compare --a off --b on`: **regression**.

| Group | Version | Runs | Usable | Passed | Median cost (USD) |
|---|---|---|---|---|---|
| calibration | off | 5 | 5 | 5/5 | 0.2521 |
| A | off | 5 | 5 | 5/5 | 0.2341 |
| B | on | 5 | 5 | 5/5 | 0.3431 |

Noise band 18.0%; change +46.6%; allowed failures 0.

Median cost by model: `off` 0.2341 on opus. `on` 0.2979 on opus plus 0.0465 on sonnet. The opus part of an `on` run alone costs more than a whole `off` run, so the sonnet phases did not offset the main session's extra work.

Utilization readings of the five-hour window: 0.07 to 0.08 over the calibration runs and 0.08 to 0.11 over the alternating runs, shown and never judged.

## Quality of the work

Checked after the verdict, on the 15 finished work folders, with no new run. The verdict is about cost; this section asks whether `on` made better work.

- Every run passed the hidden check, ticked all its tasks, and was `gofmt` clean and `go vet` clean.
- Each run wrote different code (no two of the 15 files were identical except one pair of `off` runs), so each side was compared as a group, not by identity.
- Behaviour beyond the hidden check, probed with 11 extra inputs on each run (decimal, `1=2`, a count too large for an int, trailing space, hex, `==1`, a sum that overflows, a leading plus, `-0`, CRLF lines, whitespace-only lines). Strict rejections (decimal, `1=2`, too large, hex, `==1`) were the same on all 15 runs except one `on` run that accepted a trailing space. The sum overflow was rejected by one `off` run and by none of the `on` runs. The other probes split inside each side.
- Size and tests: `off` files were 51 to 72 lines (median 54), `on` 54 to 56. One `on` run and none of the `off` runs added tests to the visible test file.

No difference in quality between the sides shows beyond the spread inside `off` itself, and the most careful single run was an `off` run. The probes are objective but few, and no one reviewed readability or design. A small task cannot show a quality gain that appears only on larger work.

## Limits

- One small fresh change of two phases on a main session at `opus` with medium effort. A subagent starts without the conversation, so the main session writes a brief for each phase and reads the result back; on a change this small that overhead is the likely cause, but the runs show only that the opus share of an `on` run alone cost more than a whole `off` run.
- The result says nothing about a long session where a large context is reused across many phases. That comparison is a separate change, `task-route-long-session`.
- Costs are the stored API-price cost of each session, never a limit; one task, one machine, one Claude Code version.
- Per D2, `regression` leaves routing off by default and stands.
