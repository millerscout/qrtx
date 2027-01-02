package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/millerscout/qrtx/src/core"
)

// runConfig is `qrtx config`: show and change the .sdd.yaml options.
func runConfig(args []string, stdout, stderr io.Writer) error {
	sub := "list"
	if len(args) > 0 && args[0] != "--json" {
		sub, args = args[0], args[1:]
	}
	want := map[string]int{"list": 0, "get": 1, "set": 2, "unset": 1, "edit": 0}
	n, known := want[sub]
	asJSON := sub == "list" && len(args) == 1 && args[0] == "--json"
	if asJSON {
		args = nil
	}
	if !known || len(args) != n {
		fmt.Fprintf(stderr, configUsage, qrtx.CLIName)
		return fmt.Errorf("config: unknown or incomplete command")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	switch sub {
	case "list":
		values, err := qrtx.ReadConfigValues(root)
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(stdout).Encode(values)
		}
		w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		for _, v := range values {
			fmt.Fprintf(w, "%s\t%s\t%s\n", v.Key, v.Value, describeSource(v))
		}
		return w.Flush()
	case "get":
		if _, err := qrtx.FindConfigOption(args[0]); err != nil {
			return err
		}
		values, err := qrtx.ReadConfigValues(root)
		if err != nil {
			return err
		}
		for _, v := range values {
			if v.Key == args[0] {
				fmt.Fprintln(stdout, v.Value)
				// stdout stays the value alone, for the caller that passes it on.
				if v.Invalid == qrtx.ConfigIgnored && isListKey(v.Key) {
					fmt.Fprintf(stderr, "note: some %s entries in %s are ignored\n", v.Key, qrtx.RepoConfigFile)
				} else if v.Invalid == qrtx.ConfigIgnored {
					fmt.Fprintf(stderr, "note: the %s value in %s is ignored; %s applies\n", v.Key, qrtx.RepoConfigFile, v.Value)
				}
			}
		}
		return nil
	}
	if isGlobalSkillsRoot(root) {
		return fmt.Errorf("config: %s is %s; run it in a project", root, notProject)
	}
	if sub == "edit" {
		if !wizardCapable(stdout) {
			return fmt.Errorf("config edit: it needs a terminal that can move the cursor; use: %s config set <key> <value>", qrtx.CLIName)
		}
		return configEditWizard(root, stdout)
	}
	if sub == "set" {
		if err := qrtx.SetConfigValue(root, args[0], args[1]); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "set %s: %s in %s\n", args[0], args[1], qrtx.RepoConfigFile)
		return nil
	}
	was, err := qrtx.UnsetConfigValue(root, args[0])
	if err != nil {
		return err
	}
	if !was {
		fmt.Fprintf(stdout, "%s is not set\n", args[0])
		return nil
	}
	fmt.Fprintf(stdout, "unset %s in %s\n", args[0], qrtx.RepoConfigFile)
	return nil
}

func describeSource(v qrtx.ConfigValue) string {
	switch v.Invalid {
	case qrtx.ConfigIgnored:
		if isListKey(v.Key) {
			return "(" + qrtx.RepoConfigFile + "; some entries are ignored)"
		}
		return "(invalid in " + qrtx.RepoConfigFile + "; the default applies)"
	case qrtx.ConfigRefused:
		return "(invalid in " + qrtx.RepoConfigFile + "; refused)"
	}
	if v.Source == "default" {
		return "(default)"
	}
	if v.Default == "" {
		return "(" + qrtx.RepoConfigFile + ")"
	}
	return "(" + qrtx.RepoConfigFile + "; default " + v.Default + ")"
}

func isListKey(key string) bool {
	o, err := qrtx.FindConfigOption(key)
	return err == nil && o.List
}

// setFlags splits `--set key=value` pairs off args.
func setFlags(args []string) (rest []string, pairs [][2]string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		value, joined := strings.CutPrefix(a, "--set=")
		if !joined {
			if a != "--set" {
				rest = append(rest, a)
				continue
			}
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("--set needs key=value")
			}
			i++
			value = args[i]
		}
		k, v, ok := strings.Cut(value, "=")
		if !ok || k == "" || v == "" {
			// Not repeated: it may be a token pasted without its key.
			return nil, nil, fmt.Errorf("--set needs key=value")
		}
		pairs = append(pairs, [2]string{k, v})
	}
	return rest, pairs, nil
}
