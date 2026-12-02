# Configuration

## `.sdd.yaml`

Optional, at the repository root. Every key is optional.

| Key | Type | Used by | Default |
|---|---|---|---|
| `validate_allow` | list of command prefixes | `change run-validate`, `finish-apply`, `archive --run-validate` | none beyond the built-ins |
| `quick_check` | shell command | `change archive --quick-check` | unset; the flag fails |
| `constitution` | list of Markdown files | `constitution show`, `change new`, `propose-context`, `review-packet`, `finish-propose` | `sdd/constitution.md` when it exists |
| `diff_check` | `warn`, `fail` or `off` | `finish-apply` | `warn` |
| `verify_packages` | list of package dirs | `verify-ast`, `sync-from-code`, `StatusForRepo` when no package is named | every directory with a `contract.sdd.md` |

### `diff_check`

Unstable until v1. `finish-apply` compares the files git shows as changed with the file paths named in the change's tasks (`Tasks` and `phases/*.md`). The changed files are those that differ from the merge-base of `HEAD` and the default branch (`origin/HEAD`, else `main`, else `master`), plus uncommitted and untracked files. It reports a ticked task that names a file the diff leaves alone, and a changed file that no task names. It leaves out `sdd/`, `contract.sdd.md`, `CHANGELOG.md`, `go.sum`, anything under `testdata/`, and a `_test.go` file whose non-test file is named (those test files are listed in one extra warning, never an error, since tests are where agents over-edit most). A `{: nodiff}` line under a task exempts its paths from the first report; a task that names no path is not checked.

| Value | Meaning |
|---|---|
| `warn` | Print each finding on stderr and exit as before. The default. |
| `fail` | Return the findings as an error. |
| `off` | Do not run the check. |

Outside git, with no default branch, or with no changes against it, `finish-apply` prints one `diff check: skipped (…)` line. In `fail` mode a check that could not run (not git, no default branch, no merge-base, a git error) returns an error instead of passing; only the empty-diff skip still passes. An older qrtx ignores the key.

### `routing`

Unstable until v1. Read only by `change route` and `change route-log`; other commands ignore its content.

```yaml
routing:
  enabled: false        # default
  models:
    standard: sonnet    # default
    strong: opus        # default
```

| Key | Meaning |
|---|---|
| `enabled` | `true` or `false`. Reported by `change route` for the agent that applies phases. |
| `models` | A model name for `standard` and for `strong`. No other key is accepted, and a name cannot be empty. |

The block's presence, on or off, is what allows `route-log` to record attempts. See [model tiers](format.md#model-tiers).

### Which `Validate` commands run

`run-validate` executes an unchecked `- [ ] V… <command>` line only when the command, after any leading `VAR=value` assignments, starts with one of:

- `go test `, `go run `
- `python3 -m unittest `, `python3 scripts/`
- `qrtx ` or `./qrtx ` (the CLI name)
- a `validate_allow` prefix

Lines marked `manual:` are skipped. Set `QRTX_RUN_VALIDATE=1` to run any command. Manifests are trusted input, like a Makefile; see [SECURITY.md](../SECURITY.md).

## Environment

| Variable | Effect |
|---|---|
| `QRTX_REPO` | Repository root. Otherwise the nearest directory with `go.mod`, else the working directory. |
| `QRTX_RUN_VALIDATE=1` | `run-validate` runs commands that are not allowlisted. |
| `QRTX_TELEMETRY_DIR` | Where [local telemetry](telemetry.md) and [routing records](telemetry.md#routing-records) are stored. `telemetry enable` also writes it into the Claude Code settings. |
| `QRTX_PACKET_PLANS`, `QRTX_PACKET_OUT` | Test-only: `TestReviewPacketSnapshot` writes review packets for a glob of plans, to compare two builds. |

## Files `qrtx` writes

- `sdd/changes/<slug>/` — new changes; `sdd/changes/archive/<date>-<slug>/` after archive.
- `<package>/contract.sdd.md` — `## Behaviour` appended on archive; exports rewritten by `sync-from-code`.
- `.sdd-graph.json` — written by `qrtx graph` and `propose-context --refresh-graph`.
- `.claude/skills/sdd-*/SKILL.md` — written by `qrtx skills install`.
- `sdd/constitution.md` — written by `qrtx constitution init`.
- The user's Claude Code settings and the telemetry store — written by `qrtx telemetry enable`; see [telemetry](telemetry.md).
