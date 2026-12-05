# Phase CI federation

- [x] 3.1 Add `source: github` in `tracker_oidc.go` (tests in `tracker_oidcsource_test.go`): read `ACTIONS_ID_TOKEN_REQUEST_URL` and its token in core (never in the plugin), request an ID token with the binding's audience, write nothing to disk, and give an `auth` error naming `permissions: id-token: write` when the variables are missing. verify: `go test . -run TestOIDCSource` with a test server covers the audience in the request and the missing-permission error. covers S11
{: id="phase-03-task-1"}
- [ ] 3.2 Add `source: google-metadata`: request an identity token for the audience from the metadata server (`Metadata-Flavor: Google`). verify: `go test . -run TestOIDCSource` covers the audience and a metadata server that is unreachable. covers S12
{: id="phase-03-task-2"}
