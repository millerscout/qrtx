### Added

- **`qrtx install` and `qrtx remove`** (change `qrtx-install-remove`): `qrtx install` puts the three sdd skills, the sync hooks and a plan-with-qrtx block in the Claude Code config dir (`$CLAUDE_CONFIG_DIR`, else `~/.claude`), backing up each file it changes; run it again to repair or refresh. `qrtx install --check` changes nothing and exits non-zero when something is missing, and `--dry-run` prints what would change. `qrtx remove` takes out only what qrtx owns and leaves every other hook, setting and skill alone, including legacy `sdd` hooks.
