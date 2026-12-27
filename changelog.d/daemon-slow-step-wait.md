### Fixed

- **The daemon no longer stops working while it waits to restart** (change `daemon-auto-stop`): when qrtx is updated while the daemon checks for merged changes, which can take minutes, the outbox, watch and poll now keep running until that check ends.
