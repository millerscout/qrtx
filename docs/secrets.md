# Where credentials live

One rule covers every integration (Rule 8 of the [constitution](../sdd/constitution.md)): **a file holds a reference to a secret, never the secret, and qrtx fetches the value at the moment of use.** A key never goes in a command-line flag, a URL, a log, an outbox entry, a plan or a doc. This page says which place to use.

## Pick a place, in this order

1. **No stored secret.** A gateway or workload identity: an `oidc.yaml` or `login.yaml` binding ([providers.md](providers.md#oidc-sign-in-with-sso-or-federate-from-ci)), or the identity your CI runner already has. Nothing to leak, nothing to rotate.
2. **Your own static key: the OS keychain.** Store it once, name it in `credentials.yaml`:

   ```bash
   qrtx tracker secret set <name>
   qrtx tracker setup <backend> … --token-keychain <name>
   ```

   `secret set` asks on a hidden prompt, or reads the value from stdin when stdin is not a terminal (`pbpaste | qrtx tracker secret set <name>`). It has no flag that takes the value, because a flag shows in the process list and your shell history. `qrtx tracker secret clear <name>` removes it. Only qrtx core reads the keychain, and it hands the key to the plugin for one call, so a plugin never reads other items.
3. **A key you already keep in a manager: `token_command`.** qrtx runs the command, in its own environment, with `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE` set, and uses what it prints. Recipes:

   ```yaml
   hosts:
     tracker.example.com:
       token_command: "op read op://<vault>/<item>/credential"
       scopes: ["<project>"]
   ```

   Other commands that print a secret: `gcloud secrets versions access <version> --secret=<name>`, `vault kv get -field=<field> <path>`, `pass show <entry>`. Name a version, not `latest`, when the value must not change under you.
4. **A server's shared key.** Keep it in the platform's secret manager and mount it as a **file** that the process reads (`--key-file`), not as an environment variable: a Cloud Run secret volume updates without a redeploy, while an environment variable is fixed at start and should name a pinned version. The Kaneo proxy in [kaneo-sso.md](kaneo-sso.md) is the example.
5. **An environment variable (`token_env`)** is for CI runners that inject a secret for one job, and for a quick start. It sits in the process environment of everything you start, so prefer 1 to 3 on a workstation.

There is no qrtx-owned encrypted store and no built-in Vault client: the places above already do that job, and a second one would be a second thing to protect.

## Say who owns a static secret and when it lapses

A binding may carry `owner`, `expires` and `rotated`:

```yaml
hosts:
  tracker.example.com:
    token_keychain: <name>
    owner: <team or person>
    expires: 2027-03-01
    rotated: 2026-12-01
    scopes: ["<project>"]
```

`qrtx tracker check` prints a `WARN` for a key that has expired or expires within 14 days, and for a minted token that lives more than 24 hours. It never fails or blocks a request because of a date: the date is your note, not a lock. Choose the shortest expiry the service allows.

A Google Desktop OAuth client secret named by `client_secret_file` or fetched by `client_secret_command` in `login.yaml` is the one exception: it is documented by Google as not confidential and is shared between people, so it carries no `owner` or `expires` key. The command route needs no copied file: it names a command (for example `gcloud secrets versions access ...`) that prints the client JSON, and qrtx keeps the output in memory only. Where the file lives, who owns the client and how to rotate it are in [Kaneo behind Google IAP](providers.md#kaneo-behind-google-iap-a-new-pc).

## When something leaks

1. Revoke the key at the service first; a leaked key is only safe once it stops working.
2. Replace it where it lives (`qrtx tracker secret set <name>`, the secret manager version, the CI secret) and update `rotated`.
3. Check the logs of the service for use you do not recognise.
4. If it was committed, rotating is the fix; rewriting history only hides it.

## What qrtx does for you

- Files that name a credential source (`credentials.yaml`, `oidc.yaml`, `login.yaml`) and the tracker outbox are written mode 0600 in a 0700 directory, through one routine.
- A plugin starts with an allowlisted environment, whatever the key source; see [Plugin environment](tracker-protocol.md#plugin-environment).
- qrtx replaces a key it resolved, and the value of a bound `token_env` variable, with `[redacted]` in plugin output and errors. A failing `token_command` shows only the first line of its error, cut to 200 characters.
- A scanner (`gitleaks`) runs in CI over every change. Tests use values that start with `fake-`.

What qrtx cannot do: it does not control your shell history (do not type a key on a command line), nor core dumps (turn them off on a server that holds keys).
