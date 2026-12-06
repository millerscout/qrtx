### Changed

- **Snippet compression for `code_hits` closed** (change `code-hits-compression`): `propose-context` prints each hit as path, line and source with no snippet (`code_hits` is 62 of 959 bytes of its JSON), so there is nothing to compress and a new snippet could only add tokens. No behaviour changes. The reasoning and the condition that reopens it are in `docs/embedding.md` and the archived plan `sdd/changes/archive/2026-12-06-code-hits-compression`.
