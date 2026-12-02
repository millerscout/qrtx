# Why qrtx does not route phases to models

qrtx once had model routing, where `/sdd-apply` ran each phase in a subagent on a cheaper model. It was removed after a measurement. This page records that result and why a related paper is not followed yet.

## What was measured

One small two-phase change, main session on `opus` at medium effort, routing off against on, 5 runs each plus 5 calibration runs (all passing, all judged followed). Median cost at API prices: 0.2341 USD off, 0.3431 USD on, a 46.6% increase against a noise band of 18.0%. The `opus` share of an `on` run alone cost more than a whole `off` run. A check of the 15 finished work folders found no quality difference beyond the spread inside `off`. It was one task on one machine and did not test a long session, where a large context could be reused across many phases. The plan and numbers are in `sdd/changes/archive/2026-12-02-task-route-before-after/`.

## AgentCompress: plausible, not worth following yet

[AgentCompress](https://arxiv.org/abs/2601.05191) (Taha, Uddin, Alam) picks the precision of one model per workflow step, so a hard step keeps full precision and a clerical one drops to 4 bits. The idea is reasonable and close to what routing tried. This page does not follow its results because of what the sources themselves say. Each point below was read directly from the project page or from the arXiv HTML (v2), whose copy stops at section 4.3, so nothing is claimed about later sections or about what the full PDF says.

- **FP16 cost is estimated.** The paper says cost and latency combine runs on INT4, INT8 and INT2 with "calibrated estimation" for FP16, so the baseline it is measured against was not run.
- **The benchmark is private.** The project page says the 290-workflow benchmark and its human difficulty labels are not public, so the headline table cannot be rerun by anyone else.
- **One claim does not match its table.** The introduction says AgentCompress beats uniform INT8 on quality by more than 32 points; Table 1 shows 96.2% against 87.5%, 8.7 points.
- **The public notebook is not a reproduction.** The project page says it runs on synthetic workflows calibrated to Table 1 and is not a reproduction of the paper's numbers.

## What would change this

Results that hold on real runs: a baseline that was run rather than estimated, costs measured as time or money, and a benchmark that other people can run. Then a measurement like the one above, on a task with a known spread of step difficulty, would be worth planning as a new change.
