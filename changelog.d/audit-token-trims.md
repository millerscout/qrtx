### Added

- **A fresh session after an archive** (change `audit-token-trims`): the first prompt after `qrtx change archive` gets one rotation line, `This session archived <slug>`, that asks to start other work in a new session.
- **`--out` for the packets**: `qrtx change review-packet --out` and `critic-packet --out` write the packet to qrtx's state folder and print only its path, its size and what the author must still answer. `--out` takes no path.

### Changed

- **Leaner propose-context**: the backlog leaves out the change's own cards and shows a card another active change links as one line, named in `backlog_linked`.
- **The Kaneo list** reads a deferred description only for the tasks that pass the filter.
- `/sdd-apply` reads `pr_mode` with `qrtx config get pr_mode`, and the skills give a reviewer the packet's path.

### Removed

- The Mermaid `diagram` of propose-context's components, and the `url` of each backlog entry (`qrtx tracker get <ref>` still prints it).
