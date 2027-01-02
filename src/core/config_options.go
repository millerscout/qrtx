package qrtx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConfigOption is a .sdd.yaml key that `qrtx config` and `qrtx init` can set.
type ConfigOption struct {
	// Key is the top-level key, or parent.child for a nested one.
	Key string
	// Values lists the allowed values of an enumeration; nil for a count or
	// a model id.
	Values []string
	// Allowed says in words what a value may be.
	Allowed string
	// Default is what applies when the key is not set.
	Default  string
	Question string
	// AskOnRefresh marks the options `skills refresh` and `update` ask
	// about. Enter on one of them writes the default, so it is asked once.
	AskOnRefresh bool
	// Typed labels the row by which the wizard has a free value typed; with it
	// the wizard offers no fixed values.
	Typed string
	// Hidden keeps a refused value out of the message: it may be a secret
	// pasted by mistake.
	Hidden bool
	// List takes a comma-separated value and holds it as a one-line list,
	// replaced whole.
	List bool
	// NotOnInit keeps `init` from asking about the option.
	NotOnInit bool
	valid     func(value string) bool
	// resolve reads a file value as the commands do: the value that applies,
	// and "" or ConfigIgnored or ConfigRefused.
	resolve func(n *yaml.Node) (effective, invalid string)
}

// How a command treats a value it cannot use.
const (
	ConfigIgnored = "ignored" // the default applies
	ConfigRefused = "refused" // the command that reads it fails
)

// ConfigValue is one option as a project has it.
type ConfigValue struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Default string `json:"default"`
	Source  string `json:"source"`  // file or default
	Invalid string `json:"invalid"` // "", ignored or refused
}

func enumOption(key, def, question string, values ...string) ConfigOption {
	return ConfigOption{
		Key: key, Values: values, Allowed: strings.Join(values, " or "), Default: def, Question: question,
		valid: func(v string) bool {
			for _, x := range values {
				if x == v {
					return true
				}
			}
			return false
		},
		resolve: func(n *yaml.Node) (string, string) {
			v := strings.TrimSpace(n.Value)
			if n.Kind != yaml.ScalarNode {
				return "", ConfigRefused
			}
			if v == "" || n.Tag == "!!null" {
				return def, ""
			}
			for _, x := range values {
				if x == v {
					return v, ""
				}
			}
			return v, ConfigRefused
		},
	}
}

func rotateOption(key string, share int, question string) ConfigOption {
	def := fmt.Sprintf("%d%% of the compaction point", share)
	return ConfigOption{
		Key: key, Allowed: "a share of the compaction point (1 to 100, with or without %), a token count above 100, or off", Default: def, Question: question,
		valid: func(v string) bool {
			num, percent := strings.CutSuffix(v, "%")
			i, err := strconv.Atoi(num)
			return v == "off" || (err == nil && i > 0 && num == strconv.Itoa(i) && (!percent || i <= 100))
		},
		resolve: func(n *yaml.Node) (string, string) {
			// With a point of 100 a share comes back as its number, and
			// rotateSetting gives -1 for a value it ignores.
			switch got := rotateSetting(*n, 100, -1); {
			case got < 0:
				return def, ConfigIgnored
			case got == 0:
				return "off", ""
			case got <= 100:
				return strconv.Itoa(got) + "%", ""
			default:
				return strconv.Itoa(got), ""
			}
		},
	}
}

func askOnRefresh(o ConfigOption) ConfigOption {
	o.AskOnRefresh = true
	return o
}

