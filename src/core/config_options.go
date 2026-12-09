package qrtx

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConfigOption is a top-level .sdd.yaml key that qrtx asks the user about
// when it is missing, for example after an update that introduced it.
type ConfigOption struct {
	Key      string
	Values   []string
	Default  string
	Question string
}

// ConfigOptions lists the options a refresh asks about, in order.
var ConfigOptions = []ConfigOption{
	{
		Key:      "pr_mode",
		Values:   []string{PRModeChange, PRModePhase},
		Default:  PRModeChange,
		Question: "Pull requests for a change: one PR for every phase, or one PR per phase?",
	},
	{
		Key:      "pr_sync",
		Values:   []string{prSyncOff, prSyncRebase, prSyncMerge},
		Default:  prSyncOff,
		Question: "Before a PR, bring the branch up to date with the default branch: not at all, by rebase, or by merge?",
	},
}

// MissingConfigOptions returns the options whose key is not in .sdd.yaml. A
// missing file lists them all.
func MissingConfigOptions(repoRoot string) ([]ConfigOption, error) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, RepoConfigFile))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	have := map[string]bool{}
	m, err := topMapping(raw)
	if err != nil {
		return nil, err
	}
	if m != nil {
		for i := 0; i+1 < len(m.Content); i += 2 {
			have[m.Content[i].Value] = true
		}
	}
	var out []ConfigOption
	for _, o := range ConfigOptions {
		if !have[o.Key] {
			out = append(out, o)
		}
	}
	return out, nil
}

// topMapping returns the top-level mapping of the first YAML document, or nil
// for a file with no content (empty, or only comments).
func topMapping(raw []byte) (*yaml.Node, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", RepoConfigFile, err)
	}
	if doc.Kind == 0 || (doc.Kind == yaml.DocumentNode && len(doc.Content) == 0) {
		return nil, nil
	}
	if doc.Kind != yaml.DocumentNode || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: top level is not a mapping", RepoConfigFile)
	}
	return doc.Content[0], nil
}

// ConfigAppendable returns nil when `key: value` can be appended to .sdd.yaml
// and read back: one document, a block-style top-level mapping (or no content).
// Otherwise it says why not, and qrtx asks the user to add the key by hand.
func ConfigAppendable(repoRoot string) error {
	raw, err := os.ReadFile(filepath.Join(repoRoot, RepoConfigFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	m, err := topMapping(raw)
	if err != nil {
		return err
	}
	if m != nil && m.Style&yaml.FlowStyle != 0 {
		return fmt.Errorf("%s has a flow-style top level", RepoConfigFile)
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	docs := 0
	for {
		var n yaml.Node
		if err := dec.Decode(&n); err != nil {
			break
		}
		if n.Kind != 0 {
			docs++
		}
	}
	if docs > 1 {
		return fmt.Errorf("%s has more than one YAML document", RepoConfigFile)
	}
	return nil
}

// SetConfigOption appends `key: value` to .sdd.yaml for an option in
// ConfigOptions, leaving every existing byte (comments, key order) alone. It
// refuses a value the option does not allow and a key already present.
func SetConfigOption(repoRoot, key, value string) error {
	var opt *ConfigOption
	for i := range ConfigOptions {
		if ConfigOptions[i].Key == key {
			opt = &ConfigOptions[i]
		}
	}
	if opt == nil {
		return fmt.Errorf("%s: %q is not an option qrtx asks about", RepoConfigFile, key)
	}
	ok := false
	for _, v := range opt.Values {
		ok = ok || v == value
	}
	if !ok {
		return fmt.Errorf("%s: %s must be %s, not %q", RepoConfigFile, key, strings.Join(opt.Values, " or "), value)
	}
	missing, err := MissingConfigOptions(repoRoot)
	if err != nil {
		return err
	}
	found := false
	for _, m := range missing {
		found = found || m.Key == key
	}
	if !found {
		return fmt.Errorf("%s: %s is already set", RepoConfigFile, key)
	}
	if err := ConfigAppendable(repoRoot); err != nil {
		return err
	}
	path := filepath.Join(repoRoot, RepoConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(raw) > 0 && !bytes.HasSuffix(raw, []byte("\n")) {
		raw = append(raw, '\n')
	}
	line := []byte(fmt.Sprintf("%s: %s\n", key, value))
	// A trailing `...` ends the document: the key goes before it, or a reader
	// would never see it.
	if end := bytes.LastIndex(bytes.TrimRight(raw, "\n \t"), []byte("\n...")); end >= 0 && string(bytes.TrimSpace(raw[end:])) == "..." {
		raw = append(append(append([]byte{}, raw[:end+1]...), line...), raw[end+1:]...)
	} else {
		raw = append(raw, line...)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
