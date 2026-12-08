### Added

- **Kaneo behind Google SSO with no key on your machine** (change `kaneo-iap-key-proxy`): `qrtx-kaneo-proxy` checks Google IAP's signed header and adds one shared Kaneo key, and `qrtx tracker setup kaneo … --keyless` binds a host that takes only a gateway identity. Run `qrtx self-update` and `qrtx plugin update` on every machine before editing `credentials.yaml`. See `docs/kaneo-sso.md`.
- **One standard place for credentials** (Rule 8 in `sdd/constitution.md`, `docs/secrets.md`): `token_keychain` binds a key stored in the OS keychain with `qrtx tracker secret set <name>` (hidden prompt or stdin, never a flag), a binding may carry `owner`, `expires` and `rotated`, and `qrtx tracker check` warns before a key expires. CI now runs `gitleaks`.

### Changed

- **Plugins no longer get your whole environment for a `token_command` host.** qrtx runs the command itself and sends only the token, `capabilities` runs no command, and a 401 on a `token_command` value is replayed once with a fresh run. A plugin built before this change fails `capabilities` with an `auth` hint to run `qrtx plugin update`.
- **Credential files are written 0600 in a 0700 directory** through one routine (`credentials.yaml`, `oidc.yaml`, `login.yaml` and the tracker outbox); a failing `token_command` shows only its first stderr line (200 characters); an OIDC helper's arguments are no longer printed; `go list` and `go install` for plugins start with an allowlisted environment; the Planka example uses password authentication.