// ConfigOptions lists the settable options, in the order they are shown and
// asked.
var ConfigOptions = []ConfigOption{
	askOnRefresh(enumOption("pr_mode", PRModeChange,
		"Pull requests for a change: one PR for every phase, or one PR per phase?",
		PRModeChange, PRModePhase)),
	askOnRefresh(enumOption("pr_sync", prSyncOff,
		"Before a PR, bring the branch up to date with the default branch: not at all, by rebase, or by merge?",
		prSyncOff, prSyncRebase, prSyncMerge)),
	enumOption("diff_check", diffCheckWarn,
		"When the changed files and the tasks disagree at finish-apply: warn, fail or skip the check?",
		diffCheckWarn, diffCheckFail, diffCheckOff),
	editGuardOption(),
	handoffInAppOption(),
	handoffModelOption(),
	handoffEffortOption(),
	handoffChainOption(),
	handoffCloseOption(),
	applyBuilderOption(),
	applyBuilderModelOption(),
	prAccountOption(),
	cleanupIgnoreOption(),
	rotateOption("session_rotate_at", 85, "Context size, as a share of the compaction point or in tokens, at which a session is told to hand off?"),
	rotateOption("session_rotate_at_phase", 55, "Context size, as a share of the compaction point or in tokens, from which a finished phase hands off?"),
	enumOption("tracker.mirror", mirrorChange,
		"Issues on the tracker: one per change, or also a subtask per phase?",
		mirrorChange, mirrorPhases),
}

func editGuardOption() ConfigOption {
	o := enumOption("edit_guard", "on", "Remind agents to use the Edit tool after a scripted file edit?", "on", "off")
	o.resolve = func(n *yaml.Node) (string, string) {
		if n.Kind != yaml.ScalarNode {
			return "on", ConfigIgnored
		}
		if strings.EqualFold(strings.TrimSpace(n.Value), "off") {
			return "off", ""
		}
		return "on", ""
	}
	return o
}

func handoffInAppOption() ConfigOption {
	o := enumOption("handoff_in_app", "false",
		"Let the agent start the next session itself in the Claude desktop app?", "true", "false")
	o.resolve = func(n *yaml.Node) (string, string) {
		if (RepoConfig{HandoffInApp: *n}).HandoffInAppOn() {
			return "true", ""
		}
		if n.Kind == yaml.ScalarNode && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) == 0 {
			switch strings.ToLower(strings.TrimSpace(n.Value)) {
			case "false", "no", "off", "":
				return "false", ""
			}
		}
		return "false", ConfigIgnored
	}
	return o
}

func handoffModelOption() ConfigOption {
	// modelID returns what HandoffModelID makes of v, and whether it used v.
	modelID := func(n yaml.Node) (string, bool) {
		id := (RepoConfig{HandoffModel: n}).HandoffModelID()
		v := strings.TrimSpace(n.Value)
		switch strings.ToLower(v) {
		case "off", "inherit":
			return strings.ToLower(v), n.Kind == yaml.ScalarNode
		}
		return id, n.Kind == yaml.ScalarNode && id == v
	}
	return ConfigOption{
		Key: "handoff_model", Allowed: "a model id, off or inherit", Default: DefaultHandoffModel,
		Question: "Model for the session a handoff starts?",
		valid: func(v string) bool {
			_, ok := modelID(yaml.Node{Kind: yaml.ScalarNode, Value: v})
			return ok && v == strings.TrimSpace(v)
		},
		resolve: func(n *yaml.Node) (string, string) {
			if id, ok := modelID(*n); ok {
				return id, ""
			}
			return DefaultHandoffModel, ConfigIgnored
		},
	}
}

func handoffChainOption() ConfigOption {
	o := enumOption("handoff_chain", "off",
		"In Orca, let a handoff start the build session, wait for it and start the validate session?", "off", "on")
	o.resolve = func(n *yaml.Node) (string, string) {
		if (RepoConfig{HandoffChain: *n}).HandoffChainOn() {
			return "on", ""
		}
		if n.Kind == yaml.ScalarNode && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) == 0 {
			switch strings.ToLower(strings.TrimSpace(n.Value)) {
			case "off", "":
				return "off", ""
			}
		}
		return "off", ConfigIgnored
	}
	return o
}

