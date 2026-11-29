# Phase docs

- [ ] 4.1 Document scopes in `docs/providers.md` "Switching backends" (moves within one backend, scoped refs, what other worktrees' unscoped refs mean, `tracker.applied` and the hand-edit refusal and how to clear it, the downgrade steps: drain the outbox and rewrite scoped refs) and in `docs/tracker-protocol.md` (`scope` in capabilities); add a CHANGELOG "Unreleased" entry. verify: `go test ./... -count=1` passes with `git status --short testdata/golden` empty, and `go test -tags e2e ./e2e/ -count=1` passes; setup tests expect `applied` in the written block. covers S14
{: id="phase-04-task-1"}
