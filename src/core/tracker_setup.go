package qrtx

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// SetTrackerConfig writes c as the `tracker:` block of .sdd.yaml, keeping the
// file's other keys and comments. It leaves the file untouched and returns
// changed=false when the block already holds the same values. It also records
// the place written as tracker.applied, which may start the backend's plugin to
// ask for its scope. Unstable until v1.
func SetTrackerConfig(repoRoot string, c TrackerConfig) (bool, error) {
	path := filepath.Join(repoRoot, RepoConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	block := map[string]any{"backend": c.Backend}
	if len(c.Config) > 0 {
		block["config"] = c.Config
	}
	if len(c.StatusMap) > 0 {
		block["status_map"] = c.StatusMap
	}
	if c.ReviewStatus != "" {
		block["review_status"] = c.ReviewStatus
	}
	if c.AutoCard != nil {
		block["auto_card"] = *c.AutoCard
	}
	if c.Mirror != "" {
		block["mirror"] = c.Mirror
	}
	if c.Comments != "" {
		block["comments"] = c.Comments
	}
	if c.Timeout > 0 {
		block["timeout"] = c.Timeout
	}
	if len(c.Previous) > 0 {
		block["previous"] = c.Previous
	}
	var doc yaml.Node
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return false, fmt.Errorf("%s: %w", RepoConfigFile, err)
		}
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return false, fmt.Errorf("%s: top level is not a mapping", RepoConfigFile)
	}
	m := doc.Content[0]
	// applied records the place written, and how many previous entries the
	// block holds once the kept ones are counted.
	var old TrackerConfig
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == "tracker" {
			_ = m.Content[i+1].Decode(&old)
		}
	}
	// auto_land is the user's switch, not a property of the place written: a
	// setup or migration that does not name it keeps it.
	if c.AutoLand == nil {
		c.AutoLand = old.AutoLand
	}
	if c.AutoLand != nil {
		block["auto_land"] = *c.AutoLand
	}
	if hostTracker == nil {
		count := len(c.Previous)
		if count == 0 {
			count = len(old.Previous)
		}
		block["applied"] = appliedFor(repoRoot, c, old.Applied, count)
		blockWrites.Add(1)
	}
	var want yaml.Node
	if err := want.Encode(block); err != nil {
		return false, err
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != "tracker" {
			continue
		}
		var have, next map[string]any
		_ = m.Content[i+1].Decode(&have)
		_ = want.Decode(&next)
		// Keys this call does not set (tracker.previous, keys a newer qrtx
		// wrote) are kept, and left out of the unchanged check.
		kept := map[string]bool{}
		for k := range have {
			if _, set := next[k]; !set && !knownTrackerKeys[k] {
				kept[k] = true
			}
		}
		if _, set := next["previous"]; !set {
			if _, ok := have["previous"]; ok {
				kept["previous"] = true
			}
		}
		cmp := map[string]any{}
		for k, v := range have {
			if !kept[k] {
				cmp[k] = v
			}
		}
		a, _ := yaml.Marshal(cmp)
		b, _ := yaml.Marshal(next)
		if bytes.Equal(a, b) {
			return false, nil
		}
		old := m.Content[i+1]
		if old.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(old.Content); j += 2 {
				if kept[old.Content[j].Value] {
					want.Content = append(want.Content, old.Content[j], old.Content[j+1])
				}
			}
		}
		appliedLast(&want)
		m.Content[i+1] = &want
		return true, writeYAMLDoc(path, &doc)
	}
	appliedLast(&want)
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "tracker"}, &want)
	return true, writeYAMLDoc(path, &doc)
}

// knownTrackerKeys are the tracker block keys SetTrackerConfig rewrites.
var knownTrackerKeys = map[string]bool{"backend": true, "config": true, "status_map": true, "mirror": true, "comments": true, "timeout": true, "applied": true}

// appliedLast moves applied to the end of the block, below what people edit.
func appliedLast(block *yaml.Node) {
	for i := 0; i+1 < len(block.Content); i += 2 {
		if block.Content[i].Value == "applied" {
			pair := []*yaml.Node{block.Content[i], block.Content[i+1]}
			block.Content = append(append(block.Content[:i:i], block.Content[i+2:]...), pair...)
			return
		}
	}
}

// appliedFor is the tracker.applied for writing c. A scope already recorded for
// the same place is kept without asking the plugin.
func appliedFor(repoRoot string, c TrackerConfig, was *AppliedTracker, previous int) AppliedTracker {
	a := AppliedTracker{Backend: backendName(c), Config: c.Config, PreviousCount: previous}
	if was != nil && was.Scope != "" && was.Backend == a.Backend && sameConfig(was.Config, a.Config) {
		a.Scope = was.Scope
	} else if a.Backend != fileBackendName {
		a.Scope, _ = placeOf(repoRoot, c)
	}
	return a
}

func writeYAMLDoc(path string, doc *yaml.Node) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