func handoffCloseOption() ConfigOption {
	o := enumOption("handoff_close", HandoffCloseAlways,
		"In Orca, should qrtx close finished chats (a replaced chat, a checked child, a chain session; only you close the root) always, only when the go-ahead named archiving (ask), or never?",
		HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever)
	o.resolve = func(n *yaml.Node) (string, string) {
		got := (RepoConfig{HandoffClose: *n}).HandoffCloseMode()
		if n.Kind == yaml.ScalarNode && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) == 0 {
			switch strings.ToLower(strings.TrimSpace(n.Value)) {
			case HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever, "":
				return got, ""
			}
		}
		return got, ConfigIgnored
	}
	return o
}

func handoffEffortOption() ConfigOption {
	o := enumOption("handoff_effort", "off", "Reasoning effort for the session a handoff starts (needs a model)?",
		append([]string{"off"}, HandoffEfforts...)...)
	o.resolve = func(n *yaml.Node) (string, string) {
		got := (RepoConfig{HandoffEffort: *n}).HandoffEffortValue()
		if got == "" {
			if n.Kind == yaml.ScalarNode && (strings.TrimSpace(n.Value) == "" || n.Tag == "!!null" || strings.TrimSpace(n.Value) == "off") {
				return "off", ""
			}
			return "off", ConfigIgnored
		}
		return got, ""
	}
	return o
}

func applyBuilderOption() ConfigOption {
	o := enumOption("apply_builder", BuilderOff, "Hand each phase of a change to the builder agent?", BuilderOff, BuilderPhase)
	o.resolve = func(n *yaml.Node) (string, string) {
		got := (RepoConfig{BuilderKey: *n}).ApplyBuilder()
		if got == BuilderOff && (n.Kind != yaml.ScalarNode || strings.TrimSpace(n.Value) != BuilderOff) {
			return got, ConfigIgnored
		}
		return got, ""
	}
	return o
}

func applyBuilderModelOption() ConfigOption {
	o := enumOption("apply_builder_model", BuilderModels[0], "Which model should the builder agent run on?", BuilderModels...)
	o.resolve = func(n *yaml.Node) (string, string) {
		got := (RepoConfig{BuilderModelKey: *n}).ApplyBuilderModel()
		if n.Kind != yaml.ScalarNode || strings.TrimSpace(n.Value) != got {
			return got, ConfigIgnored
		}
		return got, ""
	}
	return o
}

func prAccountOption() ConfigOption {
	return ConfigOption{
		Key: "pr_account", Allowed: "a GitHub login (at most 39 characters, never a token)", Typed: "type a GitHub login",
		Question: "GitHub account that opens pull requests and makes other gh writes (unset: the active one)?",
		Hidden:   true,
		valid:    validLogin,
		resolve: func(n *yaml.Node) (string, string) {
			got := (RepoConfig{PRAccountKey: *n}).PRAccount()
			if got == "" && !(n.Kind == yaml.ScalarNode && (n.Value == "" || n.Tag == "!!null")) {
				return "", ConfigIgnored
			}
			return got, ""
		},
	}
}

// cleanupValueRE is what an entry `config set` writes may hold; anything else
// would need YAML quoting.
var cleanupValueRE = regexp.MustCompile(`^[A-Za-z0-9._+/-]+$`)

// cleanupUsable reports whether cleanup honours the entry and can match it:
// git gives only clean paths.
func cleanupUsable(a string) bool {
	entry, ok := cleanupEntry(a)
	return ok && entry == path.Clean(entry)
}

