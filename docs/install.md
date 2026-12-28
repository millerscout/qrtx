# Install qrtx into your AI tool

`go install` gives you the `qrtx` binary and nothing else. Claude Code does not plan with qrtx until it has the skills, the hooks and an instruction to use them. Two commands do that and undo it:

```bash
qrtx install   # skills, sync hooks and the plan-with-qrtx block
qrtx remove    # takes out only what qrtx owns
```

## What `qrtx install` does

It works in the Claude Code config dir: `$CLAUDE_CONFIG_DIR` when set, else `~/.claude`.

| Part | Where | What |
|---|---|---|
| Skills | `skills/sdd-propose`, `sdd-apply`, `sdd-archive` | Created when missing, refreshed when they are an untouched copy of an older bundle, kept when you edited them |
| Builder agent (part of the skills) | `agents/qrtx-builder.md` | The agent `/sdd-apply` can hand a phase to when a project sets `apply_builder: phase` (off by default, unmeasured; see [config.md](config.md)). Only `qrtx install` creates it; `qrtx update` refreshes an untouched older copy and creates none, and an edited copy is kept |
| Hooks | `settings.json` | The eight `qrtx sync … --hook` hooks, merged beside your other hooks. One is a PostToolUse hook on Bash (`sync edit-guard`) that reminds the agent to use the Edit tool after a `sed -i`, `perl -pi` or heredoc edit; it blocks nothing, and `edit_guard: off` in `.sdd.yaml` silences it. Two more serve session rotation: a PostToolUse hook on `Edit\|Write` (`sync rotate --hook`) and a `PreCompact` hook (`sync compact --hook`); `qrtx update` or `qrtx install` adds them to a settings file that lacks them, and a session opened earlier needs a restart to load them |
| Block | `CLAUDE.md` | A `<!-- qrtx:begin -->` … `<!-- qrtx:end -->` block that says to use `/sdd-propose`, `/sdd-apply` and `/sdd-archive` inside a qrtx project and to ignore it elsewhere |
| Manifest | `qrtx-install.json` | What was installed, and whether you removed it |

A file it changes is backed up first, next to it, as `<file>.qrtx-bak-<time>` (the last five are kept). `settings.json` is written with its keys sorted and everything else in it kept; its mode is kept, a symlink is followed instead of replaced, and invalid JSON, or a file another program saved while qrtx was editing, makes the command stop without writing.

Run `qrtx install` again whenever something broke. After upgrading qrtx, `qrtx update` refreshes a complete install for you. A partial install (hooks only, say) gains no part: update refreshes its untouched older skills and names what is missing and `qrtx install`. A config dir with no qrtx, or one you took qrtx out of, is left alone, so `qrtx remove` stays removed. A healthy install reports `unchanged` for every part and writes nothing. The repair qrtx runs by itself at a session start never replaces skills that a newer qrtx wrote (the version is in `.qrtx-skills.json`): an older binary on your `PATH` says so once a day and leaves them, and `qrtx install` or `qrtx update` replaces them when you ask.

## Check and preview

```bash
qrtx install --check     # changes nothing; exit 1 when a skill, the builder agent, a hook or the block is missing or stale
qrtx install --dry-run   # prints what would change and writes nothing
qrtx remove --dry-run
```

## What `qrtx remove` does

It deletes the qrtx sync hooks, the marker block and the bundled skills and builder agent file that are still as qrtx wrote them (`agents/` goes only when that leaves it empty). It keeps your other hooks (legacy `sdd sync` hooks included), your settings, skills you edited and skills you wrote. It records that you removed qrtx in `qrtx-install.json`.

It works the same on a machine set up before these commands existed, because it recognises what qrtx owns from the files, not from the manifest.

## Tools

`--tools claude` is the only tool today and the default.

## See also

`qrtx init` sets up one project (skills, constitution, tracker); it refuses the home directory, whose `.claude/skills` is the global skills directory that `qrtx install` owns. `qrtx skills install --hooks` is the lower-level command `qrtx install` builds on. [Sync](sync.md) describes the hooks.
