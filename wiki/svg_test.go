package wiki

import (
	"strings"
	"testing"
)

func TestWikiSVG(t *testing.T) {
	clean := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><defs><linearGradient id="g"/></defs><rect style="fill:url(#g)" width="5" height="5"/><use href="#g"/></svg>`
	if err := CheckSVG([]byte(clean)); err != nil {
		t.Fatalf("clean svg rejected: %v", err)
	}
	bad := map[string]string{
		"<script>":      `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"onload":        `<svg xmlns="http://www.w3.org/2000/svg" onload="x()"></svg>`,
		"foreignObject": `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject/></svg>`,
		"href":          `<svg xmlns="http://www.w3.org/2000/svg"><a href="https://evil.example/x"/></svg>`,
		"@import":       `<svg xmlns="http://www.w3.org/2000/svg"><style>@import "https://evil.example/a.css";</style></svg>`,
		"url(":          `<svg xmlns="http://www.w3.org/2000/svg"><rect style="fill:url(https://evil.example/g)"/></svg>`,
		"<animate>":     `<svg xmlns="http://www.w3.org/2000/svg"><a><animate attributeName="href" values="javascript:alert(1)"/></a></svg>`,
		"<set>":         `<svg xmlns="http://www.w3.org/2000/svg"><rect><set attributeName="onload" to="alert(1)"/></rect></svg>`,
		"<handler>":     `<svg xmlns="http://www.w3.org/2000/svg" xmlns:ev="http://www.w3.org/2001/xml-events"><handler ev:event="load">x</handler></svg>`,
		"url(https":     `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(https://evil.example/x.svg#a)"/></svg>`,
		"processing":    `<?xml-stylesheet type="text/css" href="https://evil.example/s.css"?><svg xmlns="http://www.w3.org/2000/svg"/>`,
		"escaped":       `<svg xmlns="http://www.w3.org/2000/svg"><style>rect{background:u\72l(http://evil.example/x)}</style></svg>`,
		"image-set":     `<svg xmlns="http://www.w3.org/2000/svg"><rect style="background:image-set('http://evil.example/x' 1x)"/></svg>`,
		"xlink":         `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="https://evil.example/a.svg#b"/></svg>`,
		"ONCLICK":       `<svg xmlns="http://www.w3.org/2000/svg"><rect ONCLICK="x()"/></svg>`,
	}
	for want, svg := range bad {
		err := CheckSVG([]byte(svg))
		if err == nil {
			t.Errorf("%s: unsafe svg accepted", want)
			continue
		}
		if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) && want != "escaped" && want != "xlink" {
			t.Errorf("%s: error %q does not name the construct", want, err)
		}
	}
	// the xml declaration alone is fine
	if err := CheckSVG([]byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`)); err != nil {
		t.Errorf("xml declaration rejected: %v", err)
	}
	if err := CheckSVG([]byte(`<html/>`)); err == nil {
		t.Error("non-svg root accepted")
	}
}

func TestMediaTypeForDrawio(t *testing.T) {
	if got := MediaTypeFor("generated/a.drawio"); got != "application/vnd.jgraph.mxfile" {
		t.Errorf("drawio: %q", got)
	}
	if got := MediaTypeFor("generated/a.svg"); got != "image/svg+xml" {
		t.Errorf("svg: %q", got)
	}
	if got := MediaTypeFor("a.unknown"); got != "application/octet-stream" {
		t.Errorf("unknown: %q", got)
	}
}
