package qrtx

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// expiryWarnWindow is how long before a binding's expires date `tracker check`
// starts to warn.
const expiryWarnWindow = 14 * 24 * time.Hour

// longTokenLife is the longest a minted token should live before check warns.
const longTokenLife = 24 * time.Hour

// CredentialWarnings are the advisory lines of `qrtx tracker check`: a binding
// whose expires date is past or near (D16), and a minted token with more than
// a day of life left (D22). They never fail the check and name no secret. Call
// it after the check ran, so the minted tokens are in the cache.
func CredentialWarnings(now time.Time) []string {
	var out []string
	if p, err := kit.CredentialsPath(); err == nil {
		if binds, err := kit.LoadBindings(p); err == nil {
			hosts := make([]string, 0, len(binds))
			for h := range binds {
				hosts = append(hosts, h)
			}
			sort.Strings(hosts)
			for _, h := range hosts {
				b := binds[h]
				if b.Expires == "" {
					continue
				}
				exp, err := time.Parse(kit.DateLayout, b.Expires)
				if err != nil {
					continue
				}
				// The key works through the whole expires day.
				left := exp.Add(24 * time.Hour).Sub(now)
				owner := ""
				if b.Owner != "" {
					owner = " (owner " + b.Owner + ")"
				}
				switch {
				case left <= 0:
					out = append(out, fmt.Sprintf("the key bound to %s expired on %s%s: rotate it and update expires in credentials.yaml", h, b.Expires, owner))
				case left <= expiryWarnWindow:
					out = append(out, fmt.Sprintf("the key bound to %s expires on %s%s: rotate it soon", h, b.Expires, owner))
				}
			}
		}
	}
	tokenMu.Lock()
	var long []string
	for key, t := range tokenCache {
		if life := t.exp.Sub(now); life > longTokenLife {
			host, _, _ := strings.Cut(key, "\x00")
			long = append(long, fmt.Sprintf("the token minted for %s lives about %d hours (more than %d): prefer a shorter-lived one", host, int(life.Hours()), int(longTokenLife.Hours())))
		}
	}
	tokenMu.Unlock()
	sort.Strings(long)
	return append(out, long...)
}
