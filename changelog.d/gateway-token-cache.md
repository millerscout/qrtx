### Added

- **Cached gateway token** (change `gateway-token-cache`): add `cache: keychain` to a `gateway:` block in `oidc.yaml` and qrtx keeps the helper's token in the OS keychain until it expires, so the next command does not run the helper. Off by default. Update every qrtx on the machine before adding the key, because an older one refuses it. See `docs/providers.md`.