func cleanupIgnoreOption() ConfigOption {
	return ConfigOption{
		Key: "cleanup_ignore", List: true, NotOnInit: true,
		Allowed:  `comma-separated relative paths of letters, digits, ".", "_", "+", "-" and "/", with no empty entry, ".", ".." or absolute path`,
		Typed:    "type paths, comma-separated",
		Question: "Ignored paths that cleanup deletes without asking (a folder ends in \"/\")?",
		valid: func(v string) bool {
			for _, a := range strings.Split(v, ",") {
				// YAML reads a bare null as an empty entry.
				if !cleanupValueRE.MatchString(a) || !cleanupUsable(a) || a == "null" || a == "Null" || a == "NULL" {
					return false
				}
			}
			return true
		},
		resolve: func(n *yaml.Node) (string, string) {
			if n.Kind == yaml.AliasNode {
				n = n.Alias
			}
			// Decoded as the reader does, which drops a null entry.
			var list, use []string
			if err := n.Decode(&list); err != nil {
				return "", ConfigIgnored
			}
			for _, a := range list {
				if cleanupUsable(a) {
					use = append(use, strings.TrimSpace(a))
				}
			}
			invalid := ""
			if len(use) < len(list) || n.Kind == yaml.SequenceNode && len(list) < len(n.Content) {
				invalid = ConfigIgnored
			}
			return strings.Join(use, ","), invalid
		},
	}
}

// listText is the one-line list a comma-separated value is written as.
func listText(value string) string {
	return "[" + strings.Join(strings.Split(value, ","), ", ") + "]"
}

// FindConfigOption returns the option of key, or an error naming what is
// allowed.
func FindConfigOption(key string) (ConfigOption, error) {
	var keys []string
	for _, o := range ConfigOptions {
		if o.Key == key {
			return o, nil
		}
		keys = append(keys, o.Key)
	}
	// A token pasted as the key is not repeated. No key is near 39 characters.
	if githubTokenRE.MatchString(key) || len(key) > 39 {
		return ConfigOption{}, fmt.Errorf("unknown key, not shown because it looks like a token; qrtx config takes %s", strings.Join(keys, ", "))
	}
	if strings.HasPrefix(key, "tracker") {
		return ConfigOption{}, fmt.Errorf("%q is set by `%s tracker setup`; qrtx config takes %s", key, CLIName, strings.Join(keys, ", "))
	}
	return ConfigOption{}, fmt.Errorf("unknown key %q; qrtx config takes %s", key, strings.Join(keys, ", "))
}

// Check returns nil when value may be written for the option.
func (o ConfigOption) Check(value string) error {
	if !o.valid(value) {
		if o.Hidden {
			return fmt.Errorf("%s: %s must be %s; the value is not shown", RepoConfigFile, o.Key, o.Allowed)
		}
		return fmt.Errorf("%s: %s must be %s, not %q", RepoConfigFile, o.Key, o.Allowed, value)
	}
	return nil
}

// readConfigFile returns .sdd.yaml and its top mapping, both nil when there is
// no file.
func readConfigFile(repoRoot string) ([]byte, *yaml.Node, error) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, RepoConfigFile))
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	m, err := topMapping(raw)
	return raw, m, err
}

// pair returns the key and value nodes of name in the mapping m, or nils.
func pair(m *yaml.Node, name string) (key, value *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			return m.Content[i], m.Content[i+1]
		}
	}
	return nil, nil
}

// lookup returns the key and value nodes of an option key written in the file
// itself, or nils. Writes use it: a key that only a `<<` merge supplies has no
// line of its own.
func lookup(m *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	parent, child, nested := strings.Cut(key, ".")
	if !nested {
		return pair(m, key)
	}
	_, block := pair(m, parent)
	return pair(block, child)
}

// effective returns the value node the config reader sees for name, following
// `<<` merges, or nil.
func effective(m *yaml.Node, name string) *yaml.Node {
	if m != nil && m.Kind == yaml.AliasNode {
		m = m.Alias
	}
	if _, v := pair(m, name); v != nil {
		return v
	}
	_, merged := pair(m, "<<")
	if merged == nil {
		return nil
	}
	sources := []*yaml.Node{merged}
	if merged.Kind == yaml.SequenceNode {
		sources = merged.Content
	}
	for _, s := range sources {
		if v := effective(s, name); v != nil {
			return v
		}
	}
	return nil
}

// optionNode is effective for an option key, parent.child included.
func optionNode(m *yaml.Node, key string) *yaml.Node {
	parent, child, nested := strings.Cut(key, ".")
	if !nested {
		return effective(m, key)
	}
	return effective(effective(m, parent), child)
}

