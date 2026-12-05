package wiki

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var cssURLRE = regexp.MustCompile(`(?i)url\(\s*['"]?\s*([^'")\s]*)`)

// CheckSVG rejects an SVG that could run script or load something from
// elsewhere: a script, handler, listener, set or animate element (animation can
// set href or an on* handler later), an on* attribute, foreignObject, an
// xml-stylesheet instruction, a link whose target is not a fragment of the same
// file, and CSS url(...), image-set(...) or @import with such a target, in any
// attribute or style text, after CSS escapes are decoded. The namespace
// declaration xmlns is not a link. The error names the first offending
// construct.
func CheckSVG(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	sawRoot := false
	inStyle := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Invalidf("svg is not well-formed XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !sawRoot {
				sawRoot = true
				if name != "svg" {
					return Invalidf("svg root element is %q, not svg", t.Name.Local)
				}
			}
			switch name {
			case "script":
				return Invalidf("svg contains a <script> element")
			case "foreignobject":
				return Invalidf("svg contains a <foreignObject> element")
			case "handler", "listener", "set", "animate", "animatetransform", "animatemotion":
				return Invalidf("svg contains a <%s> element", t.Name.Local)
			case "style":
				inStyle++
			}
			for _, a := range t.Attr {
				an := strings.ToLower(a.Name.Local)
				if a.Name.Space == "xmlns" || an == "xmlns" {
					continue
				}
				if strings.HasPrefix(an, "on") {
					return Invalidf("svg has the event-handler attribute %q", a.Name.Local)
				}
				if an == "href" && !strings.HasPrefix(strings.TrimSpace(a.Value), "#") {
					return Invalidf("svg has an external reference: href=%q", a.Value)
				}
				if err := checkCSS(a.Value); err != nil {
					return err
				}
			}
		case xml.ProcInst:
			if t.Target != "xml" {
				return Invalidf("svg contains the processing instruction <?%s ...?>", t.Target)
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "style") && inStyle > 0 {
				inStyle--
			}
		case xml.CharData:
			if inStyle > 0 {
				if err := checkCSS(string(t)); err != nil {
					return err
				}
			}
		}
	}
	if !sawRoot {
		return Invalidf("svg is empty")
	}
	return nil
}

func checkCSS(css string) error {
	css = decodeCSSEscapes(css)
	low := strings.ToLower(css)
	if strings.Contains(low, "@import") {
		return Invalidf("svg CSS uses @import")
	}
	if strings.Contains(low, "image-set(") {
		return Invalidf("svg CSS uses image-set(")
	}
	for _, m := range cssURLRE.FindAllStringSubmatch(css, -1) {
		if !strings.HasPrefix(m[1], "#") {
			return Invalidf("svg CSS has an external reference: url(%s)", m[1])
		}
	}
	return nil
}

// decodeCSSEscapes resolves \HHHHHH (with an optional trailing space) and \c,
// so u\72l( is read as url( the way a browser reads it.
func decodeCSSEscapes(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	r := []rune(s)
	var b strings.Builder
	for i := 0; i < len(r); i++ {
		if r[i] != '\\' || i+1 >= len(r) {
			b.WriteRune(r[i])
			continue
		}
		i++
		j := i
		for j < len(r) && j-i < 6 && strings.ContainsRune("0123456789abcdefABCDEF", r[j]) {
			j++
		}
		if j == i {
			b.WriteRune(r[i])
			continue
		}
		n, _ := strconv.ParseInt(string(r[i:j]), 16, 32)
		b.WriteRune(rune(n))
		i = j - 1
		if i+1 < len(r) && r[i+1] == ' ' {
			i++
		}
	}
	return b.String()
}
