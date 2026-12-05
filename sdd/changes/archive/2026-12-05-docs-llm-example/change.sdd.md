```change
name: docs-llm-example
status: complete
packages: []
```

## Why

`docs.llm.command` (change `wiki-llm-enrich`) is documented as a protocol only: a JSON request on stdin, `{"text": ...}` on stdout. A user must write the program from scratch, and nothing proves the documented protocol works with a real script. A small shipped example closes both gaps.

## User request

"do remove and plan": plan the follow-up I suggested, an example script for `docs.llm.command`, so users have a working starting point.

## Acceptance

- `examples/docs-llm/` holds a script a user can point `docs.llm.command` at, and a README that shows the `.sdd.yaml` block and what each request and reply looks like.
- The script runs without any model in a stub mode, so a user can check the wiring before connecting one.
- In real mode the script pipes a prompt to the program named in `QRTX_LLM_CMD` and prints its answer as the reply; it replies for a component request only with a package from the request's list.
- A test runs `qrtx docs gen` with the example script in stub mode and shows prose in the wiki page, so the example cannot drift from the protocol.

## Requirements

- Q1 The example script SHALL read one request on stdin and print one reply `{"text": "..."}` on stdout for both tasks, `prose` and `name_component`.
- Q2 The example SHALL work in stub mode with no network and no model.
- Q3 In real mode the script SHALL send only the request's spec text, scenario clauses and package directory list to `QRTX_LLM_CMD` and SHALL answer a component request with one of the listed packages or fail.
- Q5 In real mode the script SHALL fail, with a message on stderr and nothing on stdout, when a `prose` reply is empty, over 8192 bytes or holds a `<!-- qrtx:` marker, instead of truncating.
- Q4 A test SHALL run the example through `docs gen` so a protocol change breaks it.

## Scenarios

- S1 (Q1) WHEN the script gets a `prose` request in stub mode THEN it prints `{"text": ...}` naming the view.
- S2 (Q1) WHEN the script gets a `name_component` request in stub mode THEN it prints the first package of the request's list.
- S3 (Q3) WHEN `QRTX_LLM_CMD` is set and prints a package that is not in the list THEN the script exits non-zero and prints nothing on stdout.
- S4 (Q3) WHEN `QRTX_LLM_CMD` is unset and stub mode is off THEN the script exits non-zero with a message naming `QRTX_LLM_CMD`.
- S5 (Q4) WHEN `docs gen` runs with the example in stub mode THEN `generated/architecture.md` holds an `architecture-prose` chunk from the script.
- S6 (Q2) WHEN the test machine has no `jq` THEN the test skips instead of failing.
- S7 (Q5) WHEN `QRTX_LLM_CMD` prints an empty reply, more than 8192 bytes, or text with `<!-- qrtx:` for a `prose` request THEN the script exits non-zero with a message on stderr and prints nothing on stdout.
- S8 (Q3) WHEN `QRTX_LLM_CMD` prints a package with spaces around it or a second line for a `name_component` request THEN the script trims it to the first line and accepts it only if it equals a listed package.

## Decisions

- D1 The script is POSIX `sh` using `jq` to read the request and build the reply. Rejected: a Go example because a shell script is the shortest path for users wrapping an existing LLM command, and `jq` is the safe way to emit JSON.
- D2 Stub mode is switched by `QRTX_LLM_STUB=1` and real mode by `QRTX_LLM_CMD`, a command string run by `sh -c` with the prompt on its stdin. Rejected: baking in one vendor's CLI because the repository is vendor-neutral.
- D4 The prompt is built only from the request's `specs`, `scenario` and `packages` fields, and a reply that `docs gen` would reject makes the script fail rather than shorten it. Rejected: truncating a long reply because silent cuts hide a bad prompt; the README tells the user to ask for a short reply.
- D5 `docs.llm.command` for the example is `["sh", "<path>/llm.sh"]`, so the no-shell rule still holds for qrtx and only the script's own `QRTX_LLM_CMD` goes through `sh -c`; the README says so and that the path resolves from the working directory of `docs gen`. Rejected: running the example from `PATH` because it is not installed.
- D3 The example lives in `examples/docs-llm/` next to the other examples and is run from there by the test via its path. Rejected: embedding it in the binary because it is documentation, not product.

