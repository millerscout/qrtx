# Local Kaneo for qrtx

Runs [Kaneo](https://kaneo.app) 2.50.0 on `http://localhost:5173` so qrtx can keep a repo's backlog in a Kaneo project, through the `qrtx-tracker-kaneo` plugin. The port is bound to `127.0.0.1`, so only this machine can reach it. Kaneo is MIT licensed.

## 1. Start it

```bash
cd examples/kaneo
cp .env.example .env
```

In `.env`, set `AUTH_SECRET` and `POSTGRES_PASSWORD`, each to its own output of `openssl rand -hex 32`, and keep them: changing them later breaks sign-in or the database connection. `.env` is git-ignored; never commit it.

```bash
docker compose up -d
```

Open `http://localhost:5173` and create the first account. It becomes the instance admin. Further sign-ups are disabled.

Port 5173 is also Vite's default. To use another, change the published port in `docker-compose.yml` (for example `127.0.0.1:5280:5173`) and `KANEO_CLIENT_URL` in `.env` together.

## 2. Create the projects

1. Create a workspace, for example "Acme".
2. In it, create one project per repo. Keep the default columns:

   | Kaneo status | qrtx category |
   |---|---|
   | Backlog tab (`planned`) | backlog (where `qrtx tracker add` puts tasks) |
   | To Do | unstarted |
   | In Progress, In Review | started (`qrtx tracker start` uses In Progress; with `tracker.review_status: In Review`, finishing apply moves the card to In Review) |
   | Done (final) | completed (`qrtx tracker land` after the merge, or `qrtx tracker close`) |
   | Archived | canceled (`qrtx tracker close --canceled`) |

   If Kaneo added sample tasks to a new project, archive them first (move each to Archived, or run `qrtx tracker close <ref> --canceled`) rather than deleting them: archiving can be undone, and `qrtx tracker list` hides archived tasks. Otherwise qrtx lists every active task in the project.

   Copying issues from another tracker needs a `to-do` column and exactly one final column. To use other columns, add `tracker.config.columns` after setup (see `docs/providers.md`).

## 3. Create an API key

Sign in as an owner or admin of the workspace, then open Settings → Account → API keys. Choose the expiry deliberately: qrtx stops working when the key expires. Kaneo shows the key once. Store it in your shell profile, not in the repo:

```bash
export KANEO_API_KEY=...
```

The first write to a project creates a text custom field named `qrtx`, which only an owner or admin may do. It holds qrtx's links for each task and shows as a chip on the task. Do not edit or delete it.

## 4. Connect a repo

The project id is in the project's URL: `…/workspace/<workspace id>/project/<project id>/board`.

```bash
qrtx tracker setup kaneo --url http://localhost:5173 --project <project id> --token-env KANEO_API_KEY --yes
```

This writes the `tracker:` block to `.sdd.yaml` and binds `localhost:5173` to that project in your user-level `credentials.yaml`, then runs a read-only check. `qrtx tracker check --allow-writes` creates, moves and archives one test task.

A repo that already has issues in another tracker is asked whether to copy them; add `--migrate copy --migrate-scope all` to copy without a prompt. Kaneo allows 100 requests a minute per key, so a large copy pauses and continues. If it stops, run the same command again. Comments and attachments are not copied.

## 5. Sign in with OIDC instead of a key (optional)

The local Kaneo above uses an API key. For a shared Kaneo, qrtx can sign in with OIDC so no long-lived key sits on your machine. The addresses, project id and audience below are placeholders; use your own.

- **Behind a gateway** (works with a stock Kaneo): an OIDC-aware proxy sits in front of Kaneo. Keep the key in `token_command` in `credentials.yaml` and bind the proxy identity under `gateway:` in `oidc.yaml`. A stock Kaneo accepts only its own key, so this is the route to use today.
- **Bearer** (for a Kaneo that accepts a verified OIDC token): bind the host in `oidc.yaml` with a `helper` and leave it out of `credentials.yaml`:

  ```bash
  qrtx tracker setup kaneo --url https://kaneo.example.com --project <project id> --oidc-helper gcloud-id-token --audience <audience>
  ```

  If your Kaneo refuses the token, the error names the host and the `oidc.yaml` binding. Remove the binding to go back to the key.
- **Bearer, signed in** (same Kaneo requirement): instead of a helper, sign in once with `qrtx tracker login`. Bind the host in `login.yaml` with the placeholders below, then run `qrtx tracker login kaneo.example.com`:

  ```bash
  qrtx tracker setup kaneo --url https://kaneo.example.com --project <project id> --login-issuer https://idp.example.com --login-client-id qrtx-cli --login-scope offline_access
  ```

  That writes this `login.yaml` entry (`as: bearer` is the default and is normally omitted):

  ```yaml
  hosts:
    kaneo.example.com:
      issuer: https://idp.example.com
      client_id: qrtx-cli
      login_scopes: [offline_access]
      as: bearer
      scopes: ["<project id>"]
  ```

  Stock Kaneo does not accept a token yet, so use the gateway route above until it does. What a Kaneo must accept is listed under "What Kaneo must accept" in [docs/providers.md](../../docs/providers.md#kaneo).

[docs/providers.md](../../docs/providers.md#kaneo) has the full `oidc.yaml` and `credentials.yaml` blocks.

## Stop or reset

```bash
docker compose down          # stop, keep data
docker compose down -v       # stop and delete all projects
```
