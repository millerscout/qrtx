# Security

## Trust model

`qrtx` treats the repository it runs in as trusted, the same way `make` trusts a Makefile:

- `qrtx change run-validate`, `finish-apply` and `archive --run-validate` execute `Validate` lines from change manifests with `bash -lc` in the repository root. Only one plain command that starts with an allowlisted prefix runs: a line with `;`, `&&`, `|`, a redirect or a command substitution outside single quotes is refused (see [docs/config.md](docs/config.md)), unless `QRTX_RUN_VALIDATE=1` is set. The allowlist limits accidents; it is not a sandbox. `go test` and `go run` execute repository code.
- `change archive --quick-check` runs the `quick_check` command from `.sdd.yaml`.

Do not run these commands on a checkout you do not trust, and review manifest `Validate` sections in pull requests from others.

`qrtx` itself makes no network calls beyond this machine. Hosts that embed it may plug in providers that do.

The developer program `scripts/telemetrybench`, which is not part of the `qrtx` binary, starts Claude Code, and so uses the network and your usage, only when `QRTX_TELEMETRY_BENCH=1` is set. Its `run` command executes a task's check, which can run code Claude wrote, on your machine without a sandbox.

After `qrtx telemetry enable`, a receiver listens on loopback only and writes allowlisted telemetry fields to files readable by the owner (see [docs/telemetry.md](docs/telemetry.md)). Any local program can post records to it, so treat the report as local measurement, not as an audit log.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's "Report a vulnerability" (Security → Advisories) on this repository, rather than in a public issue.
