# Kaneo behind Google SSO, with no key on anyone's machine

A stock Kaneo accepts only its own API key. This page sets up a small proxy, `qrtx-kaneo-proxy`, in front of Kaneo so that a person needs only their Google sign-in: Google's [Identity-Aware Proxy](https://docs.cloud.google.com/iap/docs/signed-headers-howto) (IAP) signs each request, the proxy checks the signature and adds **one shared Kaneo key** on the way in, and nobody keeps a key of their own. Every address, project and audience below is a placeholder (`kaneo.example.com`, `<project id>`): use your own.

## Pick your route

| Your situation | Route |
|---|---|
| A stock Kaneo, people sign in with Google, you want no per-person key | **This page**: the proxy and a `keyless` host |
| A stock Kaneo and each person keeps their own key | `token_keychain` or `token_command` ([secrets.md](secrets.md)) |
| A Kaneo that accepts a verified OIDC token | The bearer routes in [providers.md](providers.md#kaneo) |

## Admin: set it up once

1. **Make the shared key.** In Kaneo, create a service user for qrtx and an API key for it, with the access qrtx needs on the project (read, create, update and comment). Store the key in Secret Manager as a secret named `kaneo-shared-key`: it never goes in a file in a repository, a flag or a chat ([Rule 8](../sdd/constitution.md), [secrets.md](secrets.md)). Note an owner and an expiry for it where your team keeps such notes.
2. **Write the allowlist.** One address or `@domain` per line, for example `user@example.com` and `@example.com`; `#` starts a comment. Store it as the secret `kaneo-proxy-allowlist`. IAP's own access roles say who may reach the service, the allowlist says who may use the shared key; keep it the shorter of the two. A `@domain` entry admits every account at exactly that domain (`@example.com` admits `anyone@example.com` but not an address at a subdomain such as `sub.example.com`), and case is ignored; for a small team, list addresses instead. The proxy reads the list at start, so a change needs a new revision.
3. **Deploy.** Build the proxy with [`examples/kaneo-proxy/Dockerfile`](../examples/kaneo-proxy/Dockerfile) and run it as the ingress container next to Kaneo with [`examples/kaneo-proxy/service.yaml`](../examples/kaneo-proxy/service.yaml). The key and the allowlist are mounted as files (`--key-file`, `--allow-file`); the proxy reads the key file on every request, so a new secret version takes effect without a redeploy. It refuses to start with no allowlist, no audience or no key.
4. **Turn on IAP** for the service and give each person the IAP access role (`IAP-secured Web App User`). Copy the audience from the IAP console (the "Get JWT audience code" action) and pass it as `--audience`: the proxy takes it as written and checks it on every request. The Cloud Run form of the audience is not on Google's signed-headers page, so do not build it by hand.
5. **Check the health path.** `/healthz` answers without a sign-in; every other path answers 401 without a valid IAP header.

## Each person: no key on the machine

1. Run `qrtx update` first (it updates the binary and the plugins). An older qrtx refuses a `credentials.yaml` that holds `keyless`, so do this before editing the file.
2. Bind the host without a key:

   ```bash
   qrtx tracker setup kaneo --url https://kaneo.example.com --project <project id> --keyless
   ```

   This writes `keyless: true` and the project scope. A host with no entry at all still fails with "not bound": qrtx never guesses that a host needs no key.
3. Bind your Google identity as the gateway identity, as in the [Gateway route](providers.md#kaneo): an `oidc.yaml` `gateway:` block whose `helper` prints a Google ID token for the IAP OAuth client (qrtx runs the helper and sends the token as `Proxy-Authorization`, which IAP accepts). How a person or service account gets that token is Google's part: see [programmatic authentication](https://docs.cloud.google.com/iap/docs/authentication-howto) and write the helper to match. `--login-as gateway` is for an identity provider that issues the token itself; Google IAP cannot take one through token exchange (see the exchange notes in [providers.md](providers.md#login-sign-in-through-your-companys-sso-qrtx-tracker-login)).
4. Run `qrtx tracker check`. Once it passes, remove the old key from your machine (`qrtx tracker secret clear <name>`, or the `token_env` entry), and say so to the admin so the old key can be revoked.

A keyless host sends only the gateway identity. If no identity is bound, qrtx stops with an error that says a keyless host takes only a gateway identity, and sends nothing.

## CI

Give the runner a Google service account that IAP admits, add its address to the allowlist, and bind the same `keyless` host and `gateway:` block with a helper that prints the service account's token (workload identity federation keeps a key file off the runner).

## How it works, and what it does not do

- The proxy checks the signed header on every request but the health path: ES256 signature against Google's IAP keys, issuer, audience and expiry. A missing or bad header is a 401 and nothing is sent to Kaneo, even if the request carries its own key. A valid header with an address that is not on the allowlist is a 403.
- For a request with no `Authorization`, no `x-api-key` and no cookie, it adds the shared key, but only for the calls the Kaneo plugin makes (reading and writing tasks, comments, labels, custom fields and task relations; the update calls for title, description, priority, status and assignee). Everything else, such as key, member and billing endpoints, gets a 403 from the proxy. A test replays the plugin's own flows against that list, so a new plugin call fails the build until the list learns it.
- A request that brings its own key, token or cookie passes through unchanged after the identity check, so the web page and older clients keep working while you roll out.
- The proxy never writes the key or the signed header to a log or a response. Each request except the health path is one log line: the address, the method, the path and the status.

**Blast radius.** The shared key stands for everyone who is signed in. If it leaks, whoever holds it can do what the service user can do in Kaneo until you revoke it. The call list and the allowlist limit what the proxy hands out, not what the key itself can do: give the service user the least access that works.

**Audit limit.** Kaneo sees one service user, so its own history shows "the service user" for every change made through the proxy. Who did what is in the proxy log (the address, method, path and status of each request, with `-` for the address when the request had no valid identity), so keep that log for as long as you need the trail. The proxy writes it to stderr, one line per request except the health path, each starting with a UTC timestamp, and qrtx sets no retention: it is whatever the place that collects stderr keeps (on Cloud Run, the Cloud Logging retention setting). Set and check that retention yourself.

**Rotation.** Make a new key in Kaneo, add it as a new version of `kaneo-shared-key`, and check one call through the proxy (`qrtx tracker check`). The next request reads the new file, so no restart is needed (if you mounted it as an environment variable instead, deploy a new revision). Then revoke the old key. Do this on a schedule that matches the expiry you noted, and at once if the key may have leaked ([secrets.md](secrets.md#when-something-leaks)).

**Rollback.** Per machine, restore the `token_env`, `token_command` or `token_keychain` entry in place of `keyless`. At the service, send ingress straight to Kaneo and remove the proxy container. Both routes work side by side while you roll out, because the proxy passes a request that carries its own key. Revoke the shared key afterwards.

## Troubleshooting

| You see | It means | Do |
|---|---|---|
| 401 from IAP itself (a Google page or a Google error) | IAP refused you before the proxy | Check your IAP role and that your identity token's audience is the IAP client |
| `kaneo proxy: no valid Google IAP identity on this request` | The proxy refused the signed header (missing, expired, wrong audience or not from IAP) | Check `--audience` against the IAP console and that traffic goes through IAP |
| `kaneo proxy: this Google account is not on the proxy allowlist` | You are signed in but not allowed to use the shared key | Ask the admin to add your address |
| `kaneo proxy: this method and path are not served with the shared key` | The call is outside the list | Use a key of your own for that call, or ask for the list to change |
| `kaneo proxy: the proxy has no key to send` or `could not reach Kaneo` | The key file is missing or Kaneo is down | Check the secret mount and the Kaneo container |
| The plugin says "Kaneo refused the API key or token" | The plugin words every 403 that way, even one from the proxy | Read the `kaneo proxy:` message in the error: it names who refused |
| `host … is not bound` | The host has no entry in `credentials.yaml` | Run the `--keyless` setup above |
| An error that a keyless host takes only a gateway identity | No gateway identity is bound for the host | Add the `oidc.yaml` `gateway:` block or `login.yaml` entry |
