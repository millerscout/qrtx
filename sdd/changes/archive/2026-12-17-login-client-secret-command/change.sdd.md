```change
name: login-client-secret-command
status: complete
packages: []
```

## Why

The shared Google Desktop OAuth client for Kaneo behind IAP lives in GCP Secret Manager. `login.yaml` reads its secret only from `client_secret_file` or `client_secret_env` (`src/qrtx-kit/login.go:25-33`), so on every new PC someone fetches the JSON with `gcloud` by hand and copies a file. `token_command` in `credentials.yaml` already solves this for API keys. This change gives the login client secret the same mechanism: `client_secret_command`, run by core when it needs the secret, with `--oauth-client-command` in `setup` as the matching entry point.

## User request

Add `client_secret_command` to a `login.yaml` host (`src/qrtx-kit/login.go`, read by `clientSecret` in `src/core/login_flow.go`): a command that prints the OAuth client JSON or the one-line secret on stdout, run at `qrtx tracker login` and at token refresh. It is mutually exclusive with `client_secret_file` and `client_secret_env`, its output is never logged or stored, it gets the environment `token_command` gets, and its errors name the host and the command but never the output. Add `--oauth-client-command "<cmd>"` to `qrtx tracker setup kaneo ... --login-google-iap` (`src/core/cli/setup_google.go`) as an alternative to `--oauth-client <file>`; it writes `client_secret_command` and takes the `client_id` from the command's JSON. The changelog says to update qrtx on every machine first. Out of scope: keychain storage for the secret, a built-in Secret Manager client.

## Acceptance

- On a clean PC with only `gcloud` signed in, `qrtx tracker setup kaneo ... --login-google-iap --oauth-client-command "gcloud secrets versions access latest --secret=kaneo-iap-client --project=leadhype-org" --yes`, then `qrtx tracker login <host>`, then `qrtx tracker check --read-only` all work with no file copied by hand.
- A `login.yaml` host with `client_secret_command` signs in and refreshes exactly as one with `client_secret_file` does, for a client JSON or a one-line output.
- The command's output (the secret) appears in no message, log, file, keychain entry, `login.yaml` or plugin environment; a failure names the host and the command.
- `client_secret_command` together with `client_secret_file` or `client_secret_env` is refused when `login.yaml` loads.
- Existing bindings (`client_secret_file`, `client_secret_env`, none) behave as before.
- `docs/providers.md` shows the new-PC walk-through with the command, and the changelog fragment says to update qrtx on every machine before adding the key.

## Requirements

