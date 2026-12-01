# Phase docs

- [ ] 4.1 Document scopes in `docs/providers.md` "Switching backends" (moves within one backend, scoped refs, what other worktrees' unscoped refs mean, `tracker.applied` and the hand-edit refusal and how to clear it, that a token must reach both places on one host, that an older qrtx's move leaves hand edits undetected until a new setup, and the downgrade steps: drain the outbox and rewrite scoped refs) and in `docs/tracker-protocol.md` (`scope` in capabilities); add a CHANGELOG "Unreleased" entry. verify: `go test ./... -count=1` passes with `git status --short testdata/golden` empty, and `go test -tags e2e ./e2e/ -count=1` passes. covers S14
{: id="phase-04-task-1"}
