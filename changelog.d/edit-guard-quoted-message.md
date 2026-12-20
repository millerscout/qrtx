### Fixed

- **Edit guard: no reminder for a quoted commit message that mentions `sed -i`** (change `edit-guard-quoted-message`): the `sync edit-guard` hook now leaves the text of a plain quoted message argument (`-m "…"`, `-m '…'`, `-am`, `--message=`, `--body`, `--title`) of `git commit|tag|notes` and `gh pr|issue|release` out of the check, so `git add a b && git commit -q -m "… sed -i …"` no longer reminds. A double-quoted message that holds `$(…)` or a backtick still counts, and so does anything around the message.