// ReadConfigValues returns every option with the value that applies. A file
// the commands cannot load is an error.
func ReadConfigValues(repoRoot string) ([]ConfigValue, error) {
	_, m, err := readConfigFile(repoRoot)
	if err != nil {
		return nil, err
	}
	if _, err := LoadRepoConfig(repoRoot); err != nil {
		return nil, err
	}
	out := make([]ConfigValue, 0, len(ConfigOptions))
	for _, o := range ConfigOptions {
		v := ConfigValue{Key: o.Key, Value: o.Default, Default: o.Default, Source: "default"}
		if n := optionNode(m, o.Key); n != nil {
			v.Source = "file"
			v.Value, v.Invalid = o.resolve(n)
		}
		out = append(out, v)
	}
	return out, nil
}

// UnsetConfigOptions returns the options whose key is not in .sdd.yaml. A
// missing file lists them all.
func UnsetConfigOptions(repoRoot string) ([]ConfigOption, error) {
	_, m, err := readConfigFile(repoRoot)
	if err != nil {
		return nil, err
	}
	var out []ConfigOption
	for _, o := range ConfigOptions {
		if optionNode(m, o.Key) == nil {
			out = append(out, o)
		}
	}
	return out, nil
}

// MissingConfigOptions returns the unset options a refresh asks about.
func MissingConfigOptions(repoRoot string) ([]ConfigOption, error) {
	unset, err := UnsetConfigOptions(repoRoot)
	var out []ConfigOption
	for _, o := range unset {
		if o.AskOnRefresh {
			out = append(out, o)
		}
	}
	return out, err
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

// ConfigAppendable returns nil when .sdd.yaml can be edited line by line and
// read back: one document, a block-style top-level mapping (or no content).
// Otherwise it says why not, and qrtx asks the user to edit it by hand.
func ConfigAppendable(repoRoot string) error {
	raw, m, err := readConfigFile(repoRoot)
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

// SetConfigOption writes an option that is not set yet. It refuses a value the
// option does not allow and a key already present.
func SetConfigOption(repoRoot, key, value string) error {
	o, err := FindConfigOption(key)
	if err != nil {
		return err
	}
	if err := o.Check(value); err != nil {
		return err
	}
	_, m, err := readConfigFile(repoRoot)
	if err != nil {
		return err
	}
	if optionNode(m, key) != nil {
		return fmt.Errorf("%s: %s is already set", RepoConfigFile, key)
	}
	return SetConfigValue(repoRoot, key, value)
}

// CheckConfigValue returns the error SetConfigValue would, writing nothing.
func CheckConfigValue(repoRoot, key, value string) error {
	_, _, err := planSet(repoRoot, key, value)
	return err
}

// SetConfigValue adds or replaces one option in .sdd.yaml, editing only its
// line.
func SetConfigValue(repoRoot, key, value string) error {
	path, next, err := planSet(repoRoot, key, value)
	if err != nil || next == nil {
		return err
	}
	return replaceFile(path, next)
}

// CheckConfigUnset returns the error UnsetConfigValue would, writing nothing.
func CheckConfigUnset(repoRoot, key string) error {
	if _, err := FindConfigOption(key); err != nil {
		return err
	}
	_, raw, m, err := editableConfig(repoRoot)
	if err != nil {
		return err
	}
	_, err = unsetBytes(raw, m, key)
	return err
}

// UnsetConfigValue removes one option's line. It reports false when the key
// was not set.
func UnsetConfigValue(repoRoot, key string) (bool, error) {
	if _, err := FindConfigOption(key); err != nil {
		return false, err
	}
	path, raw, m, err := editableConfig(repoRoot)
	if err != nil {
		return false, err
	}
	next, err := unsetBytes(raw, m, key)
	if err != nil || next == nil {
		return false, err
	}
	return true, replaceFile(path, next)
}

// ConfigEdit sets one option, or unsets it when Value is nil.
type ConfigEdit struct {
	Key   string
	Value *string
}

// EditConfig applies the edits to .sdd.yaml in order and replaces the file
// once. Any edit that is refused leaves the file as it was.
func EditConfig(repoRoot string, edits []ConfigEdit) error {
	for _, e := range edits {
		o, err := FindConfigOption(e.Key)
		if err != nil {
			return err
		}
		if e.Value != nil {
			if err := o.Check(*e.Value); err != nil {
				return err
			}
		}
	}
	path, raw, _, err := editableConfig(repoRoot)
	if err != nil {
		return err
	}
	next := raw
	for _, e := range edits {
		m, err := topMapping(next)
		if err != nil {
			return err
		}
		var edited []byte
		if e.Value == nil {
			edited, err = unsetBytes(next, m, e.Key)
		} else {
			edited, err = setBytes(next, m, e.Key, *e.Value)
		}
		if err != nil {
			return err
		}
		if edited != nil {
			next = edited
		}
	}
	if bytes.Equal(raw, next) {
		return nil
	}
	return replaceFile(path, next)
}

// unsetBytes returns raw without the option's line, or nil when the key is not
// set. m is the top mapping of raw.
func unsetBytes(raw []byte, m *yaml.Node, key string) ([]byte, error) {
	k, v := lookup(m, key)
	if k == nil {
		if optionNode(m, key) != nil {
			return nil, errByHand(key)
		}
		return nil, nil
	}
	if !onKeyLine(raw, k, v, isList(key)) {
		return nil, errByHand(key)
	}
	lines := strings.SplitAfter(string(raw), "\n")
	drop := map[int]bool{k.Line - 1: true}
	if parent, _, nested := strings.Cut(key, "."); nested {
		pk, pv := pair(m, parent)
		if pv.Style&yaml.FlowStyle != 0 {
			return nil, errByHand(key)
		}
		if len(pv.Content) == 2 {
			// The emptied parent goes; a comment on its line stays.
			if pk.LineComment == "" {
				drop[pk.Line-1] = true
			} else {
				eol := lines[pk.Line-1][len(strings.TrimRight(lines[pk.Line-1], "\r\n")):]
				lines[pk.Line-1] = pk.LineComment + eol
			}
		}
	}
	var b strings.Builder
	for i, l := range lines {
		if !drop[i] {
			b.WriteString(l)
		}
	}
	next := []byte(b.String())
	if err := sameBut(raw, next, key, nil); err != nil {
		return nil, err
	}
	return next, nil
}

func errByHand(key string) error {
	return fmt.Errorf("%s: cannot edit %s safely; change it by hand", RepoConfigFile, key)
}

// editableConfig returns the file a write goes to, its bytes and its top
// mapping. A link is followed, but not out of the project.
func editableConfig(repoRoot string) (string, []byte, *yaml.Node, error) {
	path := filepath.Join(repoRoot, RepoConfigFile)
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", nil, nil, fmt.Errorf("%s: %w", RepoConfigFile, err)
		}
		root, err := filepath.EvalSymlinks(repoRoot)
		if err != nil {
			return "", nil, nil, err
		}
		if rel, err := filepath.Rel(root, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", nil, nil, fmt.Errorf("%s links outside the project", RepoConfigFile)
		}
		path = target
	}
	if err := ConfigAppendable(repoRoot); err != nil {
		return "", nil, nil, err
	}
	raw, m, err := readConfigFile(repoRoot)
	return path, raw, m, err
}

