package qrtx

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestSetManifestIssues(t *testing.T) {
	refs := []string{"github:1", "file:sdd-abc"}
	const line = `issues: ["github:1", "file:sdd-abc"]`
	const head, tail = "# Title\n\n", "\n\n## Why\n\nissues: [not this one]\n"
	for _, c := range []struct {
		name, in, want, removed string
	}{
		{
			name:    "block list",
			in:      "```change\nname: demo\nissues:\n  - a\n  - b\npackages: []\n```",
			want:    "```change\nname: demo\n" + line + "\npackages: []\n```",
			removed: "```change\nname: demo\npackages: []\n```",
		},
		{
			name:    "block list at the end",
			in:      "```change\nname: demo\nissues:\n- a\n- b\n```",
			want:    "```change\nname: demo\n" + line + "\n```",
			removed: "```change\nname: demo\n```",
		},
		{
			name:    "wrapped flow list",
			in:      "```change\nname: demo\nissues: [a,\n  b\n]\npackages: []\n```",
			want:    "```change\nname: demo\n" + line + "\npackages: []\n```",
			removed: "```change\nname: demo\npackages: []\n```",
		},
		{
			name:    "single line",
			in:      "```change\nname: demo\nissues: [a]\nstatus:   planning  # kept\n```",
			want:    "```change\nname: demo\n" + line + "\nstatus:   planning  # kept\n```",
			removed: "```change\nname: demo\nstatus:   planning  # kept\n```",
		},
		{
			name:    "absent",
			in:      "```change\nname: demo\npackages: []\n```",
			want:    "```change\nname: demo\npackages: []\n" + line + "\n```",
			removed: "```change\nname: demo\npackages: []\n```",
		},
		{
			name:    "absent, closing fence indented",
			in:      "```change\nname: demo  \n  ```",
			want:    "```change\nname: demo  \n" + line + "\n  ```",
			removed: "```change\nname: demo  \n  ```",
		},
		{
			name:    "absent, closing fence on the last line",
			in:      "```change\nname: demo```",
			want:    "```change\nname: demo\n" + line + "\n```",
			removed: "```change\nname: demo```",
		},
		{
			name:    "text on the fence line",
			in:      "```changename: x\nstatus: planning\n```",
			want:    "```changename: x\nstatus: planning\n" + line + "\n```",
			removed: "```changename: x\nstatus: planning\n```",
		},
		{
			name:    "issues on the fence line",
			in:      "```changeissues: [a,\n b]\nname: x\n```",
			want:    "```change" + line + "\nname: x\n```",
			removed: "```changename: x\n```",
		},
		{
			name:    "leading blank lines",
			in:      "```change\n\n\nname: demo\nissues:\n  - a\n```",
			want:    "```change\n\n\nname: demo\n" + line + "\n```",
			removed: "```change\n\n\nname: demo\n```",
		},
		{
			name:    "CRLF",
			in:      "```change\r\nname: demo\r\nissues:\r\n  - a\r\npackages: []\r\n```",
			want:    "```change\r\nname: demo\r\n" + line + "\r\npackages: []\r\n```",
			removed: "```change\r\nname: demo\r\npackages: []\r\n```",
		},
		{
			name:    "indented mapping",
			in:      "```change\n# c\n  name: demo\n  issues: [a]\n  packages: []\n```",
			want:    "```change\n# c\n  name: demo\n  " + line + "\n  packages: []\n```",
			removed: "```change\n# c\n  name: demo\n  packages: []\n```",
		},
		{
			name:    "document end marker",
			in:      "```change\nname: demo\n...\n```",
			want:    "```change\nname: demo\n" + line + "\n...\n```",
			removed: "```change\nname: demo\n...\n```",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, edit := range []struct {
				refs []string
				want string
			}{{refs, c.want}, {nil, c.removed}} {
				got, err := setManifestIssues(head+c.in+tail, edit.refs)
				if err != nil {
					t.Fatal(err)
				}
				// A removal from a block without the entry changes nothing.
				if edit.refs == nil && !strings.Contains(c.in, "issues:") {
					edit.want = c.in
				}
				if got != head+edit.want+tail {
					t.Fatalf("refs %q:\ngot  %q\nwant %q", edit.refs, got, head+edit.want+tail)
				}
				m, err := ParseChangeMarkdown(got, "t")
				if err != nil || !slices.Equal(m.Issues, edit.refs) {
					t.Fatalf("parsed %+v, %v", m, err)
				}
			}
		})
	}
}

