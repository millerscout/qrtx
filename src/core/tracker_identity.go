package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// IdentityFileName is the user-level file that names who "me" is on each
// tracker backend. It sits next to credentials.yaml and is never committed.
const IdentityFileName = "identity.yaml"

// identityPath is $QRTX_IDENTITY, else <user config dir>/qrtx/identity.yaml
// ($XDG_CONFIG_HOME or ~/.config on Unix, %AppData% on Windows).
func identityPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("QRTX_IDENTITY")); p != "" {
		return p, nil
	}
	dir, err := userQrtxDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, IdentityFileName), nil
}

// userQrtxDir is <user config dir>/qrtx: $XDG_CONFIG_HOME or ~/.config on
// Unix, %AppData% on Windows.
func userQrtxDir() (string, error) {
	var dir string
	switch x := os.Getenv("XDG_CONFIG_HOME"); {
	case runtime.GOOS == "windows":
		d, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = d
	case x != "":
		dir = x
	default:
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "qrtx"), nil
}

// identityEnvName is QRTX_ASSIGNEE_<BACKEND>: the backend name upper-cased,
// every other character as an underscore.
func identityEnvName(backend string) string {
	var b strings.Builder
	b.WriteString("QRTX_ASSIGNEE_")
	for _, r := range backend {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// loadIdentities reads the identity file: a map from a backend name, or
// backend@scope, to that backend's stable user id. A missing file holds none.
func loadIdentities(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	out := map[string]string{}
	if len(doc.Content) == 0 {
		return out, nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s:%d: expected keys naming a backend, such as github: <login>", path, m.Line)
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if v.Kind != yaml.ScalarNode || v.Tag != "!!str" || strings.TrimSpace(v.Value) == "" {
			return nil, fmt.Errorf("%s:%d: the value for %q must be a non-empty string", path, v.Line, k.Value)
		}
		if _, dup := out[k.Value]; dup {
			return nil, fmt.Errorf("%s:%d: %q is repeated", path, k.Line, k.Value)
		}
		out[k.Value] = strings.TrimSpace(v.Value)
	}
	return out, nil
}

// Identity returns the user's id on backend at scope: QRTX_ASSIGNEE_<BACKEND>,
// else the file's backend@scope entry, else its backend entry. It returns ""
// when none is set. .sdd.yaml is never read, because it is committed.
func Identity(backend, scope string) (string, error) {
	if v := strings.TrimSpace(os.Getenv(identityEnvName(backend))); v != "" {
		return v, nil
	}
	path, err := identityPath()
	if err != nil {
		return "", nil
	}
	ids, err := loadIdentities(path)
	if err != nil {
		return "", err
	}
	if scope != "" {
		if v, ok := ids[backend+"@"+scope]; ok {
			return v, nil
		}
	}
	return ids[backend], nil
}
