### Added

- **Orca chats close when the work is done** (change `orca-close-chat`): `qrtx change chain` starts its build and validate sessions as Orca workers and releases each once its work is verified; released chats stay readable, and `--keep` leaves them open. `qrtx orca close-self`, run in the background as the last step, closes the chat it runs in; the printed Orca steps use it when the go-ahead named archiving. An Orca without these calls behaves as before.
- **Phases as Orca workers** (change `orca-close-chat`): `qrtx change advance --change <slug>` starts each ready phase in its own worktree, counts it done only when it is merged and ticked, releases it with `--release <n>`, and `--watch` reports a stalled or gone worker. Phases run one after the other.
