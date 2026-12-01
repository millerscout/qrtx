# Phase local Kaneo, real check and docs

- [x] 3.1 Add `examples/kaneo/`: `docker-compose.yml` (pinned images, `127.0.0.1:5173:5173`, `env_file: .env`, `pg_isready` healthcheck, named volume, `DISABLE_GUEST_ACCESS=true`, `DISABLE_REGISTRATION=true`), `.env.example` with empty `AUTH_SECRET` and `POSTGRES_PASSWORD`, `.gitignore`, and `README.md` (secrets, start, first account, workspace, a project per repo, project id from the URL, API key of an owner or admin and its expiry, default columns before a copy, leave the `qrtx` field alone, changing the port). verify: `docker compose … config` with and without `.env`; on a fresh volume the first account can still be created with registration disabled, else drop that setting. covers S15
{: id="phase-03-task-1"}
- [x] 3.2 Add `TestRealKaneo`: skip without the three variables; otherwise temp credentials, a long `QRTX_TRACKER_DEADLINE`, `kittest.Run`, paging with an exported test page size of 2, and archive what it made. verify: `go test ./providers/kaneo/ -run TestRealKaneo -v`. covers S16
{: id="phase-03-task-2"}
- [x] 3.3 Add the Kaneo row, setup line and section to `docs/providers.md` (config, status mapping, custom field and its chip, what `updated_at` means, rate limit and timeout, tested version) and a CHANGELOG entry. verify: `go test ./... -count=1`. covers S17
{: id="phase-03-task-3"}
