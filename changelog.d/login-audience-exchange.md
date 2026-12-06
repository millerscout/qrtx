### Added

- **Token exchange for a login host** (change `login-audience-exchange`): a `login.yaml` host can carry `exchange: {audience: A}` (or `qrtx tracker setup … --login-exchange-audience A [--login-exchange-resource R]`) so core trades the fresh ID token for a token of audience `A` through RFC 8693 and hands that token to the plugin (as the bearer, or with `as: gateway`). A failed exchange keeps the login usable. Update core on a machine before writing `exchange` there: an older core refuses a `login.yaml` that holds the key.