// ConfigEditable returns why .sdd.yaml cannot be edited, or nil.
func ConfigEditable(repoRoot string) error {
	_, _, _, err := editableConfig(repoRoot)
	return err
}

// ConfigWritable returns why an unset option cannot be written, or nil.
func ConfigWritable(repoRoot string, o ConfigOption) error {
	sample := o.Default
	if o.Values == nil && o.Check(sample) != nil {
		sample = "off"
	}
	return CheckConfigValue(repoRoot, o.Key, sample)
}

func isList(key string) bool {
	o, err := FindConfigOption(key)
	return err == nil && o.List
}

// onKeyLine reports whether the value sits on its key's line, the only shape
// that is edited: a scalar, or for a list option a whole `[...]` or nothing.
func onKeyLine(raw []byte, k, v *yaml.Node, list bool) bool {
	if list && v.Kind == yaml.SequenceNode {
		lines := strings.Split(string(raw), "\n")
		if v.Line != k.Line || v.Style&yaml.FlowStyle == 0 {
			return false
		}
		// The list ends where the line does, a comment aside.
		line := strings.TrimRight(lines[k.Line-1], "\r")
		if i := strings.LastIndex(line, v.LineComment); v.LineComment != "" && i >= 0 {
			line = line[:i]
		}
		_, rest, _ := strings.Cut(line, ":")
		rest = strings.TrimSpace(rest)
		return strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]")
	}
	if list && v.Tag != "!!null" {
		return false
	}
	if v.Kind != yaml.ScalarNode || v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return false
	}
	return v.Line == k.Line || v.Tag == "!!null"
}

