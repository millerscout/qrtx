### Added

- **A setup wizard with arrow keys** (change `setup-wizard`): on a terminal, `qrtx init` and `qrtx tracker setup` ask with lists you move with up and down, left goes back, and Esc or Ctrl-C cancels without writing. `init` offers the tracker backend and confirms a summary before it writes, `tracker setup` with no backend opens the backend list, and the new `qrtx config edit` changes every option with the current value marked. Set `QRTX_PLAIN=1` for the line prompts; pipes, `TERM=dumb` and Windows use them already.
