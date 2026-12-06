# An example `docs.llm.command`

`llm.sh` is a starting point for the `docs.llm.command` setting of
[docs/config.md](../../docs/config.md): a program that `qrtx docs gen` runs to
add prose to the generated wiki pages and to name a package for scenarios no
task maps. qrtx ships no model client; this script only wraps one you choose.

It needs `sh` and [`jq`](https://jqlang.github.io/jq/).

## Try the wiring first

Stub mode answers with canned text and needs no model and no network:

```yaml
# .sdd.yaml
docs:
  llm:
    command: [sh, examples/docs-llm/llm.sh]
```

```sh
QRTX_LLM_STUB=1 qrtx docs gen
```

The path is resolved from the directory you run `docs gen` in. Each wiki page
gains a `<view>-prose` chunk reading `Stub prose for the <view> page.`, and the
`bdd-<slug>` page lists a `Suggested component (LLM)` line for each scenario no
task maps.

## Connect a model

Set `QRTX_LLM_CMD` to any program that reads a prompt on stdin and prints its
answer on stdout. The script runs it with `sh -c`, so a pipeline works. This is
the script's own shell: qrtx starts `docs.llm.command` without one.

```sh
QRTX_LLM_CMD='your-llm-cli --some-flag' qrtx docs gen
```

Edit the two prompts in `llm.sh` to suit your model. Ask for a short reply: the
script fails, and `docs gen` warns and keeps the page's earlier prose, when a
`prose` reply is empty, over 8192 bytes, or holds a `<!-- qrtx:` marker, and it
never truncates. A component reply is trimmed to its first line and accepted
only when it is exactly one of the listed packages.

## The protocol

One JSON request on stdin, one JSON reply on stdout.

```json
{"task": "prose", "view": "architecture", "specs": [ ... ]}
{"task": "name_component", "view": "bdd-<slug>", "scenario": {"id": "S2", "when": "...", "then": "..."}, "packages": ["cli", "wiki"]}
```

```json
{"text": "..."}
```

Replies are cached per view, so an unchanged view makes no new call; delete
`docs-llm-cache.json` in the qrtx state directory to ask again. `qrtx docs gen
--no-llm` skips the command for one run.

## What is sent

Only the page's generated diagram specs (as JSON, whole), scenario clauses and
the package directory list go in the prompt, never file contents. Whatever your model command does with them is
up to it, so check where it sends them before you turn this on.
