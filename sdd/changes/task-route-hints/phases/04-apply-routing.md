# Phase apply follows the route

- [x] 4.1 Add a routing step to `skills/sdd-apply/SKILL.md`: read `change route --json` before each open phase; follow Q10, Q11 and Q12; brief the subagent with the manifest, the phase file and the same guardrails; let the main agent run the phase test, mark the tasks and call `change route-log`; on a `route` failure, apply as before, and tell the user unless the subcommand is missing. Name no host and no model. verify: `go test ./skills/ -run TestSkillApplyRouting` finds each rule in the text. covers S15,S16
- [x] 4.2 In `README.md` and `CHANGELOG.md`, say how to turn routing on and off, that skills must be reinstalled (`--force` for an edited copy), and that the saving is unmeasured. verify: `go test ./...` passes. covers S15
