### Changed

- **First bearer-probe result recorded** (change `kaneo-verify-run1`): Kaneo 2.50.0 behind an identity proxy is `rejected` for an IdP token, so the docs still say Kaneo does not accept one. The Kaneo runbook now has a control step (send the token to `/api/auth/get-session`) so a proxy-served pass is not read as `accepted`.
