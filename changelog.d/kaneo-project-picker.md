### Added

- **Pick the Kaneo project from a list** (change `kaneo-project-picker`): `qrtx tracker setup kaneo --url <url>` without `--project`, on a terminal, now lists the projects your key can see as `workspace / project`. Type part of a name to filter, then a number to pick it. It works for a key, `--oidc-helper`, `--login-issuer` (after `qrtx tracker login`) and `--keyless`, and writes nothing until you pick. If the list cannot be fetched, setup says why and asks for the id as before. Run `qrtx plugin update` to get the `list_places` op in `qrtx-tracker-kaneo`.
