# Phase hardening

- [x] 1.1 Give `pluginEnviron` the plugin kind in `tracker_exec.go` (through `runPlugin`'s signature, with callers in `tracker_exec.go` and `docs_wiki_exec.go`) and skip the `token_command` full-environment rule for a wiki plugin. verify: `go test . -run TestPluginEnvWiki` (new, in `tracker_pluginenv_test.go`) covers a wiki plugin with `token_command` bound, and the tracker host cases that keep the full environment. covers S1,S2
{: id="phase-01-task-1"}
- [x] 1.2 In `mint` (`tracker_exec.go`), when the plugin reported no host, `oidc.yaml` has hosts and `AuthSchemes` contains `bearer` or `gateway`, return an `auth` error naming the missing host and `qrtx plugin update` before any helper runs. verify: `go test . -run TestOIDCBindingNoHost` (new, in `tracker_oidc_test.go`, using the fake plugin's `schemes` file with no `host` file) covers the refusal with zero helper runs, an `api_key`-only plugin, and an empty `oidc.yaml`. covers S3,S4
{: id="phase-01-task-2"}
- [x] 1.3 In `mintCredential` (`tracker_oidc.go`) name an empty scope `(none reported)` in the scope error. verify: `go test . -run TestOIDCHelperUnreportedScope` (new, in `tracker_oidc_test.go`) covers the message and a helper that did not run. covers S5
{: id="phase-01-task-3"}
- [x] 1.4 Add `providers/kaneo/gateway_test.go`: call `kit.Serve` with `kaneo.Provider` and an envelope `credential: {"gateway": "G"}`, the key bound by `token_env`, against the fake API behind a recording wrapper. verify: `go test ./providers/kaneo -run TestKaneoGatewayHeaders` covers both headers on one request and a successful `list_issues`. covers S6
{: id="phase-01-task-4"}
- [x] 1.5 In the OIDC section of `docs/providers.md` state that no first-party plugin declares `bearer` and that they receive OIDC through `gateway`, and in `docs/tracker-protocol.md` say the refusal of a plugin without `auth_schemes` applies once it reports its host. verify: `grep -n 'no first-party plugin declares' docs/providers.md` prints the line. covers S4,S7
{: id="phase-01-task-5"}
- [x] 1.6 In `pluginBaseEnv`'s caller `pluginEnviron` (`tracker_exec.go`) pass the prefixes `AWS_`, `GOOGLE_`, `CLOUDSDK_` and `AZURE_` for the wiki kind only. verify: `go test . -run TestPluginEnvWikiCloud` (new, in `tracker_pluginenv_test.go`) covers the three cloud variables kept for a wiki plugin, `FOO_SECRET` dropped, and a tracker plugin seeing none of them. covers S8
{: id="phase-01-task-6"}
- [x] 1.7 In `runPlugin` (`tracker_exec.go`) replace the minted token and gateway identity with `[redacted]` in the error message of a plugin response when a credential was sent. verify: `go test . -run TestOIDCHelperRedacts` (new, in `tracker_oidc_test.go`, the fake plugin in `tracker_helper_test.go` echoing the credential in its error) covers both strings removed and the rest of the message kept. covers S9
{: id="phase-01-task-7"}
- [x] 1.8 In `docs/providers.md` and `docs/tracker-protocol.md` say that `env_allow` is read from `oidc.yaml`, which a user with no OIDC may create with only that key, that the wiki cloud variables pass by default, and that a plugin MUST NOT print a credential. verify: `grep -n 'env_allow' docs/providers.md docs/tracker-protocol.md` prints the new text. covers S10
{: id="phase-01-task-8"}
- [x] 1.9 Run `qrtx change run-validate --change tracker-credentials-hardening`; if a `grep` Validate line is refused, replace it with a `go test` docs check (`tracker_docs_test.go`). Add a CHANGELOG entry (`CHANGELOG.md`), noting that a bullet under `## Unreleased` cuts a release on merge, and archive the change on this branch with `/sdd-archive tracker-credentials-hardening`. verify: `qrtx change list` no longer lists the slug.
{: id="phase-01-task-9"}
