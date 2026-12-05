# Phase expiry

- [ ] 1.1 In `tracker_oidc.go` add `tokenExpiry(tok string) (time.Time, bool)` reading the JWT `exp` claim (numeric seconds) through `jwtClaims`, and treat a non-numeric `exp` as absent, and refuse in `mintToken` (so for the token and the gateway identity alike) a token whose `exp` is not after now, with an `auth` error naming the host and the helper or source. verify: `go test . -run TestOIDCExpired` (new, in `tracker_oidc_test.go`, fake helper printing a JWT with `exp` ten seconds ago) covers the error text and zero plugin runs. covers S1
{: id="phase-01-task-1"}
- [ ] 1.2 Prove the accepted cases: a JWT with `exp` one hour ahead, a JWT with no `exp`, and an opaque access token. verify: `go test . -run TestOIDCNoExp` (new, in `tracker_oidc_test.go`) covers the three. covers S2
{: id="phase-01-task-2"}
