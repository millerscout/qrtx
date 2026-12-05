package kit

import "testing"

func TestScopePlaceHost(t *testing.T) {
	for raw, want := range map[string]string{
		"http://LocalHost:3000":      "localhost:3000",
		"https://Kaneo.Test:443":     "kaneo.test",
		"http://kaneo.test:80/x":     "kaneo.test",
		"https://kaneo.test:80":      "kaneo.test:80",
		"https://GHE.Test/api/v3":    "ghe.test",
		"https://x.atlassian.net":    "x.atlassian.net",
		"https://[::1]:443":          "[::1]",
		"not a url":                  "",
		"":                           "",
		"https://api.github.com:443": "api.github.com",
	} {
		if got := PlaceHost(raw); got != want {
			t.Errorf("PlaceHost(%q) = %q, want %q", raw, got, want)
		}
	}
}