## Risks

- `jq` is missing on a user's machine → the README names it as a requirement and the script says so when it is absent.
- The example prompts drift from what models need → they are examples; the README says to edit them.

Deploy: n/a (an example file and a test).

Rollback: n/a (revert the pull request).

## Observed

- `src/core/docs_llm.go` defines the protocol: `askLLM` sends one JSON request on stdin and reads `{"text": ...}`; the request types are `llmProseRequest` (`task: "prose"`, `view`, `specs`) and `llmComponentRequest` (`task: "name_component"`, `view`, `scenario`, `packages`).
- `src/core/docs_llm_test.go` holds `llmFixture`, a fake shell command and the tests `TestLLMProse` and `TestLLMSuggest` that run `GenerateDocs` with it.
- `docs/config.md` documents `docs.llm.command` and the two request shapes but names no example.
- `examples/` holds `kaneo`, `planka` and `tic-tac-toe`, each with a `README.md`.
- `jq` is at `/usr/bin/jq` on this machine.
- Planned new files: `examples/docs-llm/llm.sh`, `examples/docs-llm/README.md`, and a test `TestLLMExample` in `src/core/docs_llm_example_test.go` (the core package sits under `src/core` since the repository layout change; the script is reached as `../../examples/docs-llm/llm.sh`); edited: `docs/config.md`, `CHANGELOG.md`.

## Assumptions

- The example may require `jq`; the test skips without it.
- The real-mode command reads its prompt on stdin and prints plain text, like most LLM CLIs.

## Non-goals

- Shipping an LLM client or choosing a vendor.
- Changing the `docs.llm` protocol.

## Deferred

(None.)

## Tasks

### Phase example script and test
{: id="phase-01" status="accepted" file="phases/01-example.md"}

## Validate

- [x] V1.1 `go test ./src/core -run LLMExample` covers S1,S2,S3,S4,S5,S6,S7,S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned under `sdd/changes/docs-llm-example/`.
- C2 Rule 2: archive in the implementing PR → task 1.4 archives it in the same PR.
- C3 Rule 3: Validate lines are targeted → V1.1 names one test pattern and its scenarios.
- C4 Rule 4: edit with the Edit tool and never chain an edit with a test, commit or push → the implementation uses Write and Edit, and runs each test, commit and push as its own command.
- C5 Rule 5: long test runs go in the background → the one full-suite run before the commit goes in the background.

## Review

- R1 Q3 the prompt must carry the package list, so "only spec and scenario text" was false → Q3 now names the package directory list and D4 limits the prompt to those fields.
- R2 Q3,Q5 a real reply can be empty, over 8 KiB or hold a marker, and the plan had no behaviour for it → Q5, S7 and D4: the script fails and does not truncate; S8 trims a component reply to its first line.
- R3 docs/config.md says qrtx ships no program → task 1.2 rewords it to "ships only an example" and points at `examples/docs-llm/`.
- R4 hint the prose request has `view` but no `scenario` or `packages` → not a conflict because the script reads those fields only for `name_component`.
- R5 hint a stub prose reply cannot be rejected by `askLLM` → not a conflict because it is short and non-empty; the stub component reply uses the first listed package, which `ScanGoPackages` always provides.
- R6 hint `QRTX_LLM_CMD` through `sh -c` against the no-shell rule → not a conflict because the rule covers how qrtx starts `docs.llm.command`; D5 says so.
- R7 hint a test's environment variables reaching the child → not a conflict because `cmd.Env` is unset so the child inherits them; the test sets `QRTX_LLM_STUB` itself and does not run in parallel.
- R8 hint the 8 KiB cap and marker rule → covered in R2.
- R9 C1-C5 the reader found no rule broken or missing → not a conflict because each rule has its own C line.
