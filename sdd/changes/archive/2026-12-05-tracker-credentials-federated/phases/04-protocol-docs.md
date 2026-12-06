# Phase protocol and docs

- [x] 4.1 Document `auth_schemes` and the `credential` envelope field in `docs/tracker-protocol.md`, including `retry_credential`, the allowlisted plugin environment and that plugins without `auth_schemes` are `api_key` only. verify: `go test . -run TestDocsProtocol` or, when no such test exists, `grep -n 'auth_schemes' docs/tracker-protocol.md` prints the new section. covers S13
{: id="phase-04-task-1"}
- [x] 4.2 Replace the "planned" line in `docs/providers.md` with the `oidc.yaml` binding (and why it is not in `credentials.yaml`), the helper and source forms, the gateway slot, the Kaneo limit (gateway plus Secret Manager key until `kaneo-bearer-oidc`) and the GitHub and Jira limit. verify: `grep -n 'tracker-credentials-federated' docs/providers.md` prints no "planned" text. covers S14
{: id="phase-04-task-2"}
- [x] 4.3 Add a CHANGELOG entry (`CHANGELOG.md`) and archive the change on this branch with `/sdd-archive tracker-credentials-federated`. verify: `qrtx change list` no longer lists the slug.
{: id="phase-04-task-3"}
