### Added

- **Login token as a gateway identity** (change `login-gateway`): a `login.yaml` host can set `as: gateway` (or `qrtx tracker setup … --login-as gateway`) so the signed-in token goes in `Proxy-Authorization` while the plugin keeps its own tracker key. Run `qrtx tracker login <host>` after binding.

### Fixed

- **Gateway-only credentials refresh on a 401** (change `login-gateway`): a request refused with 401 while the credential carried only a gateway identity (including an `oidc.yaml` `gateway:` without a bearer) now makes core refresh and replay once. Run `qrtx plugin update` to pick up the kit side.
