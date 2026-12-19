# Local Planka for qrtx

Runs [Planka](https://planka.app) v2.3.1 on `http://localhost:3000` so qrtx can keep a repo's backlog on a Planka board, through the `qrtx-tracker-planka` plugin. The port is bound to `127.0.0.1`, so only this machine can reach it.

Planka is free to self-host for internal use under its Fair Use License. Hosting it for people outside your organisation, and SSO, need Planka Pro.

## 1. Start it

```bash
cd examples/planka
cp .env.example .env
```

In `.env`, set `SECRET_KEY` to the output of `openssl rand -hex 64`, choose `POSTGRES_PASSWORD` (for example `openssl rand -hex 24`) and `DEFAULT_ADMIN_PASSWORD`. `.env` is git-ignored; never commit it. A database volume created by an earlier version of this example kept trust authentication; run `docker compose down -v` first (it deletes the data) or set the password with `ALTER USER`.

```bash
docker compose up -d
```

Open `http://localhost:3000` and sign in as the admin from `.env`.

## 2. Create the boards

1. Create a project, for example "LeadHype".
2. In it, create one board per repo (for example "database-sales-system" and "infrastructure"). Create them as the user whose API key qrtx will use, so that user is a board editor: Planka refuses card changes from anyone else.
3. On each board, add four lists:

   | List | Type | qrtx category |
   |---|---|---|
   | Backlog | active | backlog (where `qrtx tracker add` puts cards) |
   | To do | active | unstarted |
   | Doing | active | started (`qrtx tracker start`) |
   | Done | closed | completed (`qrtx tracker close`) |

   Every board already has an Archive list (canceled: `qrtx tracker close --canceled`) and a Trash list. Other active lists count as unstarted. To use other names, set `tracker.config.lists` (see `docs/providers.md`).

## 3. Create an API key

As the admin, open the users screen, pick the user, and create an API key. Copy it once; Planka shows it only then. Store it in your shell profile, not in the repo:

```bash
export PLANKA_API_KEY=...
```

## 4. Connect a repo

Leave out `--board` and qrtx lists the boards your key can see, as `project / board` lines with your role on each. Type part of a name to narrow the list, then its number to pick it. The list needs an API key and a terminal; scripts pass `--board <id>` instead. The id is also the number in the board's URL (`http://localhost:3000/boards/<id>`). Quote it if you write `.sdd.yaml` by hand: ids are 19 digits.

```bash
qrtx tracker setup planka --url http://localhost:3000 --board <id> --token-env PLANKA_API_KEY --yes
```

This writes the `tracker:` block to `.sdd.yaml` and binds `localhost:3000` to that board in your user-level `credentials.yaml`, then runs a read-only check. `qrtx tracker check --allow-writes` creates, moves and archives one test card.

## Stop or reset

```bash
docker compose down          # stop, keep data
docker compose down -v       # stop and delete all boards
```
