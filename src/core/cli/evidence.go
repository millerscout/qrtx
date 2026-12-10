package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/millerscout/qrtx/src/core"
)

const evidenceUsage = "Usage: %[1]s evidence record --change <slug> --scenario S<n>[,S<m>] [--line V<n>.<n>] -- <command>\n" +
	"       %[1]s evidence attach --change <slug> --scenario S<n> --file <image> [--note <text>]\n" +
	"       %[1]s evidence list [--change <slug>] [--json]\n" +
	"  record runs the command, streams its output and stores none of it, and writes\n" +
	"  sdd/changes/<slug>/evidence/S<n>.json for each scenario: the command, exit status, base commit,\n" +
	"  and pass or fail. It exits non-zero when the command fails. A leading NAME=value has its value\n" +
	"  replaced by <value>; pass a credential by reference, never in the command.\n" +
	"  attach copies a PNG, JPEG, GIF or WebP file (2 MiB at most, evidence_max_bytes in .sdd.yaml) next to\n" +
	"  the scenario's evidence. Review the image first: it is committed as it is.\n" +
	"  list shows each scenario's result, whether its text changed since (stale) and its screenshots, for\n" +
	"  every active change or for the one named, which may be archived.\n"

func runEvidence(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, evidenceUsage, qrtx.CLIName)
		return fmt.Errorf("missing evidence subcommand")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	switch args[0] {
	case "record":
		return evidenceRecord(root, args[1:], stdout, stderr)
	case "attach":
		return evidenceAttach(root, args[1:], stdout)
	case "list":
		return evidenceList(root, args[1:], stdout)
	default:
		fmt.Fprintf(stderr, evidenceUsage, qrtx.CLIName)
		return fmt.Errorf("unknown evidence subcommand %q", args[0])
	}
}

// evidenceFlags reads --name value pairs (and the listed boolean flags) from
// args, and returns what is left after a bare "--".
func evidenceFlags(args []string, bools ...string) (vals map[string]string, set map[string]bool, rest []string, err error) {
	vals, set = map[string]string{}, map[string]bool{}
	isBool := map[string]bool{}
	for _, b := range bools {
		isBool[b] = true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return vals, set, args[i+1:], nil
		case isBool[a]:
			set[a] = true
		case strings.HasPrefix(a, "--"):
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("%s needs a value", a)
			}
			i++
			if _, dup := vals[a]; dup {
				return nil, nil, nil, fmt.Errorf("%s is given twice; join scenario ids with commas, for example S1,S2", a)
			}
			vals[a] = args[i]
		default:
			return nil, nil, nil, fmt.Errorf("unexpected argument %q", a)
		}
	}
	return vals, set, nil, nil
}

func evidenceRecord(root string, args []string, stdout, stderr io.Writer) error {
	vals, _, rest, err := evidenceFlags(args)
	if err != nil {
		return fmt.Errorf("evidence record: %w", err)
	}
	for f := range vals {
		if f != "--change" && f != "--scenario" && f != "--line" {
			return fmt.Errorf("evidence record: unknown flag %s", f)
		}
	}
	if vals["--change"] == "" || vals["--scenario"] == "" {
		return fmt.Errorf("evidence record: pass --change <slug> and --scenario S<n>")
	}
	exit, err := qrtx.RecordEvidence(root, vals["--change"], vals["--scenario"], shellJoin(rest), vals["--line"], stdout, stderr)
	if err != nil {
		return fmt.Errorf("evidence record: %w", err)
	}
	if exit != 0 {
		return fmt.Errorf("evidence record: the command exited %d; recorded as fail for %s", exit, vals["--scenario"])
	}
	_, _ = fmt.Fprintf(stdout, "evidence: %s recorded as pass for %s\n", vals["--change"], vals["--scenario"])
	return nil
}

func evidenceAttach(root string, args []string, stdout io.Writer) error {
	vals, _, rest, err := evidenceFlags(args)
	if err != nil {
		return fmt.Errorf("evidence attach: %w", err)
	}
	if len(rest) > 0 {
		return fmt.Errorf("evidence attach: unexpected arguments after --")
	}
	for f := range vals {
		if f != "--change" && f != "--scenario" && f != "--file" && f != "--note" {
			return fmt.Errorf("evidence attach: unknown flag %s", f)
		}
	}
	if vals["--change"] == "" || vals["--scenario"] == "" || vals["--file"] == "" {
		return fmt.Errorf("evidence attach: pass --change <slug>, --scenario S<n> and --file <image>")
	}
	rel, err := qrtx.AttachEvidence(root, vals["--change"], vals["--scenario"], vals["--file"], vals["--note"])
	if err != nil {
		return fmt.Errorf("evidence attach: %w", err)
	}
	_, _ = fmt.Fprintf(stdout, "evidence: attached %s to %s/%s\n", rel, vals["--change"], vals["--scenario"])
	return nil
}

func evidenceList(root string, args []string, stdout io.Writer) error {
	vals, set, rest, err := evidenceFlags(args, "--json")
	if err != nil {
		return fmt.Errorf("evidence list: %w", err)
	}
	if len(rest) > 0 {
		return fmt.Errorf("evidence list: unexpected arguments after --")
	}
	for f := range vals {
		if f != "--change" {
			return fmt.Errorf("evidence list: unknown flag %s", f)
		}
	}
	slugs := []string{}
	if s, named := vals["--change"]; named {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("evidence list: --change needs a change slug")
		}
		slugs = append(slugs, s)
	} else if slugs, err = qrtx.ListChanges(root); err != nil {
		return err
	}
	all := []qrtx.EvidenceStatus{}
	for _, slug := range slugs {
		sts, err := qrtx.ListEvidence(root, slug)
		if err != nil {
			return fmt.Errorf("evidence list: %w", err)
		}
		all = append(all, sts...)
	}
	if set["--json"] {
		out, err := json.MarshalIndent(qrtx.EvidenceList{Schema: qrtx.EvidenceListSchema, Version: 1, Evidence: all}, "", "  ")
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(stdout, string(out))
		return nil
	}
	for _, st := range all {
		flags := ""
		if st.Stale {
			flags += "  stale"
		}
		if n := len(st.Attachments); n > 0 {
			flags += fmt.Sprintf("  screenshots=%d", n)
		}
		if st.Unreadable != "" {
			flags += "  unreadable: " + st.Unreadable
		}
		_, _ = fmt.Fprintf(stdout, "%s  %s%s\n", st.Key, st.Result, flags)
	}
	return nil
}

// shellJoin turns the words after "--" into one shell command. A single word is
// taken as the whole command line, so `-- "go test ./x"` works; several words
// are quoted where they need it.
func shellJoin(words []string) string {
	if len(words) == 1 {
		return words[0]
	}
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = shellQuote(w)
	}
	return strings.Join(out, " ")
}

func shellQuote(w string) string {
	if w != "" && strings.Trim(w, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@%+=:,./-") == "" {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}