- Q1 `login.yaml` SHALL accept `client_secret_command` (one shell command string) per host, and SHALL refuse it together with `client_secret_file` or `client_secret_env`, or with an empty or non-string value.
- Q2 Core SHALL run the command whenever it needs the client secret (code exchange at login, token refresh, revocation at logout) and SHALL take the secret from its stdout in either shape `client_secret_file` takes: an OAuth client JSON or one line.
- Q3 The command SHALL run with the environment `token_command` gets (core's environment plus `QRTX_CRED_HOST`), and SHALL be stopped after a time limit.
- Q4 The command's stdout SHALL be treated as a secret: scrubbed from every error and message core prints, and never written to disk, `login.yaml`, the keychain, the plugin environment or the outbox.
- Q5 A failing, timed-out or empty command SHALL fail with an `auth` error that names the host and the command, never its stdout, and SHALL leave the stored refresh token in place.
- Q6 `setup ... --login-google-iap --oauth-client-command "<cmd>"` SHALL run the command, read `client_id` from the client JSON it prints, and write the whole binding with `client_secret_command` in one call, leaving nothing half written.
- Q7 `--oauth-client` and `--oauth-client-command` SHALL be mutually exclusive, and one of them SHALL be required with `--login-google-iap`.
- Q8 Existing logins SHALL behave as before, and an older core SHALL refuse the new key rather than ignore it.

## Scenarios

- S1 (Q1) WHEN `login.yaml` has `client_secret_command: gcloud ...` for a host THEN `kit.LoadLogin` returns the binding with the command, and `client_secret_command` plus `client_secret_file` or plus `client_secret_env` is refused at load with a message naming the host and both keys.
- S2 (Q1) WHEN `client_secret_command` is empty, whitespace, a list or a map THEN load refuses it naming the host and key.
- S3 (Q2) WHEN the command prints a client JSON with `installed.client_secret` (or `web.client_secret`, or a top-level `client_secret`) THEN login's code exchange and the refresh both send that value as `client_secret`.
- S4 (Q2) WHEN the command prints one line (surrounding whitespace and a trailing newline trimmed) THEN that line is the secret; WHEN it prints several lines that are not JSON THEN login fails with `must print one line or an OAuth client JSON`, without the text.
- S5 (Q2) WHEN a logged-in host's ID token expires and refreshes, or the person runs `qrtx tracker logout <host>` THEN the command runs again for the refresh and for the revocation request, and a failing command at logout does not stop the keychain entry from being removed.
- S6 (Q3) WHEN the command runs THEN it sees `QRTX_CRED_HOST=<host>` and the process environment (so `gcloud` finds its config under `HOME`), and WHEN it runs longer than the limit THEN it is killed and the error says it timed out.
- S7 (Q4) WHEN the command prints a secret and anything later fails (token endpoint error that echoes it, a bad ID token) THEN the printed error shows `[redacted]` in its place; a test greps stdout, stderr, `login.yaml`, `credentials.yaml` and the fake keychain for the secret and finds none.
- S8 (Q4) WHEN a plugin runs THEN its environment holds neither the secret nor a variable set from it, and the command's stdout reaches no outbox record.
- S9 (Q5) WHEN the command exits non-zero THEN login fails with an `auth` error naming the host and the command string, plus the first stderr line (cut to 200 characters, stdout text replaced by `[redacted]`), and WHEN the command prints nothing THEN the error says it printed no client secret; neither error holds stdout.
- S10 (Q5) WHEN the command fails during a refresh THEN the call fails with an `auth` error carrying the login hint, and the stored refresh token is unchanged so the next call with a working command succeeds.
- S11 (Q6) WHEN `setup kaneo ... --login-google-iap --oauth-client-command "<cmd>" --yes` runs and the command prints a client JSON THEN `login.yaml` gets issuer Google, that `client_id`, `client_secret_command: <cmd>`, `login_scopes: [email]`, `as: gateway`, audience the client id (or `--audience`), `credentials.yaml` gets `keyless: true`, and neither file nor the output of setup holds the client secret.
- S12 (Q6) WHEN the command prints a one-line secret (no client id) or a JSON without `client_id` THEN setup stops before writing anything and says setup needs the client JSON; WHEN the command fails THEN setup stops with the same host-and-command error as S9 and writes nothing.
- S13 (Q6) WHEN the same setup is rerun with the same command THEN nothing changes ("unchanged"); WHEN the second file cannot be written THEN the first is put back, as for `--oauth-client`.
- S14 (Q7) WHEN both `--oauth-client` and `--oauth-client-command` are given, or `--oauth-client-command` is given without `--login-google-iap`, or neither flag is given with `--login-google-iap` THEN setup refuses before running anything, naming the flags.
- S15 (Q8) WHEN a host uses `client_secret_file`, `client_secret_env` or neither THEN login, refresh, logout and setup behave as before and run no command; the existing login tests pass unchanged.
- S17 (Q3) WHEN core runs the command from a hook, the sync daemon or a desktop-app session whose `PATH` lacks `gcloud` THEN the error names the host and the command and the shell's "not found" line, and says to name the program by its full path (setup does not rewrite the command); WHEN the command names `gcloud` by full path THEN it runs with that same minimal `PATH`.
- S18 (Q5) WHEN a refresh waits on a slow command inside `login.lock` THEN a second caller waits up to `loginLockWait` (40 seconds), which is longer than the command limit, so it gets the new token instead of a lock failure.
- S16 (Q8) WHEN `login.yaml` holds `client_secret_command` THEN a core without this change refuses the whole file (its unknown-key check in `LoadLogin`); this is stated in the changelog and in `docs/providers.md`.

## Decisions

- D1 `client_secret_command` is a shell string, run with `sh -c` (`cmd /C` on Windows) like `token_command`. Rejected: an argv list because `token_command` is a string (the issue's "argv list or string" is met by the string form), a second parser would differ from it, and a pipeline or quoting in `gcloud ... | jq` needs the shell.
- D2 Share the runner: move the body of `runTokenCommand` (`src/qrtx-kit/credentials.go:321`) into an exported `kit.RunSecretCommand(command string, env []string, timeout time.Duration) (stdout, stderr string, err error)` that both call. Rejected: a second copy in core because the environment and quoting rules would drift, which the issue asks to avoid ("the environment that `token_command` gets").
- D3 Time limit 30 seconds for the client secret command, against 10 for `token_command`. Rejected: 10 because `gcloud` cold start plus a Secret Manager call can pass it on a slow network, and the command runs only at login, refresh (about hourly) and logout.
- D4 Environment is `os.Environ()` plus `QRTX_CRED_HOST=<host>`; `QRTX_CRED_SCOPE` is not set (no scope applies to the login client). Rejected: also passing the client id because the command already knows what it fetches.
- D5 Parse both shapes with one function shared with `client_secret_file`: split `readClientSecretFile` into read-and-warn and `parseClientSecret(text) (secret string, kind error)`, and have each caller wrap the error with its own key name (`client_secret_file <path>` or `client_secret_command` for <host>). Rejected: copying the JSON struct because a third Google shape would then need two edits.
- D6 Errors name the host and the command, and add the first stderr line (200 characters, stdout redacted) as `token_command` does (`commandDetail`, `src/qrtx-kit/credentials.go:343`). Rejected: naming no stderr at all because `gcloud` says why it failed there (not signed in, no access to the secret) and that is the one thing a person needs; stdout, which holds the secret, is never printed.
- D7 The secret is held in memory for one call and added to the scrub list with `rememberLoginSecrets` (as `client_secret_file` does at `login_flow.go:429`); no cache across calls. Rejected: caching in the keychain because the issue puts that out of scope and Rule 8 keeps the value out of storage; the cost is one command run per refresh.
- D8 `setup` runs the command once, before the confirmation prompt, because it needs `client_id` to show what will be written; the prompt shows the command and client id only. Rejected: asking first and running after because the person would confirm a binding with an unknown client id.
- D9 `setup` accepts only a JSON from `--oauth-client-command` (it needs `client_id`). Rejected: a `--client-id` flag for the one-line case because `--login-client-id` is a refused flag of `--login-google-iap` and the Google desktop client always ships as JSON; a hand-written `login.yaml` may still use a one-line command.
- D10 A new core refuses the same loading rules as before and an old core refuses the new key; no compatibility shim. Rejected: a version bump of `login.yaml` because `client_secret_file` shipped the same way and the changelog already carries the "update every machine first" line.

- D11 The command runs inside `login.lock` (as the refresh does today) and its limit stays under `loginLockWait` (`src/core/login_refresh.go:19`, 40 seconds): a test fails when the limit is raised to or past the wait. Rejected: fetching the secret before the lock because a second caller would then fetch it again for nothing and the refresh already reads the entry under the lock.
- D12 The command is stored as written and `PATH` is whatever the caller has. Rejected: resolving `gcloud` to an absolute path in setup because the same `login.yaml` is copied between PCs and OSes (`~` paths exist for that) and an absolute path would not travel; docs tell a person whose hooks lack `gcloud` on `PATH` to write the full path.

## Risks

- The command runs arbitrary shell at refresh time → `login.yaml` lives in the person's own config directory, as `credentials.yaml` does for `token_command`; setup writes the command only from the person's own flag; docs say not to put a literal secret in it (`echo SECRET` would store the value by value; Rule 8).
- A slow or hanging `gcloud` stalls a tracker call → the 30 second limit, and the error names the command so it can be run by hand.
- The command succeeds with output that is not the secret (wrong secret id) → the token endpoint answers `invalid_client`; the error shows the redacted value and the hint to run the command by hand.
- A pager or prompt in the command waits on stdin → stdin is not connected (as for `token_command`), so it fails fast.
- Runs once more per refresh than the file route → a refresh happens about hourly; accepted in D7.
- PRs: one for the change.

Deploy: ship core and kit together (one binary). `login.yaml` with `client_secret_command` is read only by this version, so update qrtx on every machine before adding the key or running the new `setup` there; machines still on an older qrtx keep working while their own `login.yaml` is unchanged. Roll the shared `login.yaml`, if any, last.

Rollback: remove `client_secret_command` from `login.yaml` (put `client_secret_file` or `client_secret_env` back), then downgrade; the refresh token in the keychain is untouched by this change, and an older core refuses a `login.yaml` that holds the new key.

## Observed

- `LoginBinding` holds `ClientSecretEnv` and `ClientSecretFile` with yaml tags, and `Validate` refuses both together (`src/qrtx-kit/login.go:25-33`, `:166-179`); allowed keys are the `loginHostKeys` map (`src/qrtx-kit/login.go:77`), and `LoadLogin` refuses a key not in it (`:285`), which is why an older core refuses the file.
- `clientSecret(b)` is the one reader of the secret, called at login (`src/core/login_flow.go:566`), refresh (`src/core/login_refresh.go:218`) and revocation (`src/core/login_flow.go:723`); `readClientSecretFile` parses the JSON (`installed`, `web`, top-level) or one line, returns errors that name the path and never contents, and `clientSecret` calls `rememberLoginSecrets` on the value (`login_flow.go:423-446`, `:455-510`).
- `runTokenCommand` runs `sh -c` (`cmd /C` on Windows), 10 second limit, `os.Environ()` plus `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE`, trims stdout, and on failure prints the first stderr line (200 characters) with stdout redacted via `commandDetail` (`src/qrtx-kit/credentials.go:321-356`).
- `googleIAPFromFlags` reads `--oauth-client`, takes `client_id` and `client_secret` from `installed` or `web`, and writes `ClientSecretFile` as `portablePath` (`src/core/cli/setup_google.go:48-100`); `googleIAPConflicts` lists the refused flags (`:18-21`); `bindGoogleIAP` prints `describeLogin`, asks, writes `login.yaml` then `credentials.yaml`, and restores the first on failure (`:130-230`); `describeLogin` prints the two secret keys (`src/core/cli/login.go:164-171`).
- `withoutLoginSecrets` strips only `client_secret_env` variables from plugin environments (`src/core/login_refresh.go:60-90`); a command's output never enters the environment, so it needs no change.
- `refreshLogin` runs under `withLoginLock` (`src/core/login_refresh.go:102`), which waits `loginLockWait`, 40 seconds (`:19`); `revokeLogin` has no host argument (`src/core/login_flow.go:723`).
- The sync daemon is started by `qrtx sync heartbeat` (a hook) with `os.Environ()` plus the repo root (`src/core/sync_daemon.go:74-76`), so a command run from a hook or the daemon sees the hook's environment, which a desktop app may leave without Homebrew's `gcloud` on `PATH`; nothing in the repo resolves `PATH` for it. `hasFlag` and `flagValue` match the whole argument (`src/core/cli/tracker.go:920-948`), so `--oauth-client-command` does not trip `--oauth-client`; `need` prompts on a terminal when its flag is missing (`src/core/cli/setup.go:48`).
- Installed `qrtx` is v0.11.44 and `origin/main` is v0.11.46 (`git log origin/main`); this plan is written on `origin/main` in a worktree because the main checkout holds another change's uncommitted edits. The tracker (`localhost:5173`) was down, so no card was made (`qrtx tracker card login-client-secret-command` later).
- Docs that name the file route: `docs/providers.md:247,310,315,327-358`, `docs/secrets.md:47`; `TestDocsIAPLogin` guards the IAP docs (`src/core/docs_iap_test.go:16`).

## Assumptions

- The person's shell has `gcloud` on `PATH` when core runs (hooks and the daemon inherit the login environment); if not, the error names the command and the exit status.
- A Google Desktop client secret is not confidential (as `docs/secrets.md:47` says), but the command's output is still treated as a secret.
- `QRTX_CRED_HOST` is enough context for a command that needs to know the host; no one needs `QRTX_CRED_SCOPE` here.
- Windows runs the command with `cmd /C`, as `token_command` does; the Windows keychain behaviour is unchanged.

## Non-goals

- Storing the secret in the OS keychain.
- A built-in Secret Manager client or any cloud SDK.
- A `--login-client-secret-command` flag for the generic `--login-issuer` setup path (only `--login-google-iap` gets `--oauth-client-command`).
- Protecting a literal secret typed into the command string.

## Deferred

(none)

## Tasks

### Phase run-and-read-the-secret
{: id="phase-01" status="accepted" file="phases/01-run-and-read-the-secret.md"}

### Phase setup-flag
{: id="phase-02" status="accepted" file="phases/02-setup-flag.md"}

### Phase docs-and-changelog
{: id="phase-03" status="accepted" file="phases/03-docs-and-changelog.md"}

## Validate

- [x] V1.1 `go test ./src/qrtx-kit -run 'TestLoginClientSecretCommand|TestRunSecretCommand'` covers S1,S2,S6
- [x] V1.2 `go test ./src/core -run 'TestClientSecretCommand'` covers S3,S4,S5,S6,S7,S8,S9,S10,S17,S18
- [x] V1.3 `go test ./src/core/cli -run 'TestSetupLoginGoogleIAPCommand'` covers S11,S12,S13,S14
- [x] V1.4 `go test ./src/core ./src/qrtx-kit -run 'TestLogin|TestGoogleIAPLogin|TestClientSecretFile|TestLoginClientSecretFile' -count=1` covers S15
- [x] V1.5 `go test ./src/core -run 'TestDocsIAPLogin'` covers S16
- [x] V1.6 manual: with the command `printf '{"installed":{"client_id":"id","client_secret":"s"}}'` (no gcloud needed) run `qrtx tracker setup kaneo ... --login-google-iap --oauth-client-command ... --yes` on a scratch config dir and confirm `login.yaml` holds the command and no `s` covers S11

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan, written with `/sdd-propose` before any code.
- C2 Rule 2 (plan, code and archive in one PR) → one PR for the change (Risks `PRs:` line); task 3.4 archives on the same branch.
- C3 Rule 3 (Validate lines are targeted) → every Validate line names a `-run` filter and package; V1.4 is a filtered run, not `./...`.
- C4 Rule 4 (Edit tool, no chained edit and test) → apply edits with the Edit tool and run tests as separate commands.
- C5 Rule 5 (long runs in the background) → any run over a minute goes in the background.
- C6 Rule 6 (no useless folders) → tests use `t.TempDir()`; task 3.4 checks `git worktree list` and removes this change's worktree.
- C7 Rule 7 (one go-ahead) → plan acceptance; the push and PR go-ahead is asked once at apply.
- C8 Rule 8 (credentials by reference) → `client_secret_command` stores a command that fetches the secret, never the value (S7, S11); output is held in memory, scrubbed and never stored (D7); the Risks line warns against a literal in the command.
- C9 Rule 9 (sync the base) → task 3.4 runs `qrtx change sync-base` when `pr_sync` is set.

## Review

- R1 D5 `readClientSecretFile()` has one call site (`clientSecret`, `src/core/login_flow.go:425`) → not a conflict because the split keeps its messages unchanged and the new branch calls `parseClientSecret` directly; task 1.3 pins the old messages with the unchanged `TestClientSecretFile`.
- R2 D7 S5 `revokeLogin(e, b)` (`src/core/login_flow.go:723`) has no host argument, while D4 and task 1.4 need the host for `QRTX_CRED_HOST` and for the error text → task 1.4 passes the host from `RunLogout`'s caller into `revokeLogin` (the entry `e` is keyed by it); a failed command there is ignored as the `secret, _ =` line already does, so S5's logout case holds.
- R3 S9 D6 The issue says errors never carry "the output"; D6 includes the first stderr line → stderr is not the secret and is what says why `gcloud` failed; stdout is redacted from it as `commandDetail` does, and Q5 and S9 say "never stdout"; no change.
- R4 K3 S7 A wrong-but-valid output is not the secret the issuer expects and may be echoed by the token endpoint → covered: `rememberLoginSecrets` is called on the raw stdout and on the parsed secret before any error is built (task 1.4), and S7 greps all output.
- R5 S6 `kit.RunSecretCommand` uses `exec.CommandContext` with `sh -c`; killing `sh` can leave `gcloud` running as a grandchild holding the pipe open, so `cmd.Run` blocks past the limit → task 1.2 sets `cmd.WaitDelay` (a few seconds) so the pipes are closed after the kill, and `TestRunSecretCommand` runs a command that spawns a child sleeping past the limit.

## Gaps

- G1 Tasks `qrtx tracker login` has its own flags that write `login.yaml` (`--login-client-secret-env`, `src/core/cli/login.go:96`); a command variant there is not asked for → deferred: Non-goals (only `--login-google-iap` gets the flag).
- G2 Validate No test runs the real `gcloud`; CI proves the flow with shell `printf` commands against the fake issuers, like the Google flow today → applied: V1.6 is a manual check, and the docs say to run `qrtx tracker login` and `check --read-only` once on a new PC.
- G3 Tasks The worktree for this change was cut from `origin/main` (v0.11.46) while the installed `qrtx` is v0.11.44 → applied: task 3.4 syncs the base and checks `git worktree list`.
- G5 Scenarios the key is read from hooks and the daemon, where `PATH` may lack `gcloud` (the issue's own complaint about env vars) → applied: Observed, D12, S17 and task 1.5 (test with a minimal `PATH`), docs task 3.1 says to use a full path.
- G6 Decisions the command runs under `login.lock` for up to 30 seconds → applied: D11, S18 and a task 1.4 test that the limit stays under `loginLockWait`.
- G7 Tasks `need` would prompt on a terminal before the new flag is considered → applied: task 2.1 branches on `--oauth-client-command` before calling `need`; flags match whole arguments, so no prefix clash (Observed).
- G8 Validate the docs and changelog checks used the old `TestDocsIAPLogin`, which knows nothing of the new key → applied: tasks 3.1 and 3.3 extend `TestDocsIAPLogin` with the walk-through text and the "update qrtx on every machine first" line.
- G4 Acceptance The tracker card was not created (Kaneo at `localhost:5173` was down) → none: run `qrtx tracker card login-client-secret-command` when it is up; it does not block planning.