// planSet returns the file to write and its new content, or nil content when
// nothing would change.
func planSet(repoRoot, key, value string) (string, []byte, error) {
	o, err := FindConfigOption(key)
	if err != nil {
		return "", nil, err
	}
	if err := o.Check(value); err != nil {
		return "", nil, err
	}
	if key == "tracker.mirror" {
		// A tracker block, even one holding only mirror, switches the
		// repository's rule off.
		if r, rerr := RuleInForce(repoRoot); rerr == nil && r != nil {
			return "", nil, fmt.Errorf("tracker.mirror would write a tracker block and turn off the rule %s in %s: set mirror in that rule instead", r.Match, r.File)
		}
	}
	path, raw, m, err := editableConfig(repoRoot)
	if err != nil {
		return "", nil, err
	}
	next, err := setBytes(raw, m, key, value)
	if err != nil {
		return "", nil, err
	}
	return path, next, nil
}

// setBytes returns raw with the option set to value, or nil when nothing would
// change. m is the top mapping of raw.
func setBytes(raw []byte, m *yaml.Node, key, value string) ([]byte, error) {
	parent, child, nested := strings.Cut(key, ".")
	k, v := lookup(m, key)
	list := isList(key)
	if list {
		value = listText(value)
	}
	var next []byte
	switch {
	case k != nil:
		if !onKeyLine(raw, k, v, list) {
			return nil, errByHand(key)
		}
		if nested {
			if _, pv := pair(m, parent); pv.Style&yaml.FlowStyle != 0 {
				return nil, errByHand(key)
			}
		}
		next = replaceValue(raw, k, v, value)
	case !nested:
		next = appendLines(raw, key+": "+value+"\n")
	default:
		pk, pv := pair(m, parent)
		switch {
		case pk == nil:
			next = appendLines(raw, parent+":\n  "+child+": "+value+"\n")
		case pv.Kind == yaml.MappingNode && pv.Style&yaml.FlowStyle == 0 && len(pv.Content) > 0:
			next = insertAfter(raw, pk.Line, strings.Repeat(" ", pv.Content[0].Column-1)+child+": "+value)
		case pv.Kind == yaml.ScalarNode && pv.Tag == "!!null" && pv.Value == "":
			next = insertAfter(raw, pk.Line, "  "+child+": "+value)
		default:
			return nil, errByHand(key)
		}
	}
	if bytes.Equal(raw, next) {
		return nil, nil
	}
	if err := sameBut(raw, next, key, &value); err != nil {
		return nil, err
	}
	return next, nil
}

