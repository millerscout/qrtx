package qrtx

import (
	"strings"
	"testing"
)

func goodSpec() DocSpec {
	return DocSpec{ID: "t", Title: "T",
		Nodes: []DocNode{{ID: "a", Label: "A", Role: "user"}, {ID: "b", Label: "B", Role: "compute"}, {ID: "c", Label: "C", Role: "ext"}},
		Flows: []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "a", To: "b"}, {From: "b", To: "c"}}}}}
}

func TestSpecJSON(t *testing.T) {
	a, err := MarshalSpec(goodSpec())
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseSpec(a)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := MarshalSpec(s)
	if string(a) != string(b) {
		t.Fatalf("round trip changed the JSON:\n%s\n%s", a, b)
	}
	if strings.Index(string(a), `"id"`) > strings.Index(string(a), `"nodes"`) {
		t.Error("key order is not stable")
	}
	if _, err := ParseSpec([]byte(`{"nope":1}`)); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestSpecLint(t *testing.T) {
	if p := LintSpec(goodSpec()); len(p) != 0 {
		t.Fatalf("good spec: %v", p)
	}
	cases := map[string]func(*DocSpec){
		"does not exist":   func(s *DocSpec) { s.Flows[0].Steps[1].To = "zzz" },
		"duplicate node":   func(s *DocSpec) { s.Nodes[1].ID = "a" },
		"flows are linear": func(s *DocSpec) { s.Flows[0].Steps[1].From = "a" },
		"snake_case":       func(s *DocSpec) { s.Nodes[0].ID = "Bad-Id"; s.Flows[0].Steps[0].From = "Bad-Id" },
		"role":             func(s *DocSpec) { s.Nodes[0].Role = "purple" },
		"limit is 12": func(s *DocSpec) {
			for i := 0; i < 10; i++ {
				s.Nodes = append(s.Nodes, DocNode{ID: "n" + string(rune('a'+i)), Label: "x", Role: "user"})
			}
		},
		"limit is 6": func(s *DocSpec) {
			for i := 0; i < 6; i++ {
				s.Flows = append(s.Flows, DocFlow{ID: "g" + string(rune('a'+i)), Title: "g", Steps: []DocStep{{From: "a", To: "b"}}})
			}
		},
	}
	for want, mutate := range cases {
		s := goodSpec()
		mutate(&s)
		p := LintSpec(s)
		if len(p) == 0 || !strings.Contains(strings.Join(p, "\n"), want) {
			t.Errorf("%s: got %v", want, p)
		}
	}
	// a problem names its flow and step
	s := goodSpec()
	s.Flows[0].Steps[1].To = "zzz"
	if p := LintSpec(s); !strings.Contains(p[0], `flow "f" step 2`) {
		t.Errorf("problem does not name flow and step: %v", p)
	}
}

func TestChunk(t *testing.T) {
	page := "# Title\n\nhand written above\n\n<!-- qrtx:begin arch -->\nold\n<!-- qrtx:end arch -->\n\nhand written below\n"
	got, err := ReplaceChunk(page, "arch", "new\nlines")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Title\n\nhand written above\n\n<!-- qrtx:begin arch -->\nnew\nlines\n<!-- qrtx:end arch -->\n\nhand written below\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	again, _ := ReplaceChunk(got, "arch", "new\nlines")
	if again != got {
		t.Error("replacing with the same body changed the page")
	}
	// a new chunk is appended and the rest is untouched
	added, err := ReplaceChunk(page, "flow", "x")
	if err != nil || !strings.HasPrefix(added, page) || !strings.Contains(added, chunkBegin("flow")) {
		t.Fatalf("append: %q %v", added, err)
	}
	// unmatched markers refuse the whole page
	for name, bad := range map[string]string{
		"no end":     "a\n<!-- qrtx:begin arch -->\nx\n",
		"no begin":   "a\n<!-- qrtx:end arch -->\n",
		"nested":     "<!-- qrtx:begin a -->\n<!-- qrtx:begin b -->\n<!-- qrtx:end b -->\n<!-- qrtx:end a -->\n",
		"duplicated": "<!-- qrtx:begin a -->\n<!-- qrtx:end a -->\n<!-- qrtx:begin a -->\n<!-- qrtx:end a -->\n",
	} {
		if out, err := ReplaceChunk(bad, "arch", "y"); err == nil || out != "" {
			t.Errorf("%s: accepted (%q, %v)", name, out, err)
		}
	}
}
