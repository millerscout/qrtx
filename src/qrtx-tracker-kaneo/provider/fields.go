package kaneo

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// fieldName names the text custom field that holds qrtx's data.
const fieldName = "qrtx"

const dataVersion = 1

// data is the JSON value of the qrtx field.
type data struct {
	V         int                 `json:"v"`
	ClientRef string              `json:"client_ref,omitempty"`
	Refs      []tracker.SDDRef    `json:"sdd,omitempty"`
	Links     []tracker.IssueLink `json:"links,omitempty"`
}

func (d data) empty() bool { return d.ClientRef == "" && len(d.Refs) == 0 && len(d.Links) == 0 }

func (d data) encode() string {
	d.V = dataVersion
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(d)
	return strings.TrimSpace(buf.String())
}

// decodeData reads a field value. A blank value is empty and ok; anything but
// a version 1 object is empty and not ok.
func decodeData(value string) (data, bool) {
	if strings.TrimSpace(value) == "" {
		return data{}, true
	}
	var d data
	if err := json.Unmarshal([]byte(value), &d); err != nil || d.V != dataVersion {
		return data{}, false
	}
	return d, true
}

type fieldValue struct {
	TaskID        string `json:"taskId"`
	FieldID       string `json:"fieldId"`
	FieldName     string `json:"fieldName"`
	FieldType     string `json:"fieldType"`
	FieldPosition int    `json:"fieldPosition"`
	Value         string `json:"value"`
}

// fields are custom field values, ordered by field position then id once
// filtered by ours.
type fields []fieldValue

func (f fields) ours() fields {
	var out fields
	for _, v := range f {
		if v.FieldName == fieldName && v.FieldType == "text" {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FieldPosition != out[j].FieldPosition {
			return out[i].FieldPosition < out[j].FieldPosition
		}
		if out[i].FieldID != out[j].FieldID {
			return out[i].FieldID < out[j].FieldID
		}
		return out[i].TaskID < out[j].TaskID
	})
	return out
}

// data merges every qrtx value of one task (two fields exist when two
// processes created the field at once).
func (f fields) data() data {
	var out data
	for _, v := range f {
		d, _ := decodeData(v.Value)
		if out.ClientRef == "" {
			out.ClientRef = d.ClientRef
		}
		is := tracker.Issue{Refs: out.Refs, Links: out.Links}
		is.AddRefs(d.Refs)
		is.AddLinks(d.Links)
		out.Refs, out.Links = is.Refs, is.Links
	}
	return out
}

func (f fields) valid() bool {
	for _, v := range f {
		if _, ok := decodeData(v.Value); !ok {
			return false
		}
	}
	return true
}

func (f fields) raw() []string {
	var out []string
	for _, v := range f {
		if v.Value != "" {
			out = append(out, v.Value)
		}
	}
	return out
}

type fieldDef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Position int    `json:"position"`
}

// ensureField returns the qrtx field writes go to (lowest position, then
// lowest id), creating it when the project has none.
func (p *Provider) ensureField() (fieldDef, error) {
	var defs []fieldDef
	if err := p.get("/api/custom-field/project/"+p.cfg.Project, &defs); err != nil {
		return fieldDef{}, err
	}
	var best *fieldDef
	for i, d := range defs {
		if d.Name != fieldName || d.Type != "text" {
			continue
		}
		if best == nil || d.Position < best.Position || d.Position == best.Position && d.ID < best.ID {
			best = &defs[i]
		}
	}
	if best != nil {
		return *best, nil
	}
	var made fieldDef
	body := map[string]any{"projectId": p.cfg.Project, "name": fieldName, "type": "text"}
	if err := p.do(kit.Request{Method: "POST", Path: "/api/custom-field", Body: body}, &made); err != nil {
		return fieldDef{}, err
	}
	return made, nil
}

func (p *Provider) setValue(task, field, value string) error {
	body := map[string]string{"taskId": task, "fieldId": field, "value": value}
	return p.do(kit.Request{Method: "PUT", Path: "/api/custom-field/value", Body: body}, nil)
}

// store writes d to the task's qrtx field, blanking any other qrtx value, and
// returns the task's values afterwards.
func (p *Provider) store(id string, have fields, d data) (fields, error) {
	def, err := p.ensureField()
	if err != nil {
		return nil, err
	}
	value := d.encode()
	if err := p.setValue(id, def.ID, value); err != nil {
		return nil, err
	}
	out := fields{{TaskID: id, FieldID: def.ID, FieldName: fieldName, FieldType: "text", FieldPosition: def.Position, Value: value}}
	for _, v := range have {
		if v.FieldID == def.ID {
			continue
		}
		if v.Value != "" {
			if err := p.setValue(id, v.FieldID, ""); err != nil {
				return nil, err
			}
		}
		v.Value = ""
		out = append(out, v)
	}
	return out.ours(), nil
}