// replaceValue rewrites the key's line with the new value, keeping the key,
// its indentation and a trailing comment.
func replaceValue(raw []byte, k, v *yaml.Node, value string) []byte {
	lines := strings.SplitAfter(string(raw), "\n")
	line := lines[k.Line-1]
	body := strings.TrimRight(line, "\r\n")
	eol := line[len(body):]
	runes := []rune(body)
	start := len(string(runes[:min(k.Column-1, len(runes))]))
	colon := strings.Index(body[start:], ":")
	if colon < 0 {
		return raw
	}
	colon += start
	rest, tail := body[colon+1:], ""
	for _, comment := range []string{v.LineComment, k.LineComment} {
		if i := strings.LastIndex(rest, comment); comment != "" && i >= 0 {
			tail = rest[len(strings.TrimRight(rest[:i], " \t")):]
			break
		}
	}
	lines[k.Line-1] = body[:colon+1] + " " + value + tail + eol
	return []byte(strings.Join(lines, ""))
}

// insertAfter puts text on its own line after line number n.
func insertAfter(raw []byte, n int, text string) []byte {
	eol := lineEnd(raw)
	lines := strings.SplitAfter(string(raw), "\n")
	if !strings.HasSuffix(lines[n-1], "\n") {
		lines[n-1] += eol
	}
	lines[n-1] += text + eol
	return []byte(strings.Join(lines, ""))
}

// lineEnd is the ending the file uses.
func lineEnd(raw []byte) string {
	if bytes.Contains(raw, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// appendLines adds text at the end of the document. A trailing `...` ends it:
// the text goes before, or a reader would never see it.
func appendLines(raw []byte, text string) []byte {
	eol := lineEnd(raw)
	text = strings.ReplaceAll(text, "\n", eol)
	raw = append([]byte{}, raw...)
	if len(raw) > 0 && !bytes.HasSuffix(raw, []byte("\n")) {
		raw = append(raw, eol...)
	}
	if end := bytes.LastIndex(bytes.TrimRight(raw, "\n \t"), []byte("\n...")); end >= 0 && string(bytes.TrimSpace(raw[end:])) == "..." {
		return append(append(append([]byte{}, raw[:end+1]...), text...), raw[end+1:]...)
	}
	return append(raw, text...)
}

// sameBut checks an edit before it is written: the new document parses, key
// reads back as the plain scalar value or, for a list option, the flow list
// value (or is gone, for a nil value) and every other key holds what it held.
func sameBut(old, next []byte, key string, value *string) error {
	m, err := topMapping(next)
	if err != nil {
		return errByHand(key)
	}
	k, v := lookup(m, key)
	if value == nil && k != nil {
		return errByHand(key)
	}
	if value != nil && (v == nil || !readsAs(v, *value, isList(key))) {
		return errByHand(key)
	}
	others := func(raw []byte) (map[string]any, error) {
		out := map[string]any{}
		if err := yaml.Unmarshal(raw, &out); err != nil {
			return nil, err
		}
		parent, child, nested := strings.Cut(key, ".")
		if !nested {
			delete(out, key)
			return out, nil
		}
		if block, ok := out[parent].(map[string]any); ok {
			delete(block, child)
			if len(block) == 0 {
				delete(out, parent)
			}
		} else if out[parent] == nil {
			delete(out, parent)
		}
		return out, nil
	}
	a, errA := others(old)
	b, errB := others(next)
	if errA != nil || errB != nil || (len(a)+len(b) > 0 && !reflect.DeepEqual(a, b)) {
		return errByHand(key)
	}
	return nil
}

// readsAs reports whether the node v holds the written text value.
func readsAs(v *yaml.Node, value string, list bool) bool {
	if !list {
		return v.Kind == yaml.ScalarNode && v.Value == value && v.Style == 0
	}
	var got []string
	return v.Kind == yaml.SequenceNode && v.Style&yaml.FlowStyle != 0 &&
		v.Decode(&got) == nil && "["+strings.Join(got, ", ")+"]" == value
}

// replaceFile writes data over path through a temporary file of its own, so
// two writers never share one.
func replaceFile(path string, data []byte) (err error) {
	mode := os.FileMode(0o644)
	if fi, statErr := os.Stat(path); statErr == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), RepoConfigFile+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	_, werr := tmp.Write(data)
	if err = errors.Join(werr, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
