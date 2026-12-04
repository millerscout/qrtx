package qrtx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
)

// A diagram spec is nodes plus linear flows. Each flow is an ordered chain of
// steps between nodes, so a reader steps through what happens. One spec model
// serves the architecture, workflow and BDD views. Unstable until v1.

// Limits of one diagram.
const (
	MaxSpecNodes = 12
	MaxSpecFlows = 6
)

// Limits of a hand-written spec (sdd/changes/<slug>/diagrams/*.json). The grid
// grows by rows, so these are larger than the generated views' limits.
const (
	MaxHandSpecNodes = 48
	MaxHandSpecFlows = 16
	// MaxSpecGroups is the number of node groups, one palette colour each.
	MaxSpecGroups = 12
)

// Node roles; each has one fixed colour in the renderers.
var specRoles = map[string]bool{
	"user": true, "orch": true, "compute": true, "embed": true,
	"vector": true, "seed": true, "ext": true,
}

var specIDRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// DocNode is one box of a diagram.
type DocNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Role  string `json:"role"`
	// Group names the domain or service the node belongs to. Each group is
	// drawn in its own colour and listed in the legend. Empty means no group.
	Group string `json:"group,omitempty"`
	// Source is a repository-relative path or "path:line"; never absolute.
	Source string `json:"source,omitempty"`
}

// DocStep is one move of a flow, from a node to a node.
type DocStep struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}

// The motion modes of a flow's wiki SVG.
const (
	MotionSequence = "sequence"
	MotionFlow     = "flow"
)

// DocFlow is a linear sequence of steps: each step starts where the last ended.
type DocFlow struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Steps []DocStep `json:"steps"`
	// Motion is how the wiki SVG of the flow moves: "sequence" (each step lights up
	// in turn) or "flow" (dashes run along every arrow). Empty means the view's
	// default.
	Motion string `json:"motion,omitempty"`
}

// DocSpec is one diagram: its nodes and the flows that run over them.
type DocSpec struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Nodes []DocNode `json:"nodes"`
	Flows []DocFlow `json:"flows"`
}

// MarshalSpec is the stable JSON form of a spec.
func MarshalSpec(s DocSpec) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ParseSpec reads a spec from JSON.
func ParseSpec(raw []byte) (DocSpec, error) {
	var s DocSpec
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return DocSpec{}, fmt.Errorf("spec: %w", err)
	}
	return s, nil
}

// LintSpec returns every problem of a spec, each naming its flow and step.
// An empty result means the spec can be rendered.
func LintSpec(s DocSpec) []string {
	return LintSpecLimits(s, MaxSpecNodes, MaxSpecFlows)
}

// LintSpecLimits is LintSpec with the given node and flow limits, which a
// hand-written spec raises.
func LintSpecLimits(s DocSpec, maxNodes, maxFlows int) []string {
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if len(s.Nodes) == 0 {
		add("spec has no nodes")
	}
	if len(s.Nodes) > maxNodes {
		add("spec has %d nodes; the limit is %d", len(s.Nodes), maxNodes)
	}
	if len(s.Flows) > maxFlows {
		add("spec has %d flows; the limit is %d", len(s.Flows), maxFlows)
	}
	groups := map[string]bool{}
	nodes := map[string]bool{}
	for _, n := range s.Nodes {
		if n.Group != "" {
			if !specIDRE.MatchString(n.Group) {
				add("node %q has group %q; a group must be snake_case", n.ID, n.Group)
			} else if !groups[n.Group] {
				groups[n.Group] = true
				if len(groups) == MaxSpecGroups+1 {
					add("node %q starts group %d; the limit is %d groups", n.ID, len(groups), MaxSpecGroups)
				}
			}
		}
		switch {
		case !specIDRE.MatchString(n.ID):
			add("node id %q must be snake_case", n.ID)
		case nodes[n.ID]:
			add("duplicate node id %q", n.ID)
		}
		nodes[n.ID] = true
		if !specRoles[n.Role] {
			add("node %q has role %q; use one of %s", n.ID, n.Role, roleList())
		}
	}
	flows := map[string]bool{}
	for _, f := range s.Flows {
		if !specIDRE.MatchString(f.ID) {
			add("flow id %q must be snake_case", f.ID)
		} else if flows[f.ID] {
			add("duplicate flow id %q", f.ID)
		}
		flows[f.ID] = true
		if len(f.Steps) == 0 {
			add("flow %q has no steps", f.ID)
		}
		if f.Motion != "" && f.Motion != MotionSequence && f.Motion != MotionFlow {
			add("flow %q has motion %q; use sequence or flow", f.ID, f.Motion)
		}
		prev := ""
		for i, st := range f.Steps {
			n := i + 1
			for _, ref := range []string{st.From, st.To} {
				if !nodes[ref] {
					add("flow %q step %d names node %q, which does not exist", f.ID, n, ref)
				}
			}
			if i > 0 && st.From != prev {
				add("flow %q step %d starts at %q but step %d ended at %q: flows are linear, so split a branch into two flows", f.ID, n, st.From, n-1, prev)
			}
			prev = st.To
		}
	}
	return out
}

func roleList() string {
	var r []string
	for k := range specRoles {
		r = append(r, k)
	}
	sort.Strings(r)
	return fmt.Sprint(r)
}
