package kit

import (
	"net/url"
	"strings"
)

// PlaceHost is the host a provider names in its scope: the URL's host,
// lowercased, with its port only when it is not the scheme's default (80 for
// http, 443 for https). It returns "" for a value that is not a URL with a
// host.
func PlaceHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	switch port := u.Port(); {
	case port == "":
		return strings.TrimSuffix(host, ":")
	case port == "80" && strings.EqualFold(u.Scheme, "http"), port == "443" && strings.EqualFold(u.Scheme, "https"):
		return strings.TrimSuffix(host, ":"+port)
	}
	return host
}
