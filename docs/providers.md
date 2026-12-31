# Tracker providers

qrtx keeps the project backlog in an issue tracker (see [tracker-protocol.md](tracker-protocol.md)). With no configuration it uses the built-in `file` backend, `sdd/issues.jsonl`. To use a hosted tracker, install its plugin and run `qrtx tracker setup`.

**Recommended board: Kaneo.** It is the one provider where qrtx moves a card through the whole life of a change (To Do, In Progress, In Review, Done; see [the board flow](#board-flow-to-do--in-progress--in-review--done)), and `examples/kaneo/` runs it locally with Docker Compose. The `file` backend stays the default because it needs no server, URL, project or API key; `qrtx init` never picks a hosted tracker for you.

| Provider | Install | Status |
|---|---|---|
| `file` | built into `qrtx` | first-party |
| `github` | `go install github.com/millerscout/qrtx/src/qrtx-tracker-github@latest` | first-party |
| `jira` | `go install github.com/millerscout/qrtx/src/qrtx-tracker-jira@latest` | first-party (Jira Cloud) |
| `planka` | `go install github.com/millerscout/qrtx/src/qrtx-tracker-planka@latest` | first-party (Planka v2, tested on 2.3.1) |
| `kaneo` | `go install github.com/millerscout/qrtx/src/qrtx-tracker-kaneo@latest` | first-party (Kaneo, tested on 2.50.0) |
| GitLab, Linear, Azure DevOps | planned (`tracker-providers-more`) | — |
| anything else | any `qrtx-tracker-<name>` qrtx [can find](#where-plugins-are-found) that passes `qrtx tracker check --allow-writes` | community |

## One-step setup

```bash
qrtx init                                   # skills, constitution, merge driver
qrtx init --tracker github --repo acme/shop --token-command "gh auth token" --yes
```

`qrtx init` is safe to re-run: steps that are already done print `unchanged`, and a skill you edited locally is reported as `skipped`. `qrtx tracker setup <backend>` does only the tracker part:

```bash
qrtx tracker setup github --repo acme/shop --token-command "gh auth token"
qrtx tracker setup jira --url https://acme.atlassian.net --project SHOP \
  --email-env JIRA_EMAIL --token-env JIRA_API_TOKEN
qrtx tracker setup planka --url http://localhost:3000 --board 1357158568008091264 \
  --token-env PLANKA_API_KEY
qrtx tracker setup kaneo --url http://localhost:5173 --project <project id> \
  --token-env KANEO_API_KEY
```

For Kaneo, leave out `--project` on a terminal and setup lists the projects the key can see as `workspace / project` lines: type part of a name to filter, then a number to pick. It works with every way of binding the host (key, `--oidc-helper`, `--login-issuer` once you have run `qrtx tracker login`, `--keyless` with a gateway), and it writes nothing until you pick. If the list cannot be fetched (the key is refused, the server is down, the plugin is older and needs `qrtx plugin update`, or the key sees no project), setup says why and asks for the id.

For Planka, leave out `--board` on a terminal and setup lists the boards the key can see as `project / board` lines, with the key's role on each (`editor`, `viewer` or `no membership`; qrtx can only write cards on a board where the key's user is an editor). Type part of a name to filter, then a number to pick. It needs an API key (`--token-env`, `--token-command` or the keychain): `--oidc-helper` and `--login-issuer` are not usable with the Planka plugin yet, so with them setup says so and asks for the id. As with Kaneo, nothing is written until you pick, and a list that cannot be fetched falls back to asking for the id.

Setup runs these steps in order:
1. It writes the `tracker:` block into `.sdd.yaml`, keeping your other keys and comments.
2. It shows the credentials binding it wants to add, and asks before writing it (`--yes` skips the question).
3. It checks that the plugin can be found (see [Where plugins are found](#where-plugins-are-found)), or prints the `go install` line.
4. It runs a read-only `qrtx tracker check`.

Without a terminal (agents, CI), a missing value is an error that names the flag; setup never guesses.

### Arrow keys

On a terminal that can move the cursor, setup asks with lists and text fields instead of typed lines: up and down move, Enter accepts, left goes back to the previous question (in a text field, only when it is empty) and Esc or Ctrl-C cancels, leaving everything as it was. `qrtx tracker setup` with no backend opens the backend list; when the repository's backend is one the list does not offer, a highlighted "keep current" row changes nothing. The project and board lists filter as you type, Backspace widens them again, and the last row, "type the id by hand", asks for the id. A migration highlights `keep` (and open only), and a credential binding highlights No; it shows references only (variable, command and keychain names), and is asked before anything is written. A flag that answers a question skips it. With `QRTX_PLAIN=1`, `TERM=dumb`, a pipe or on Windows, setup uses the line prompts described above, and no backend is an error.

## Switching backends

`qrtx tracker setup <backend>` (and `qrtx init --tracker <backend>`) checks whether the backend, or the place within it (another GitHub repository, Jira project, Planka board or Kaneo project), changes while the current one still holds issues or queued writes. If so, it prints what it found and asks:

```
12 issues (8 open) and 0 queued writes in file
Move the issues (copy, keep or none)? copy
Copy open only (8) or all (12)? [open]
```

| Choice | What happens |
|---|---|
| `copy` | Each selected issue is created in the new backend, with its title, description, labels, priority, plan links and status category (where the backend has one: GitHub has no backlog). Links between copied issues follow them; links to issues not copied are dropped and listed. This worktree's plans get the new refs, and old refs such as `file:sdd-abc` resolve to the new issue in `get`, `start`, `close`, `link`, `priority`, archive and sync claims. |
| `keep` | Nothing is copied. The old block is saved in `tracker.previous`, so `github:15` and queued writes for GitHub keep working while new issues go to the new backend. |
| `none` | Nothing is copied, and the issues left behind are listed. The old block is saved in `tracker.previous` with `mode: none`, so refs to it fail with a message instead of a confusing plugin error. |

Without a terminal, setup refuses before writing anything unless you pass `--migrate copy|keep|none` (and, for copy, `--migrate-scope open|all`; open is the default). If the current backend can't be read (server down, repo gone, plugin missing), only `keep` and `none` are offered; with nothing local pointing at it, setup just warns. If it refuses its credentials, fix the binding or choose `keep`/`none`.

**Copy details:**
- **Resumable:** a copy records its progress in `sdd/tracker-moves.jsonl`, committed and marked `merge=union` in `.gitattributes`. Records are only ever appended. If a copy is interrupted, run the same setup again: it offers to resume and skips what was already copied. The issue that was in flight is re-sent with its `migrate:<old ref>` client ref, so the plugin finds it instead of making a second one; plugins must keep `tracker check`'s idempotent-create guarantee for this. Declining the resume abandons that copy.
- **Order of steps:** the new `tracker:` block is written only after the copy finishes. A copy also refuses while any worktree has queued writes for the old backend (see `qrtx tracker outbox`), and when you decline the new backend's credentials binding.
- **One place at a time:** run a migration from one clone only. Two clones copying the same backlog at the same time create duplicates.
- **Upgrade first:** upgrade qrtx in every clone before switching.

Setup keeps `comments` and `timeout` from the block while the backend stays the same, `status_map` only while the place stays the same too, and `mirror` always.

### Moves within one backend

Each plugin names the place its config points at (its *scope*, such as `owner/repo`). Pointing a repo at another place is a switch like any other, with the same questions and flags. Editing only a setting that keeps the place, such as `timeout` or a Planka `lists` name, asks nothing.

A ref can name a place: `github@owner/repo:15`. A ref without one, `github:15`, always means the current place.

| Choice | What happens to refs |
|---|---|
| `copy` | This worktree's plans get the new, unscoped refs of the copies; refs to issues not copied are scoped to the old place. `github@old/repo:15` resolves to the copy. |
| `keep` | This worktree's plans are rewritten to `github@old/repo:15`, which keeps reading and writing the old place, as do writes queued before the move. |
| `none` | Plans are rewritten the same way, and a ref to the old place fails with the "left behind" message. |

- **Other worktrees** are not rewritten: after a move, their `github:15` means issue 15 of the *new* place. Merge the rewritten plans, or edit their refs, before using them.
- **Parents, links and phase subtasks** stay within one place.
- **When the new place cannot be read:** the released plugins check credentials before they answer anything, and setup binds a new repository's credentials only after asking. So a changed config whose place cannot be read is treated as a move: setup says why and asks. If, once bound, it proves to be the same place, nothing moves.
- **When the old place cannot be read** (a missing token, say) while active plans or queued writes refer to the backend's issues, setup refuses the move with every choice, `none` included, before asking or writing: those refs would otherwise mean the new place. There is no flag to override it. Either:
  - make the plugin readable again, then rerun setup. Reading the place needs the plugin, a credentials binding that lists the old repository or project, and a token source that gives a value; the released plugins do not contact the service for it, so this works when the old repository is deleted or your access to it is revoked, even with a token that no longer works. A repository that this version of setup has run in also has the place recorded in `tracker.applied`, and is not stopped while that matches the block;
  - or remove the backend's refs from every active plan's `issues:` (scoped ones count too) and drop its queued writes (`qrtx tracker outbox --drop <seq>`), then rerun setup. With nothing referring to it, the move is allowed.
- **One token per host:** a kept old place on the same host is read with the binding setup wrote last, so that token must reach both places.

### Hand-edited tracker blocks

Setup records the place it applied as `tracker.applied`. Only setup writes it; do not edit it. If the `tracker:` block is then changed by hand to another place, committed or not, every tracker write (`add`, `close`, `link`, `priority`, `label`, `relink`, `parent`, `start`, archive's tracker step and the daemon's queued writes) is refused, naming both places; queued writes stay queued, and a mirror run only warns. Reads keep working. Run `qrtx tracker setup <backend> …` with the settings you want: it treats the applied place as the one you are moving from and asks copy, keep or none.

- A repository set up by an earlier qrtx has no `tracker.applied` and is not checked until its next setup.
- A plugin that names no scope is checked for a change of backend only.
- A move made with an earlier qrtx records only the place it left, so hand edits after it are not detected until this version runs setup again.

### Going back to an earlier qrtx

An earlier version ignores scopes. Before downgrading, send or drop the queued writes (`qrtx tracker outbox` shows it empty), or it would send a kept place's writes to the current one, and remove or rewrite refs such as `github@owner/repo:15`, which it reads as bare ids.

Issue refs in plans must name their backend (`github:15`, not `15`): `qrtx change verify` rejects a bare ref, because it would silently change meaning after a switch.

`qrtx tracker setup file` selects the built-in backend, and any other plugin takes its config as `--config key=value` (repeatable; values stay strings unless they are `true`, `false` or a plain number). Bind its credentials by hand (see [Credentials](#credentials)).

## Where plugins are found

qrtx looks for `qrtx-tracker-<name>` (`.exe` on Windows):
1. in the directory of the running `qrtx`, as started and then with symlinks resolved;
2. in the plugin directory that `qrtx plugin install` fills (see [docs/plugins.md](plugins.md));
3. on `PATH`.

So a plugin installed next to `qrtx` (`go install` puts both in the same directory) is found even when `PATH` lacks that directory, as in a sync daemon started from a desktop app. When the plugin is missing, the error names every place searched and the command that installs it: `qrtx plugin install <name>` for a first-party plugin.

qrtx does not change `PATH` for the plugin. Programs the plugin itself runs, such as `gh` in a `token_command`, must still be on the `PATH` of the process that starts qrtx, or be written as full paths.

A program that embeds qrtx under another binary sets the directories with `qrtx.SetPluginDirs`.

## Who you are (assignees)

`qrtx tracker start` checks who holds an issue and assigns you to a free one. For that it needs your id on each backend, from a user-level file, never from `.sdd.yaml` (which is committed):

- `$QRTX_IDENTITY`, else
- `$XDG_CONFIG_HOME/qrtx/identity.yaml` or `~/.config/qrtx/identity.yaml` (`%AppData%\qrtx\identity.yaml` on Windows).

```yaml
github: octocat                  # a GitHub login
kaneo@localhost:5173/<project>: <user id>   # a place of one backend; wins over a plain kaneo: key
```

A key is a backend name, or `backend@scope` with the scope the plugin reports. The environment variable `QRTX_ASSIGNEE_<BACKEND>` (upper case, other characters as `_`) wins over the file. Values are strings: quote an all-digit id. A repeated key or a non-string value fails the command, naming the line.

The value is the backend's stable user id: a GitHub login, a Jira account id, a Planka or Kaneo user id. Without it, `start` works as before and warns only when the issue already has an assignee it cannot compare. A later plugin will learn the id from the backend; this file is the setting until then.

## Credentials

Tokens never go in `.sdd.yaml`. That file is committed, and a repository you clone could point a plugin at its own server, or at another repository on the same host. Instead, each user keeps a credentials file:

- `$QRTX_CREDENTIALS`, else
- `$XDG_CONFIG_HOME/qrtx/credentials.yaml` or `~/.config/qrtx/credentials.yaml` (`%AppData%\qrtx\credentials.yaml` on Windows).

```yaml
hosts:
  api.github.com:       { token_command: "gh auth token", scopes: [acme/shop, acme/web] }
  acme.atlassian.net:   { email_env: JIRA_EMAIL, token_env: JIRA_API_TOKEN, scopes: [SHOP] }
```

The rules:
- **Hosts:** a host is the exact API host, with its port when the URL has one: `api.github.com`, not `github.com`. GitHub Enterprise Server uses `HOST` from `https://HOST/api/v3`. A host with no binding gets an `auth` error, and no request is sent.
- **Scopes:** `scopes` lists the repos (GitHub) or project keys (Jira) the credential may be used for. `*` allows any. A repo or project outside the list gets an `auth` error naming it.
- **Sources:** a binding names where the secret comes from, never the secret itself. `token_env` and `email_env` are environment variables. `token_command` is a command that prints a token. `token_keychain: <name>` names a key in your OS keychain, stored with `qrtx tracker secret set <name>` (hidden prompt or stdin, never a flag). Literal `token`/`password` keys are rejected. A binding may also carry `owner`, `expires` and `rotated` (`YYYY-MM-DD`), and `qrtx tracker check` warns when `expires` is near. The one page for where each kind of credential lives is [docs/secrets.md](secrets.md).
- **Short-lived tokens:** `token_command` runs with `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE` set. An OIDC exchange, a GitHub App installation-token minter or a zero-trust broker can use them to mint a short-lived token scoped to that one repository or project. For OIDC without a static secret on the machine, use an `oidc.yaml` binding (next section). SSH certificates don't apply: GitHub's and Jira's REST APIs don't accept SSH auth.
- **Plugin environment:** a plugin does not inherit qrtx's environment; see [Plugin environment](tracker-protocol.md#plugin-environment). No binding widens it: qrtx runs a `token_command` itself, in its own environment, and sends only the token to the plugin (a `token_keychain` key is read the same way), so a plugin never sees your other variables because of how a key is stored. `capabilities` runs no command. A plugin built before this change still runs the command inside itself and fails `capabilities` with `auth`; run `qrtx plugin update`. Wiki plugins never get the full environment: they start with the same base set plus every `AWS_*`, `GOOGLE_*`, `CLOUDSDK_*` and `AZURE_*` variable, which the S3 and GCS plugins' SDK credential chains read.
- **`env_allow`:** any other variable a plugin needs (a custom proxy name, `KUBECONFIG`, `CLOUDSDK_*` for a tracker plugin) goes in `env_allow` in `oidc.yaml`, which you can create with only that key: `env_allow: [NAME, …]`. A plugin must never print a credential: qrtx replaces a minted token and gateway identity with `[redacted]` in the error messages a plugin returns and, line by line, in its stderr (a line over 1 MiB is withheld). It does not catch the token re-encoded.
- **Token lifetime:** qrtx refuses a minted JWT whose `exp` has passed (an `auth` error naming the host, so a stale helper cache or a skewed clock shows up there) and accepts a token with no readable `exp`. A token with an `exp` more than a minute away is reused in memory for the same host and scope within one qrtx process, so a sync runs the helper once; it is never written to disk, and only a gateway token you opt in with `cache: keychain` (below) goes to the OS keychain. A token with no `exp` is minted again every time, and a plugin's `retry_credential` always mints a fresh one.

### One tracker for every repository (`trackers.yaml`)

A user-level file of rules, beside `credentials.yaml`, points every repository whose origin matches at one tracker, each in a project of its own. Nothing is written into the repository.

- **Path:** `$QRTX_TRACKERS`, else `~/.config/qrtx/trackers.yaml` (`$XDG_CONFIG_HOME/qrtx/` when set). It holds no secrets; a file readable by others draws a warning (not on Windows).
- **Write it:** `qrtx tracker setup kaneo --global --match 'github.com/millerscout/*' --url https://kaneo.example.com --workspace <workspace id>`. Run on a terminal without every flag, it asks for them (pattern defaults to `<host>/<owner>/*` from the origin; the workspace comes from a list that includes empty workspaces). It binds the host's credential sources if none exist and adds the workspace id to each binding's `scopes`, after the usual confirmation.

```yaml
rules:
  - match: github.com/millerscout/*
    backend: kaneo
    config: { url: https://kaneo.example.com, workspace: <workspace id> }
    mirror: phases        # optional; also status_map, review_status, auto_card, comments, timeout
```

- **Match:** the origin remote normalized to `host/owner/name`, compared without case. The host and owner are literal; only the name segment may hold `*`. `*/*/*` is refused.
- **Order:** the first matching rule in file order wins.
- **When it applies:** only when `.sdd.yaml` has no `tracker:` block at all. A repository with its own block, no origin, or a host tracker behaves as before. To opt a repository out, write `tracker: {backend: file}`.
- **The place:** the first tracker command that needs it finds or creates a project named after the repository (`<owner>/<name>` when another repository in the same workspace already holds that name) through the plugin's `ensure_place` op, and keeps the id in `tracker-places.json` beside the rules. A live project of that name is adopted; an archived one stops the command. If the tracker cannot be reached, the command fails and nothing is stored. Run `qrtx tracker check` to see the `place` line: backend, url, project id and the rule.
- **Scope:** a binding whose `scopes` list the workspace id covers every project qrtx resolves in it; no per-project id is added. In `identity.yaml` a plain `kaneo:` key covers every project of the backend.
- **Open file issues:** a matching repository that still has `sdd/issues.jsonl` entries gets a warning naming their count. Keep the file backend with `backend: file`, or run `qrtx tracker setup kaneo` in the repository to copy them.
- **Changing the place:** a stored place is never replaced silently. If the project was deleted or the rule's url or workspace changed, the command fails naming `qrtx tracker setup --global --forget <repository>`, which refuses while writes are queued for the old place (`qrtx tracker outbox`) and lists the plans whose refs name it.
- **Wizard:** `qrtx init` and `qrtx tracker setup` list the rules first (the matching one highlighted), then search the workspace's projects or create one. Picking the matching rule stores the project in the place file and writes no `tracker:` block.
- **Rollback:** remove `trackers.yaml` (or the rule); repositories return to the file backend. Queued writes stay in the outbox until the rule is restored or they are dropped. `tracker-places.json` may be deleted once the outbox is empty. Projects already created stay in the tracker.

### OIDC: sign in with SSO, or federate from CI

An `oidc` binding makes qrtx mint a short-lived token for one host and audience and hand it to the plugin for that one operation, so no long-lived key sits on the machine. It lives in `oidc.yaml` beside `credentials.yaml` (`$QRTX_OIDC`, else the same directory), **not** in `credentials.yaml`: plugins built before this change fail the whole credentials file on a key they do not know, so one `oidc` host there would break every host. (Issue #111 sketched the binding nested under the host in `credentials.yaml`; this is the one departure from it.) Neither file accepts a literal token.

```yaml
env_allow: [CLOUDSDK_CONFIG]          # extra variables plugins may see
hosts:
  kaneo.example.com:
    helper: [gcloud, auth, print-identity-token, --audiences=https://gw.example.com]
    audience: https://gw.example.com  # required; no default
    token: id                         # id | access; required; no default
    expect: { email: me@example.com } # optional: the token's email and/or sub must match
    scopes: [PROJECT_ID]
  ci-tracker.example.com:
    source: github                    # or google-metadata
    audience: https://gw.example.com
    token: id
    scopes: ['*']
```

- **Helper:** `helper` is an argv list, never a shell string. qrtx runs it in its own environment with `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE` set, for at most 60 seconds, and reads the token from stdout. A helper that fails, prints nothing or times out gives an `auth` error that names the helper; queued writes stay in the outbox. `qrtx tracker setup <backend> ... --oidc-helper gcloud-id-token --audience A` writes the binding after asking (`--yes` to skip), leaving `credentials.yaml` untouched.
- **Sources:** `source: github` asks the Actions runtime for an ID token with the binding's audience (the job needs `permissions: id-token: write`); `source: google-metadata` asks the Google metadata server. Core reads the ambient identity; the plugin never sees it, and nothing is written to disk.
- **Checks:** qrtx compares `aud` (and `email` or `sub` when `expect` names them) with the token's claims, without verifying the signature (the service does), and never prints the token. A scope outside `scopes` fails before the helper runs.
- **Refresh:** a token is minted per plugin operation and kept in memory (and, for a gateway block with `cache: keychain`, in the keychain). If the service answers 401, qrtx mints once more and replays the operation once.
- **Gateway:** a `gateway:` block (same fields as above) mints a gateway identity that the kit sends as `Proxy-Authorization: Bearer …`, beside the tracker's own key in `Authorization`; with only `gateway:` set the key still comes from `credentials.yaml`.
- **Keeping the gateway token between commands:** every qrtx process runs the gateway helper again, which can cost half a second or more (`gcloud auth print-identity-token`, for one). Add `cache: keychain` to the `gateway:` block to keep the helper's token in the OS keychain until its `exp`:

  ```yaml
  gateway:
    helper: [gcloud, auth, print-identity-token, --audiences=<audience>]
    audience: <audience>
    token: id
    cache: keychain
  ```

  - Update every qrtx on the machine first, and restart a running sync daemon: an older qrtx refuses an `oidc.yaml` that holds `cache`.
  - It applies only to a `gateway:` block with a `helper`, never to the tracker token or a `source:`. A token with no readable `exp`, or with under a minute left, is not stored. No file is ever written: when the keychain is missing, locked or full, the helper runs as before, without a message (a locked keychain can add 5 seconds).
  - The stored token is not sent after you edit the block, under another scope, or when `HOME`, `USERPROFILE` or a `CLOUDSDK_*`, `GOOGLE_*`, `AWS_*` or `AZURE_*` variable differs. A 401 makes qrtx run the helper again and replay; any auth error deletes the entry.
  - qrtx cannot see other ways a helper picks an account (`gcloud auth login`, `gcloud config set account`, its own config file or variable). The old token is then sent until it expires or is refused; `expect:` pins the identity, or leave `cache` out. A proxy that answers a bad token with a redirect to a sign-in page, not a 401 or 403, deletes nothing.
  - Entries are in keychain service `qrtx-gateway`, one per host and scope (account `<host> <scope>`). One that is never read again stays there after it expires; delete it in your keychain manager.
- **Plugin support:** the plugin must declare `auth_schemes` (`bearer` for a token, `gateway` for a gateway identity). Plugins from before this change cannot serve an `oidc` host; qrtx says to run `qrtx plugin update`. The Kaneo plugin declares `api_key`, `bearer` and `gateway`; the GitHub, Jira and Planka plugins declare `api_key` and `gateway`, because those services accept no OIDC token. They get OIDC through a `gateway:` block (an identity-aware proxy in front), with their own key still in `credentials.yaml`. A plugin that declares `bearer` or `gateway` must report its `host`; one that does not is refused with a message to run `qrtx plugin update`.
- **Kaneo:** the plugin declares `api_key`, `bearer` and `gateway`, so there are two routes. A stock Kaneo accepts only its own API key and does not accept a token yet (it needs an upstream Kaneo change; see "Verified against" below), so today only the first works against it. To give a team Google sign-in with no key on any machine, put `qrtx-kaneo-proxy` in front of Kaneo and bind the host `keyless`: see [Kaneo behind Google SSO](kaneo-sso.md).
  - *Gateway.* Put Kaneo behind an OIDC-aware proxy, keep the key in `token_command` or `token_keychain` (see [secrets.md](secrets.md)) and bind the proxy identity in `oidc.yaml` under `gateway:`. The key goes in `Authorization`, the identity in `Proxy-Authorization`. When the proxy itself adds the key (`qrtx-kaneo-proxy`, [kaneo-sso.md](kaneo-sso.md)), bind the host `keyless: true` in `credentials.yaml` instead and keep no key at all:

    ```yaml
    # oidc.yaml
    hosts:
      kaneo.example.com:
        gateway:
          helper: [gcloud, auth, print-identity-token, --audiences=<audience>]
          audience: <audience>
          token: id
        scopes: ["<project id>"]
    ```

    ```yaml
    # credentials.yaml
    hosts:
      kaneo.example.com: {token_command: "<command that prints the Kaneo key>", scopes: ["<project id>"]}
    ```

  - *Bearer.* For a Kaneo that accepts a verified OIDC token, bind the host with `helper` (or `source`) instead and leave it out of `credentials.yaml`. The minted token is sent as `Authorization: Bearer`, with the same header the key uses. `qrtx tracker setup kaneo --url https://kaneo.example.com --project "<project id>" --oidc-helper gcloud-id-token --audience "<audience>"` writes the binding. A Kaneo that refuses the token fails with an `auth` error naming the host and the `oidc.yaml` binding; qrtx never falls back to the key. Remove the binding (or switch to the gateway route) to go back.
  - *Bearer, signed in.* The same token can come from a login instead of a helper: bind the host in `login.yaml` (see [Login: sign in through your company's SSO](#login-sign-in-through-your-companys-sso-qrtx-tracker-login) below) and leave it out of `credentials.yaml` and `oidc.yaml`. The minted token goes in `Authorization: Bearer`, exactly as with a helper. Again, only for a Kaneo that accepts a verified token:

    ```yaml
    # login.yaml
    hosts:
      kaneo.example.com:
        issuer: https://idp.example.com
        client_id: qrtx-cli
        login_scopes: [offline_access]
        as: bearer                             # the default; written out here for clarity
        scopes: ["<project id>"]
    ```

  - *What Kaneo must accept.* This is the upstream requirement for the bearer routes; qrtx does not implement it, and no released Kaneo is known to meet it. A Kaneo that does must:
    - read a signed OIDC ID token (a JWT) in `Authorization: Bearer`, and tell it apart from an API key sent in the same header;
    - verify the signature against the issuer's published keys, and check `iss`, `aud` and `exp`;
    - map `email` (or `sub`) to exactly one Kaneo user, and record the request as that user (the per-person audit trail);
    - keep `x-api-key` and key bearers working as they do now.

    For the signed-in route, `aud` is the login's `client_id` or its configured `audience`; any other audience depends on `login-audience-exchange`.
  - *Verified against.* Results of the probe in [examples/kaneo/README.md](../examples/kaneo/README.md#verify-a-bearer-route). The wording above ("does not accept a token yet", "no released Kaneo is known to meet it") changes only in a change that adds an `accepted` row carrying a Kaneo version. A row holds placeholders and the outcome only: no real host, token, email or project id.

    | Kaneo version | Date | Route | Outcome |
    |---|---|---|---|
    | 2.50.0 | 2026-12-09 | helper | rejected |

    The first run: the read-only check passed behind a proxy that serves some routes with a shared key, and the same token got 403 on `/api/auth/get-session`, so Kaneo did not map it to a user. The version is the one pinned in that deployment's image, not read from the running service. The write step was not run.
- **GitHub and Jira:** their REST APIs accept neither token, so they stay on `token_env` or `token_command`.
- **Redirects:** a redirect to another scheme, host or port is refused, so credentials never follow one.
- **Plain http:** allowed only for a loopback host (tests).

### Login: sign in through your company's SSO (`qrtx tracker login`)

When your SSO has no helper (Okta, Entra, Keycloak, Auth0, a self-hosted OIDC issuer), `qrtx tracker login <host>` signs you in once through the browser, and qrtx then mints short-lived tokens from that login. It works with any OIDC issuer that publishes discovery (`/.well-known/openid-configuration`).

```yaml
# login.yaml, beside credentials.yaml ($QRTX_LOGIN)
hosts:
  kaneo.example.com:
    issuer: https://idp.example.com        # required; discovery must name this exact issuer
    client_id: qrtx-cli                    # required; a public client registered at the issuer
    login_scopes: [offline_access]         # asked at sign-in, besides openid; most issuers need offline_access to return a refresh token
    # client_secret_env: IDP_CLIENT_SECRET # only for an issuer that insists on a secret; names an environment variable
    # client_secret_file: ~/.config/qrtx/client.json # or a file: an OAuth client JSON or one line; ~, $HOME and %USERPROFILE% expand; not two of the three
    # client_secret_command: gcloud secrets versions access latest --secret=idp-client # or a shell command that prints the client JSON or one line; run at login, refresh and logout, output kept in memory only; name the program by its full path when a hook may lack it on PATH
    # audience: api://tracker              # default: client_id
    # token: id                            # id (default) | access
    # expect: { email: me@example.com }
    scopes: [PROJECT_ID]
```

`qrtx tracker setup kaneo --url https://kaneo.example.com --project "<project id>" --login-issuer https://idp.example.com --login-client-id qrtx-cli --login-scope offline_access` writes the binding after asking (`--yes` to skip), then `qrtx tracker login kaneo.example.com` signs in and `qrtx tracker logout kaneo.example.com` signs out. Both work outside a repository. A host is bound in `login.yaml` **or** `oidc.yaml`, not both: loading fails naming both files. `login.yaml` is a separate file for the same reason `oidc.yaml` is: a core that predates it simply ignores it.

**Login as a gateway identity (`as`).** By default the minted token is the tracker's bearer credential (`Authorization`). When the tracker sits behind an SSO-aware proxy that wants the signed-in identity in `Proxy-Authorization` and the tracker still takes its own API key, set `as: gateway` on the host. The minted token then goes in the credential's `gateway` slot, and the plugin keeps resolving its own key from `credentials.yaml`. `as` is `bearer` (default, omit it) or `gateway`, never both.

Example, Kaneo behind an SSO proxy: bind the key with `qrtx tracker setup kaneo --url https://kaneo.example.com --project "<project id>" --token-env KANEO_KEY`, then run the same command again without `--token-env` and with `--login-issuer https://idp.example.com --login-client-id qrtx-cli --login-scope offline_access --login-as gateway` (setup refuses the two kinds of flag in one call; the second run leaves `credentials.yaml` alone), or write `login.yaml` by hand:

```yaml
hosts:
  kaneo.example.com:
    issuer: https://idp.example.com
    client_id: qrtx-cli
    login_scopes: [offline_access]
    as: gateway                            # the ID token goes in Proxy-Authorization: Bearer; the key stays in Authorization
    scopes: [PROJECT_ID]
```

Then `qrtx tracker login kaneo.example.com` and `qrtx tracker check`. The plugin must declare `gateway` in `auth_schemes`, else the call fails with the `qrtx plugin update` hint before the keychain is read. A 401 cannot say whether the proxy or the tracker refused it, so core refreshes once, replays once, and on a second refusal tells you to sign in again without naming a party. The same replay now applies to an `oidc.yaml` host with only a `gateway:` slot; `qrtx plugin update` brings the kit side. Update core on a machine before using `--login-as gateway` there: an older core refuses a `login.yaml` that holds an `as` key. The token's audience must be the login's `client_id` or `audience`; for Google IAP see [Kaneo behind Google IAP](#kaneo-behind-google-iap-a-new-pc), and for another audience see the token exchange below.

**Another audience by token exchange (`exchange`).** A gateway that wants a token whose `aud` is its own audience, not the login's `client_id`, can be served by an issuer that implements RFC 8693 token exchange. Add an `exchange` block to the host:

```yaml
hosts:
  kaneo.example.com:
    issuer: https://idp.example.com
    client_id: qrtx-cli
    login_scopes: [offline_access]
    as: gateway
    exchange:
      audience: https://gateway.example.com   # required: the aud of the token the gateway gets
      resource: https://gateway.example.com   # optional, sent as the RFC 8693 resource
    scopes: [PROJECT_ID]
```

or `qrtx tracker setup kaneo … --login-issuer … --login-client-id … --login-exchange-audience https://gateway.example.com [--login-exchange-resource R]`. Then `qrtx tracker login kaneo.example.com` signs in and performs the exchange once before storing anything (a failed exchange stores nothing), and `qrtx tracker check` proves it.

Each refresh at the margin is a refresh plus one exchange: core posts the fresh ID token as `subject_token` (type `urn:ietf:params:oauth:token-type:id_token`) with the `audience` to the token endpoint found at login, and uses the answer's `access_token` as the minted token. That token must be a JWT whose `aud` includes the target audience and that has not expired; it is cached in the same keychain entry by its own expiry, and a changed `exchange.audience` never reuses a token minted for the old one. `expect` is checked on the subject ID token, not on the exchanged token, which may not carry `email`. `exchange` cannot be combined with a top-level `audience` or `token: access`, and only `audience` and `resource` are accepted (no `actor_token`, scopes or several audiences).

If the exchange fails (the issuer refuses the audience, does not support RFC 8693, or answers a token that fails the checks), the error says the token exchange for that audience failed, the rotated refresh token stays in the keychain, and the next call works as soon as the binding or the issuer is fixed, with no new `qrtx tracker login`. Only a refusal of the refresh itself means the login was revoked. Logout removes the entry and revokes the refresh token; the exchanged token is not revoked.

Issuer requirements and caveats: the issuer must implement RFC 8693 on its token endpoint and allow this client to exchange an ID token for the audience (Keycloak with token exchange enabled, Okta with a token-exchange policy and Auth0 custom exchange are examples to verify against your own tenant; qrtx was tested against a fake issuer only). Google IAP does not exchange an end-user Google ID token for an IAP audience through RFC 8693, so `exchange` does not make a Google login work for IAP; a Google login works for IAP when the IAP allowlists the login's own client, which needs no exchange (see [Kaneo behind Google IAP](#kaneo-behind-google-iap-a-new-pc)). Update core on a machine before writing `exchange` there: an older core refuses the whole `login.yaml`. To roll back, remove the `exchange` block first, then downgrade.

**What is stored where.** This is the one place qrtx keeps a long-lived credential. The refresh token (and, when it fits, the last short-lived token and its expiry) lives only in the operating system's keychain (macOS Keychain, Windows Credential Manager, the Secret Service on Linux), under the service `qrtx-login` and the host. Only core reads it. It is never in a file, an environment, a plugin request, a log, stderr, stdout or the outbox, and qrtx replaces it, and every token it minted, with `[redacted]` in the errors it prints. A plugin receives only the short-lived token, in the `credential` field of each request except `capabilities`. A plugin that returns that token inside a successful result is outside what qrtx scrubs, as with `oidc` bindings.

**Who opens a browser.** Only `qrtx tracker login` opens a browser or a listener. `check`, `sync`, the daemon, hooks, the outbox drain and plugins never do. When the login is gone (revoked, expired, logged out) they fail with an `auth` error that says to run `qrtx tracker login <host>`, and queued writes stay in the outbox. A refresh the issuer answers with `invalid_grant` deletes the stored entry, so later calls fail at once without contacting the issuer.

**The flow.** Authorization code with PKCE (S256) on a listener bound to `127.0.0.1` on a random port, which takes one callback and closes. qrtx checks `state` and, in the returned ID token, `nonce`, `iss`, `aud` and `exp` before it stores anything. It does not verify the ID token's signature: the token comes straight from the token endpoint over TLS. If no browser can be launched, qrtx prints the authorization URL and keeps waiting (five minutes). Discovery is HTTPS only (plain http only for a loopback issuer), the discovered `issuer` must equal the configured one, and every endpoint must be HTTPS. Every HTTP request is bounded to 15 seconds and every keychain call to 5 seconds; a keychain that does not answer fails the call with the login hint, and the process then skips the keychain for that host instead of piling up hung calls.

**Register this redirect.** Register `http://127.0.0.1` as a loopback redirect for the client; per RFC 8252 section 7.3 the issuer must then accept any port. An issuer that pins the redirect port exactly is not supported.

**Tokens.** The minted token is the ID token by default, checked against `audience` (default `client_id`). `token: access` is accepted only when the issuer returns a JWT access token, because an opaque one cannot be checked against the audience; set `audience` to what that token carries. Refreshing runs under `login.lock` beside `login.yaml`, waiting at most 40 seconds, and re-reads the keychain after taking it, so two processes never present the same rotated-out refresh token. When the token the service refuses is rejected, qrtx drops the cached token (in memory and in the keychain entry, keeping the refresh token), refreshes once and replays once.

**Headless machines.** Login needs a keychain. On a machine without one (headless Linux with no Secret Service session) `login` refuses before it opens anything, says what that OS needs (a Secret Service on Linux, an unlocked login keychain on macOS, Credential Manager on Windows) and points to a `helper` or `source` binding in `oidc.yaml`. Nothing is written to disk as a fallback.

**The account and the URL.** A successful login prints `logged in to <host> as <email>` when the verified ID token carries an `email` claim (ask for the `email` scope in `login_scopes`), and plain `logged in to <host>` otherwise. When no browser can be launched (a remote shell, a container) login prints the whole authorization URL and keeps waiting: open it on any device, sign in, and the redirect comes back to the loopback listener (use a port forward if you opened it on another machine).

**Not verified.** No real issuer or keychain was available to test against; the tests use a loopback fake issuer and a fake keychain. In particular:
- *Google.* Its token endpoint demands a `client_secret` for a desktop client even with PKCE; `client_secret_file`, `client_secret_command` or `client_secret_env` carries it. CI proves the Google flow (the secret on both grants, `access_type=offline` and `prompt=consent` on the sign-in URL, either spelling of `iss`, no refresh token on refresh) against a fake issuer only; nothing runs against real Google, so after a new setup run `qrtx tracker login <host>` and `qrtx tracker check --read-only` once. A Google app in testing mode may expire its refresh tokens after 7 days: sign in again when `invalid_grant` says so.
- *A locked keychain from a daemon.* Whether a locked macOS keychain or a missing Secret Service session makes the call fail, prompt or block is unverified; qrtx bounds the call and fails with the login hint.
- *Issuers that pin the redirect port.* See above.
- The real keychain of each OS is exercised by one round-trip test in the CI `keychain` job (Linux under gnome-keyring, macOS, Windows). The rest of the suite does not run on Windows.

**Rolling back.** Run `qrtx tracker logout <host>` for each logged-in host before you go back to an earlier qrtx: it removes the keychain entry and revokes the token at the issuer when the issuer advertises a revocation endpoint. `login.yaml` is harmless without the code, but refresh tokens left in the keychain are used by nothing. To go back from `client_secret_file` or `client_secret_command` specifically, remove that key from `login.yaml` (an older core refuses the whole file when it meets it), run `qrtx tracker logout <host>`, put the host's helper binding back in `oidc.yaml` by hand and then downgrade.

### Kaneo behind Google IAP (a new PC)

When Google IAP sits in front of Kaneo and allowlists a Google **Desktop** OAuth client (`iap.programmatic_clients` in the deploy manifest), qrtx signs you in with that client and sends the ID token, whose `aud` is the client id, in `Proxy-Authorization`. The proxy adds the Kaneo key itself, so the host is bound `keyless: true` and no key is stored anywhere. There is no helper script and no absolute path: the same two files work on macOS, Linux and Windows. (This replaces a hand-written `oidc.yaml` `helper:` that ran `iap-token.py`; the helper route still works, see the *Gateway* route in the Kaneo notes above, but it keeps its refresh token wherever the script puts it.)

**What you need.** The OAuth client JSON the team shares (a Desktop client, the file Google lets you download), your Kaneo URL and project id. The client secret in that file is not confidential (Google documents a desktop client's secret as non-secret), but keep the file out of any repository and readable by you only.

**One command writes the whole binding.**

```bash
qrtx tracker setup kaneo --url https://kaneo.example.com --project "<project id>" \
  --login-google-iap --oauth-client ~/.config/qrtx/kaneo-iap-client.json --yes
```

It writes `login.yaml` (issuer `https://accounts.google.com`, the client id from the JSON, `client_secret_file` naming the file as `~/...` when it lies under your home directory so the entry works on another PC, `login_scopes: [email]`, `as: gateway`, `audience` the client id) and `keyless: true` for the host in `credentials.yaml`. `--audience <id>` names the audience the token must carry when it is not the client id. The flag refuses `--login-issuer`, `--oidc-helper`, `--token-env`, `--token-command` and `--token-keychain` (it is a whole setup of its own), and it refuses a host that `oidc.yaml` still binds: remove that `oidc.yaml` entry first, in the same sitting, because a host bound in both files is refused. A rerun changes nothing. If the second file cannot be written the first is put back.

```yaml
# login.yaml (written for you)
hosts:
  kaneo.example.com:
    issuer: https://accounts.google.com
    client_id: 123-abc.apps.googleusercontent.com
    client_secret_file: ~/.config/qrtx/kaneo-iap-client.json
    login_scopes: [email]
    audience: 123-abc.apps.googleusercontent.com
    as: gateway
    scopes: ["<project id>"]
```

Then, on every PC:

```bash
qrtx tracker login kaneo.example.com
qrtx tracker check --read-only
```

`login` opens your browser (or prints the URL), asks Google for offline access and consent, and prints `logged in to kaneo.example.com as you@example.com`. `check --read-only` proves the token and Kaneo without creating anything; plain `check` is read-only too, and `--allow-writes` is what creates and cancels a throwaway issue.

**A new PC, per OS.**

- *macOS.* Put the client JSON at `~/.config/qrtx/kaneo-iap-client.json` and `chmod 600` it. Nothing to install: the refresh token goes in the login keychain, under the service `qrtx-login`. If the keychain is locked login says so; unlock it in Keychain Access and run login again.
- *Linux.* Put the file at `~/.config/qrtx/kaneo-iap-client.json` (or under `$XDG_CONFIG_HOME/qrtx`) and `chmod 600` it. Login needs a Secret Service session: GNOME Keyring (the default on GNOME) or KeePassXC with Secret Service integration, unlocked in your desktop login. On a headless machine there is none, and `login` refuses before it opens anything, naming what is missing and the `helper` route in `oidc.yaml`. A headless machine that must log in can run it under `dbus-run-session` with `gnome-keyring-daemon --unlock`, which is how CI does it. Nothing is written to a file as a fallback.
- *Windows.* Put the file at `%APPDATA%\qrtx\kaneo-iap-client.json` (the folder that holds `credentials.yaml`) and pass it to `--oauth-client`: setup writes `~/AppData/Roaming/qrtx/kaneo-iap-client.json`, and `~`, `$HOME` and `%USERPROFILE%` all expand to your user profile. The refresh token goes in Windows Credential Manager. Credential Manager refuses a value over about 2.5 KB, so qrtx then stores the refresh token without the cached ID token and refreshes on the next call, which you will not notice. Run qrtx from your normal interactive session; a service account or SSH session may have no Credential Manager.

**From a secret manager, with no file copied.** When the team keeps the client JSON in a secret manager, let qrtx fetch it instead of copying a file to every PC. With only `gcloud` signed in:

```bash
qrtx tracker setup kaneo --url https://kaneo.example.com --project "<project id>" --login-google-iap \
  --oauth-client-command "gcloud secrets versions access latest --secret=kaneo-iap-client --project=<gcp project>" --yes
qrtx tracker login kaneo.example.com
qrtx tracker check --read-only
```

Setup runs the command once, reads the client id from the JSON it prints, and writes `client_secret_command: "<the command>"` in place of `client_secret_file` (give one of `--oauth-client` and `--oauth-client-command`, not both; setup needs the client JSON, so a command that prints only the secret works in a hand-written `login.yaml` but not in setup). qrtx then runs the command whenever it needs the secret: at `login`, at each token refresh and at `logout`. The output may be the client JSON or one line; it is kept in memory for that call, scrubbed from every message, and never written to `login.yaml`, the keychain, a plugin's environment or the outbox. The command gets your environment plus `QRTX_CRED_HOST`, stops after 30 seconds, and a failure names the host and the command, with the first line of its stderr, never its output. `login.yaml` stores the command, never the secret, so do not paste the secret into it. Hooks and the sync daemon start with the environment of the program that launched them, which may not have `gcloud` on `PATH` (a Homebrew `gcloud` on macOS, for one): when the error says the program was not found, write its full path in the command. An older qrtx refuses a `login.yaml` that holds `client_secret_command`, so update qrtx on every machine before you add it.

**Sharing and rotating the OAuth client secret.** The file is one shared Desktop client, so the owner is whoever owns that OAuth client in the Google Cloud project, and each person who uses the feature keeps their own copy; qrtx adds no `owner` or `expires` key for it (a deliberate exemption from the per-secret notes of [secrets.md](secrets.md), because the secret is not confidential and has no single holder). Share it through your team's secret manager or password vault, not chat or a repository. A copy readable by other users makes qrtx print one warning and still work. To rotate, add a new secret to the OAuth client in Google Cloud, replace the file on every PC (keep the same path), then disable the old secret. People are not asked to sign in again unless Google rejects their old refresh token, which depends on your Google project and which qrtx does not verify; if it does, `qrtx tracker login <host>` signs in again.

**What CI proves, and what it does not.** The Google flow is tested against a fake issuer, and a real keychain round trip runs in CI on Linux, macOS and Windows. Nothing runs against real Google or your IAP: after the first setup on a machine, `qrtx tracker login` and `qrtx tracker check --read-only` are the check.

## GitHub

```yaml
tracker:
  backend: github
  config:
    repo: acme/shop              # required
    api_url: https://api.github.com   # or https://HOST/api/v3 (GitHub Enterprise Server)
    started_label: in progress   # default
    api_version: 2022-11-28      # X-GitHub-Api-Version
```

| GitHub | qrtx category |
|---|---|
| open | unstarted |
| open with `started_label` | started |
| closed, `state_reason: completed` | completed |
| closed, `not_planned` or `duplicate` | canceled |

How each operation works:
- **Started:** moving an issue to `started` adds the label, creating it if the repository doesn't have it.
- **Hidden marker:** `client_ref` and the `sdd` links live in a hidden marker on the last line of the issue body (`<!-- sdd:v1 {…} -->`), which `description` never shows. Issue links (`blocks`, …) and priority live in a second marker line just before it (`<!-- sdd-prec:v1 {…} -->`).
- **Idempotency:** a create first looks at your 100 newest issues for the same `client_ref`, and looks again 3 seconds later before creating. GitHub's issue list shows a new issue only 3–4 seconds after it is created, so a create retried within about 3 seconds of the first can still duplicate. qrtx's own retries come from its outbox on a later command, well outside that window. The issue search API isn't used because it lags even more. `qrtx tracker from-deferred` also skips bullets whose issue already exists, so re-running it weeks later creates no duplicates.
- **Listing:** pull requests are skipped, and listing pages through any number of issues.
- **Retries:** comments and creates are never retried by the plugin. qrtx's outbox retries them, and the `client_ref` check keeps a retried create from duplicating.

## Jira Cloud

```yaml
tracker:
  backend: jira
  config:
    url: https://acme.atlassian.net   # required
    project: SHOP                     # required
    issue_type: Task                  # default
    canceled_resolutions: ["Won't Do", "Won't Fix", Duplicate, Declined, "Cannot Reproduce"]
  status_map:                         # optional: exact target status per category
    started: In Progress
```

| Jira status category | qrtx category |
|---|---|
| new (To Do) | unstarted |
| indeterminate (In Progress) | started |
| done | completed, or canceled when the resolution is in `canceled_resolutions` |

How each operation works:
- **Transitions:** issues move only through the workflow's available transitions. The provider takes the transition reaching the `status_map` status when one is set, otherwise the first whose target is in the right category. When none fits, the error is `invalid_transition`, with the reachable statuses in `allowed`.
- **Cancelling:** `canceled` uses a done transition and sets the first `canceled_resolutions` value when the transition screen has a Resolution field.
- **API version:** the plugin uses REST v3. Descriptions and comments are sent as Atlassian Document Format (paragraphs, line breaks, inline code and links).
- **Idempotency:** a create carries the label `sdd-cref-<client_ref>`, and a create first searches for that label, three times over about 6 seconds, because Jira's search index lags. That label is hidden from `labels`.
- **Assignees:** the issue's assignee is read with its account id and display name and written with `PUT /rest/api/3/issue/<key>/assignee` (`null` unassigns). Your id for `identity.yaml` is your Jira account id, not your name. Tested only against the plugin's API fake so far.
- **sdd links:** the `sdd` links are stored in the issue property `sdd`. Issue links (`blocks`, …) and priority are stored in the issue property `sdd-precedence`.

## Planka

[Planka](https://planka.app) is a self-hosted kanban board. `examples/planka/` runs v2.3.1 locally with Docker Compose; its README covers creating the boards, lists and API key. Planka is free to self-host for internal use under its Fair Use License; hosting it for others, and SSO, need Planka Pro.

```yaml
tracker:
  backend: planka
  config:
    url: http://localhost:3000         # required; http only for localhost
    board: "1357158568008091264"       # required; quote it (19 digits)
    lists:                             # optional; these are the defaults
      backlog: Backlog
      unstarted: To do
      started: Doing
      # completed: Done               # default: the board's only closed list
```

One board holds one repo's issues; its id is the number in the board's URL, and it is also the credential scope:

```yaml
hosts:
  localhost:3000: {token_env: PLANKA_API_KEY, scopes: ["1357158568008091264"]}
```

| Planka list | qrtx category |
|---|---|
| active list named in `lists.backlog` / `lists.started` | backlog / started |
| any other active list (`To do`, `Review`, …) | unstarted |
| closed list (`Done`) | completed |
| the board's Archive or Trash list | canceled (status `Archive` / `Trash`) |

How each operation works:
- **Auth:** an API key, sent as `X-Api-Key`. Only an admin can create one (users screen), and the key's user must be an editor of the board. Password login is never used. A 401 names the key, or a server older than v2.0.3, which has no API keys.
- **Create:** a card goes at the end of the list for its category (Backlog by default), as type `project`. Labels are board labels, created on first use.
- **Transitions:** a card moves to the list for the category; `status_map`'s native name, when set, names the list and wins. Canceled goes to Archive, never Trash, which Planka empties. A missing list is `invalid_transition` listing the board's lists, as is a board with several closed lists and no `lists.completed`.
- **Listing:** the board's active and closed cards come in one call, then the Archive list 50 cards a page. Trashed cards are not listed. Filters run in the plugin; an `assignee` filter matches the name shown for a card's first member.
- **Assignees:** a card's members are its assignees. Setting one removes the other members and adds the user (`POST /api/cards/<id>/card-memberships`, `DELETE …/card-memberships/userId:<id>`). Your id for `identity.yaml` is your Planka user id. These endpoints were written from Planka's API description and the plugin's fake; check them on your server (`qrtx tracker assign`) before relying on them.
- **Idempotency:** a replayed create scans the board's cards, Archive included, for the `sdd:v1` marker with its client ref. Planka reads from Postgres, so one scan is enough. A first create (`fresh`) skips the scan.
- **Priority and links** live in the `sdd-prec` line of the card description, as with GitHub.

## Kaneo

[Kaneo](https://kaneo.app) is a self-hosted, MIT-licensed project board. `examples/kaneo/` runs 2.50.0 locally with Docker Compose; its README covers the first account, the projects and the API key. qrtx is tested against 2.50.0; older versions are not supported.

```yaml
tracker:
  backend: kaneo
  config:
    url: http://localhost:5173         # required; http only for localhost
    project: "<project id>"            # required; from the project's URL
    columns:                           # optional; column slugs, these are the defaults
      unstarted: to-do
      started: [in-progress, in-review]
      # completed: done                # default: the only final column
  timeout: 90                          # written by setup; see Rate limit
```

One project holds one repo's issues; its id is also the credential scope:

```yaml
hosts:
  localhost:5173: {token_env: KANEO_API_KEY, scopes: ["<project id>"]}
```

| Kaneo status | qrtx category |
|---|---|
| `planned` (the Backlog tab) | backlog |
| a final column | completed |
| a column in `columns.started` | started |
| any other column | unstarted |
| `archived` | canceled |

A column keeps its slug when renamed. A rerun of setup for the same url and project keeps `columns`.

### Board flow: To Do → In Progress → In Review → Done

| Step | Who moves the card | Board status |
|---|---|---|
| `qrtx change new <slug>` (`/sdd-propose <slug>`) | `change new` creates the card, links it and starts it; `finish-propose` does the same for a change that has none. `qrtx tracker card <slug>` is the retry and starts a card for a change scaffolded earlier | To Do, then In Progress |
| `/sdd-propose <issue ref>` | `qrtx tracker start <ref> <slug>` | In Progress |
| `finish-apply` passes | `tracker.review_status` | In Review |
| `/sdd-archive` | with `review_status` set, archive keeps the card in In Review; without it, archive completes the card | In Review (or Done) |
| PR merged | `qrtx tracker land` (CI) or `qrtx tracker close <ref>` | Done |

Turn the review stage on in `.sdd.yaml` (a status the board has; `qrtx tracker setup` keeps it):

```yaml
tracker:
  review_status: In Review             # optional; unset keeps "archive completes the card"
  auto_card: true                      # optional; false stops propose from creating cards (default: on for hosted trackers)
```

Which backends carry the whole flow (each is exercised in its provider's `TestFlow`, against that provider's fake API; none of them against a live service except Kaneo):

| Backend | Card, In Progress | `review_status` | Done |
|---|---|---|---|
| Kaneo | a column (To Do, In Progress) | a column name or slug | the done column |
| Planka | a list; set `lists.started` when yours is not "Doing" | a list name | the closed list |
| Jira | a workflow transition | a status the workflow can reach from the issue's current one | the done transition |
| GitHub | open, then the started label | **not supported**: a GitHub issue has no status to hold it, so setting `tracker.review_status` is refused with a message | closed |

A tracker that is down or refuses a call never blocks `change new` or `finish-propose`: the change is made, a warning names the retry (`qrtx tracker card <slug>`), and a move that was queued is sent by the next tracker command.

To move a card by hand, run `qrtx tracker move <ref>... --to <status>`: `--to planned` puts a card back in Planned. `--to` takes any board status by name, or one of `backlog`, `unstarted`, `started`, `completed` and `canceled`; the `file` and `github` backends take only those five words. It does not run the blocker and assignee checks of `start`, and it leaves the assignee, so `tracker next` still skips an assigned card until `qrtx tracker unassign <ref>`. A card with a status change still waiting in the outbox is refused. Later moves in the table above still apply once work on the card resumes.

Rules the moves follow:
- An automatic move never takes a card backwards (`qrtx tracker move` is the exception: it sets what you name). `start` leaves a card that is already in review, and review and `land` leave a card that is further along. The check reads the card when the write is sent, so a write delayed by an outage cannot undo a later one.
- `qrtx tracker check --read-only` writes nothing on any backend, the file backend included (which otherwise runs its writes on a temporary copy); it reports `capabilities`, `list_issues` and a `read-only` line, and it cannot be combined with `--allow-writes`. A plain `qrtx tracker check` on a hosted backend is read-only already: only `--allow-writes` creates and cancels a throwaway issue.
- `qrtx tracker check` reports a `review_status` line. Read-only, it passes only when some issue already holds that status and otherwise says "not verified". With `--allow-writes` it moves a throwaway issue there and cancels it, and fails when the board refuses the status.
- A card that another active change still links stays where it is.
- A board without the review status drops that write with a warning naming `tracker.review_status`; it never waits in `qrtx tracker outbox`.
- Landing after merge: run `qrtx tracker land` on every push to the default branch. With no slug it completes the cards of changes archived in the last 60 days that still sit in the review status, so running it twice, or after a manual `tracker close`, is safe. The sync daemon also closes merged cards by itself while a session is live; [`tracker.auto_land: false`](config.md#closing-cards-after-the-merge-trackerauto_land) turns that off.
- Unset `review_status` and set `auto_card: false` to return to the earlier behaviour.
- Projects that already have the skills installed keep their local copies until they are refreshed; the moves above are made by the CLI, so old skill text still works. Run `qrtx skills refresh` in the project (or `qrtx update`, which runs it) to refresh the wording; a skill you edited is kept.

How each operation works:
- **Auth:** an API key, sent as `Authorization: Bearer`. A 401 or 403 names the key, and a 403 the missing permission. A task of another project is `not_found`.
- **Relations:** `blocks` links are Kaneo `blocks` relations (the blocked task shows "blocked by") and `relates` links are `related` relations, both within the project. Relations drawn in Kaneo are read back, so a blocking one stops `qrtx tracker start`. `duplicates` has no Kaneo relation and stays in the `qrtx` field; `subtask` relations hold parents (below), not links. Adding `A blocks B` while `B blocks A` exists is refused. Run `qrtx tracker relink` once to turn links an older plugin stored in the field into relations, after everyone who uses the board has upgraded: an older plugin does not see relations.
- **Parents:** a parent is a `subtask` relation whose source is the parent, shown under Subtasks, and one drawn in Kaneo is read back. When a task has several, the oldest is reported. Setting or clearing a parent through qrtx removes the task's other `subtask` relations as a child. With `tracker.mirror: phases`, each phase of a change appears under the change's task (see [tracker-protocol.md](tracker-protocol.md#phase-subtasks)).
- **The `qrtx` field:** the `client_ref`, `sdd` links and `duplicates` links live in a text custom field named `qrtx`, because Kaneo's editor drops hidden comments from descriptions. The first write to a project creates the field, which needs an owner or admin. It shows as a chip on each task; do not edit it. qrtx never overwrites a value it cannot read: clear the field to let qrtx rewrite it. Deleting the field loses those links.
- **Create:** a task is created directly in the status for its category (`planned` by default), with its `qrtx` value in the same request.
- **Transitions:** the status changes to the one for the category; `status_map`'s native name, when set, names a column slug or name, `planned` or `archived`, and wins. A missing column, a configured column of the wrong kind, or several final columns with no `columns.completed` is `invalid_transition`.
- **Priority** is Kaneo's own field: 1 urgent, 2 high, 3 medium, 4 low.
- **Labels** are task labels. A label new to the workspace is also added to its label list (matched ignoring case; existing labels are never changed).
- **Editor spaces:** trailing spaces at line ends, which Kaneo's editor adds, are ignored.
- **Listing:** 100 tasks a page, newest first, planned and archived included. An `assignee` filter matches the assignee's name.
- **Assignees:** a task's assignee is read (id and name) and written with Kaneo's assignee endpoint, one user at a time; clearing sends `null`. Your id for `identity.yaml` is the `id` that Kaneo's `GET /api/user/me` returns for your API key's user, which the workspace member list also shows.
- **`updated_at`:** Kaneo returns no modification time when reading tasks, so this is the creation second with a fraction derived from the task's content. It changes when the task changes; it is not a time of change.
- **Idempotency:** a replayed create looks for its client ref in the project's `qrtx` values, adds any missing label and parent, and returns that task.
- **Rate limit:** Kaneo allows 100 requests a minute per API key. The plugin waits and resends when the wait fits the timeout, which is why setup writes `timeout: 90`. Comments are never resent by the plugin; the outbox retries them.
- **Comments** over 10,000 characters are cut, with a note.

## Turning title tags into labels

`qrtx tracker retag` is for a backlog whose titles start with bracketed tags, such as `AB-11 [web][ops] Rotate the keys`. Tags are the run of `[...]` groups at the start of a title, or right after a leading key like `AB-11`; brackets elsewhere, blank groups and Markdown links are left alone.

- `qrtx tracker retag` is a preview: for each issue it prints the old title, the new one and the labels to add, and sends no change of its own.
- `qrtx tracker retag --yes` adds the labels, reads the issue again, and only then removes the tags from the title (`AB-11 Rotate the keys`). A repeated tag gives one label, whatever its case. It covers issues in every status.
- An issue it cannot finish keeps its title and is named; the command then exits non-zero. Run it again: finished issues are not written again.
- **Undo:** before each title change the old and new titles are appended to a record file in the tracker state directory (`<git common dir>/sdd/`, or `.sdd/` outside git); the run prints its path. Restore one with `qrtx tracker title <ref> '<old title>'`, using the ref as recorded: it names the place the issue is in, so it still reaches that issue after a move within the backend. Added labels stay; remove them with `qrtx tracker label remove`.
- Preview, back up the board, then apply, and do not edit it during the run. Under a rate limit a few hundred issues take many minutes. Sync reports renamed issues it polls as changed.
- Whatever writes your titles should pass tags as `--label` from then on. An add with a known `--client-ref` does not rename the existing issue.
- **Planka:** the plugin does not report unnamed labels and removes them on any label write, as `tracker label add` does. Check a Planka board for them first.

`qrtx tracker title <ref> <title>` renames one issue. `tracker list` and `tracker get` show labels.

`qrtx tracker next [--count <n>] [--json] [--session <id>]` prints the open issue to work on next: not started, not blocked, not assigned and not claimed by another live `sync` session of this project; priority 1 first, no priority last, backend order among equals. It adds no write of its own, and the claim is still the gate: take the issue with `qrtx sync claim <ref>`. Where nothing is ready it prints nothing, says `no ready task` on stderr and exits 0; a tracker that cannot be read exits non-zero.

## Writing a provider

See "Writing a provider with the kit" in [tracker-protocol.md](tracker-protocol.md). Run `qrtx tracker check --backend <name> --allow-writes` against a scratch project before publishing. Against a plugin it waits 10 seconds before retrying the create, as a real retry would (`QRTX_CHECK_RETRY_DELAY` changes the wait).

Already run against real services: GitHub (2026-11-26), a local Kaneo 2.50.0 (2026-11-30). Jira Cloud is tested only against the API fake so far.
