# Phase kit client and gateway slot

- [x] 2.1 In `providers/kit` (`serve.go`, `http.go`, `provider.go`, tests in `providers/kit/credential_test.go`), read `credential` from the request envelope when present and use it instead of calling `Credentials`; with none, keep the existing path. Answer `capabilities` before `NewClient` or `Credentials`, declaring `host` (the URL host with port), `cred_scope` and `auth_schemes`. verify: `go test ./providers/kit -run 'TestCredentialEnvelope|TestCapabilitiesBeforeCredentials'` covers the envelope token, the fallback to `token_env`, an unknown extra field ignored, and `capabilities` answered for a host with no binding. covers S2,S3,S17
{: id="phase-02-task-1"}
- [x] 2.2 Add `Creds.Gateway` (`providers/kit/credentials.go`) and a `GatewayAuth` step (`providers/kit/http.go`, tests in `providers/kit/credential_test.go`) that sets `Proxy-Authorization: Bearer`, applied beside the plugin's `AuthFunc`. verify: `go test ./providers/kit -run TestGatewayHeader` covers both headers on one request. covers S6
{: id="phase-02-task-2"}
- [x] 2.3 Keep the redirect rule (unchanged in `providers/kit/http.go`; test in `providers/kit/credential_test.go`) and prove neither header leaves the original host. verify: `go test ./providers/kit -run TestRedirect` covers a redirect to another host with both headers set. covers S15
{: id="phase-02-task-3"}
- [x] 2.4 Return `auth` with `retry_credential: true` (`tracker/envelope.go`, `providers/kit/http.go`, tests in `providers/kit/credential_test.go`; formatting fix in `cli/setup_oidc_test.go`) when the service answers 401 on an envelope credential; in core (`tracker_exec.go`, tests in `tracker_oidc_test.go`), replay the operation once with a freshly minted credential and stop after one retry. verify: `go test . -run TestCredentialRetry` covers success on replay, failure on replay without a third try, and no refresh when the first call succeeds. covers S7,S8
{: id="phase-02-task-4"}
