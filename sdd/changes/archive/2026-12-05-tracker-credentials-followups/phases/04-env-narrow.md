# Phase env-narrow

- [x] 4.1 Prove the first-party plugins answer `capabilities` under the narrowed environment: a test builds each plugin under `providers/` and `cmd/` of the tracker kind and runs `capabilities` with only the base set, with a `token_command` binding in `credentials.yaml`; the plugins are built once for the test run (a shared build step), not per case. verify: `go test . -run TestCapsNarrowEnv` (`TestCapsNarrowEnvFirstParty`, new, in `tracker_capsfirst_test.go`) lists each plugin and passes. covers S10
{: id="phase-04-task-1"}
- [x] 4.2 In `tracker_exec.go` give `pluginEnviron` a `narrow` flag that `run` sets for the `capabilities` operation (so a host-less plugin's other operations keep today's environment), and add the one retry in `Capabilities`, before `oidcHint`, with the full environment on an `auth` error when a `token_command` binding exists; `runPlugin` keeps its signature and delegates to a new `runPluginEnv` that takes `narrow`, so the wiki caller and `tracker_pluginenv_test.go` are unchanged; the retry sits in `run`, which still runs before `oidcHint`. verify: `go test . -run TestCapsNarrowEnv` also covers the dump with no `FOO_SECRET`, the retry for a fake plugin that fails `capabilities` with `auth` until it sees `FOO_SECRET`, and no retry for another error or with no `token_command` binding. covers S10,S11,S12
{: id="phase-04-task-2"}
- [x] 4.3 Keep the host rules for operations: a `token_command` host gets the full environment, a `token_env` host does not. verify: `go test . -run TestPluginEnvTokenCommand` (`TestPluginEnvTokenCommandOps`, new, in `tracker_pluginenv_test.go`) covers both. covers S13
{: id="phase-04-task-3"}

- [x] 4.4 In `docs/providers.md` and `docs/tracker-protocol.md` describe the expiry check, token reuse, stderr scrubbing with its 1 MiB line limit, and the narrowed `capabilities` call with its retry. verify: `go test . -run TestDocsCredentialFollowups` (new, in `tracker_docs_test.go`) asserts the new phrases in both files. covers S14
{: id="phase-04-task-4"}
- [x] 4.5 Add a CHANGELOG entry (`CHANGELOG.md`), run `qrtx change run-validate --change tracker-credentials-followups`, and archive with `/sdd-archive tracker-credentials-followups` on this branch. verify: `qrtx change list` no longer lists the slug.
{: id="phase-04-task-5"}
