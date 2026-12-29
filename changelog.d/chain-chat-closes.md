### Fixed

- **A chain's validation chat closes after the merge** (change `chain-chat-closes`): the sessions the chain starts now run `qrtx orca close-self --change <slug> --wait`, which leaves a process that closes the idle chat once origin's default branch holds the archive, and gives up after 14 days. A validation chat that hands off adds `--from-chain` to `qrtx change handoff --role validate`, so its replacement closes the same way. Run `qrtx update` for the skills.
