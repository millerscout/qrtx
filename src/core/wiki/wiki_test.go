package wiki

import "testing"

func TestMediaTypeAnimated(t *testing.T) {
	for path, want := range map[string]string{
		"generated/a.gif":  "image/gif",
		"generated/a.apng": "image/apng",
		"generated/a.webp": "image/webp",
		"generated/A.GIF":  "image/gif",
		"generated/a.svg":  "image/svg+xml",
		"generated/a.bin":  "application/octet-stream",
	} {
		if got := MediaTypeFor(path); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}
