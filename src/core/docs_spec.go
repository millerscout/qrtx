package qrtx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// A diagram spec is nodes plus linear flows. Each flow is an ordered chain of
// steps between nodes, so a reader steps through what happens. One spec model
// serves the architecture, workflow and BDD views. Unstable until v1.

// Limits of one diagram.
const (
	MaxSpecNodes = 12
	MaxSpecFlows = 6
	// MaxSpecEdges is the most Edges a generated diagram carries; a hand
	// spec has no such limit.
	MaxSpecEdges = 40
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
	// Sub is a second, muted line under the label, such as "12 packages". It
	// is drawn when the box has no Source.
	Sub string `json:"sub,omitempty"`
	// Opens names another diagram this box leads to: a spec id of the same
	// change, or <change>/<id>.
	Opens string `json:"opens,omitempty"`
	// Status is built, proposed, gap or ask. When empty it is read from a tag
	// word in parentheses in the label, such as "(built, OBSERVED)".
	Status string `json:"status,omitempty"`
	// Detail is one or two sentences the card shows when the box is hovered,
	// focused or tapped.
	Detail string `json:"detail,omitempty"`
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

// The kinds of diagram a spec can be. An empty kind means KindFlow.
const (
	KindFlow     = "flow"
	KindSequence = "sequence"
	KindUseCase  = "usecase"
	KindC4       = "c4"
)

// The levels, element types and limits of the c4 kind.
const (
	C4Context   = "context"
	C4Container = "container"
	C4Component = "component"

	C4Person = "person"
	C4System = "system"
	C4Box    = "container"
	C4Part   = "component"

	MaxC4Elements      = 48
	MaxC4Relationships = 96
)

// DocC4Element is a person, software system, container or component of a c4
// diagram. An element that others name as their Boundary is drawn as the
// dashed frame around them.
type DocC4Element struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Technology  string `json:"technology,omitempty"`
	Description string `json:"description,omitempty"`
	External    bool   `json:"external,omitempty"`
	Boundary    string `json:"boundary,omitempty"`
	Group       string `json:"group,omitempty"`
	Opens       string `json:"opens,omitempty"`
}

// DocC4Rel is a labelled arrow from one element to another.
type DocC4Rel struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Label      string `json:"label"`
	Technology string `json:"technology,omitempty"`
}

// Limits of the sequence and use case kinds.
const (
	MaxSeqParticipants = 16
	MaxSeqMessages     = 64
	MaxUCActors        = 12
	MaxUCUseCases      = 24
	MaxUCLinks         = 48
	MaxUCRelations     = 48
)

// DocParticipant is one lifeline of a sequence diagram.
type DocParticipant struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Actor draws the head as a person instead of a box.
	Actor  bool   `json:"actor,omitempty"`
	Group  string `json:"group,omitempty"`
	Source string `json:"source,omitempty"`
	Opens  string `json:"opens,omitempty"`
}

// DocMessage is one arrow of a sequence diagram, in time order. The reader sees
// its position as the message number; nested numbers such as 3.1 are written by
// the author in Label.
type DocMessage struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
	// Reply draws the arrow dashed.
	Reply bool `json:"reply,omitempty"`
	// Activate draws an activation bar on the receiver, from this message to the
	// last later message that goes from the receiver back to the sender, or to the
	// end of the diagram.
	Activate bool `json:"activate,omitempty"`
}

// DocActor is an actor of a use case diagram, drawn outside the system.
type DocActor struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group,omitempty"`
	Opens string `json:"opens,omitempty"`
}

// DocUseCase is an oval inside the system of a use case diagram.
type DocUseCase struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group,omitempty"`
	Opens string `json:"opens,omitempty"`
}

// DocLink joins an actor to a use case it takes part in.
type DocLink struct {
	Actor   string `json:"actor"`
	UseCase string `json:"usecase"`
}

// The relations between two use cases.
const (
	RelInclude = "include"
	RelExtend  = "extend"
)

// DocRelation is an include or extend arrow from one use case to another.
type DocRelation struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// DocSpec is one diagram. A flow diagram has nodes and the flows that run over
// them; a sequence diagram has participants and messages; a use case diagram
// has a system, actors, use cases, links and relations. Kind says which.
type DocSpec struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Kind  string    `json:"kind,omitempty"`
	Nodes []DocNode `json:"nodes,omitempty"`
	Flows []DocFlow `json:"flows,omitempty"`
	// Edges are links between boxes that belong to no flow, such as the
	// imports between the packages of an architecture diagram. The picture of
	// the whole spec draws them with the steps of the flows.
	Edges []DocStep `json:"edges,omitempty"`
	// Note is one line under the heading of the page section, such as how the
	// picture was found.
	Note string `json:"note,omitempty"`
	// Evidence is the one-line result of the scenario a page section draws,
	// such as "pass · stale". Empty prints nothing. It is not part of the JSON
	// that goes to the LLM command.
	Evidence string `json:"-"`
	// View is layered (the default) or nodes: the whole picture of the HTML
	// page drawn as cards with ports and curved links, with no words on the
	// lines.
	View string `json:"view,omitempty"`
	// nodeView is View nodes for a generated spec, kept out of the JSON that
	// goes to the LLM command.
	nodeView bool
	// allGraph says the HTML page draws the spec as the graph of every package.
	allGraph bool
	// warn is a note for the caller that built the spec (never serialised).
	warn string
	// Terms explains the ids the boxes mention (D8, OQ-17): id to one sentence.
	Terms map[string]string `json:"terms,omitempty"`

	Participants []DocParticipant `json:"participants,omitempty"`
	Messages     []DocMessage     `json:"messages,omitempty"`

	System    string        `json:"system,omitempty"`
	Actors    []DocActor    `json:"actors,omitempty"`
	UseCases  []DocUseCase  `json:"usecases,omitempty"`
	Links     []DocLink     `json:"links,omitempty"`
	Relations []DocRelation `json:"relations,omitempty"`

	Level         string         `json:"level,omitempty"`
	Elements      []DocC4Element `json:"elements,omitempty"`
	Relationships []DocC4Rel     `json:"relationships,omitempty"`
}

// KindOf is the kind of s, with the empty kind read as flow.
func KindOf(s DocSpec) string {
	if s.Kind == "" {
		return KindFlow
	}
	return s.Kind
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
	return append(lintSpecKind(s, maxNodes, maxFlows), lintOpens(s)...)
}

func lintSpecKind(s DocSpec, maxNodes, maxFlows int) []string {
	switch s.Kind {
	case "", KindFlow:
	case KindSequence:
		return lintSequence(s)
	case KindUseCase:
		return lintUseCase(s)
	case KindC4:
		return lintC4(s)
	default:
		return []string{fmt.Sprintf("spec kind %q is not known; use flow, sequence, usecase or c4", s.Kind)}
	}
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if strayFields(s, KindFlow) != "" {
		add("a flow spec takes nodes and flows, not %s", strayFields(s, KindFlow))
	}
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
		if n.Status != "" && !validStatus(n.Status) {
			add("node %q has status %q; use one of %s", n.ID, n.Status, strings.Join(specStatuses, ", "))
		}
	}
	lintTerms(s, add)
	if s.View != "" && s.View != ViewLayered && s.View != ViewNodes {
		add("view %q; use %s or %s", s.View, ViewLayered, ViewNodes)
	}
	for i, e := range s.Edges {
		for _, ref := range []string{e.From, e.To} {
			if !nodes[ref] {
				add("edge %d names node %q, which does not exist", i+1, ref)
			}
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