func TestSetManifestIssuesErrors(t *testing.T) {
	for name, in := range map[string]string{
		"shared line":       "```change\n{name: demo, issues: [a]}\n```",
		"flow mapping":      "```change\n{name: demo,\n issues: [a]}\n```",
		"not a mapping":     "```change\n- a\n```",
		"invalid yaml":      "```change\nname: [\n```",
		"anchor used later": "```change\nname: demo\nissues: &i [a]\npackages: *i\n```",
		"unclosed":          "```change\nname: demo\n",
		"no block":          "name: demo\n",
	} {
		if out, err := setManifestIssues(in, []string{"github:1"}); err == nil {
			t.Errorf("%s: no error, got %q", name, out)
		}
	}
	_, err := setManifestIssues("```change\n{name: demo, issues: [a]}\n```", []string{"github:1"})
	if err == nil || !strings.Contains(err.Error(), "shares") {
		t.Errorf("shared line: %v", err)
	}
}

// S5: the crasher found by fuzzing, a change block that ends in a form feed.
// The text must not come back as a manifest that cannot be read.
func TestSetManifestIssuesFormFeed(t *testing.T) {
	in := "```changename: 0\f\n```"
	if _, err := ParseChangeMarkdown(in, "t"); err != nil {
		t.Fatalf("input does not parse: %v", err)
	}
	out, err := setManifestIssues(in, []string{"0"})
	if err != nil {
		if out != "" {
			t.Fatalf("error with text %q", out)
		}
		return
	}
	m, perr := ParseChangeMarkdown(out, "t")
	if perr != nil || !slices.Equal(m.Issues, []string{"0"}) {
		t.Fatalf("unreadable result %q: %v", out, perr)
	}
}

// Q4: a manifest that does not parse for another reason (bad status, no name)
// never comes back from an edit as text.
func TestSetManifestIssuesUnparseableResult(t *testing.T) {
	for name, in := range map[string]string{
		"bad status": "```change\nname: demo\nstatus: bogus\n```",
		"no name":    "```change\nstatus: draft\n```",
	} {
		out, err := setManifestIssues(in, []string{"github:1"})
		if err == nil || out != "" {
			t.Errorf("%s: want error and no text, got %q, %v", name, out, err)
			continue
		}
		// The block was already unreadable, so the edit is not what broke it.
		if !strings.Contains(err.Error(), "does not parse, so nothing was written") {
			t.Errorf("%s: message blames the edit: %v", name, err)
		}
	}
}

// When the block parsed before the edit, a failure to parse after it is the
// edit's fault, and the message says so.
func TestEditParseErrorBlamesTheEditOnlyWhenItBrokeTheBlock(t *testing.T) {
	cause := errors.New("boom")
	good := "```change\nname: demo\nstatus: planning\n```"
	if err := editParseError(good, "issues", cause); !strings.Contains(err.Error(), "the result would not parse") ||
		!errors.Is(err, cause) {
		t.Errorf("parseable input: %v", err)
	}
	bad := "```change\nname: demo\nstatus: bogus\n```"
	if err := editParseError(bad, "domain", cause); !strings.Contains(err.Error(), "the change block does not parse") ||
		!strings.Contains(err.Error(), "domain entry") || !errors.Is(err, cause) {
		t.Errorf("unparseable input: %v", err)
	}
}
