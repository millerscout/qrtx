package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/millerscout/qrtx/src/core"
)

var secretNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

func validSecretName(name string) bool { return secretNameRE.MatchString(name) }

// maxSecretBytes bounds a value read from stdin.
const maxSecretBytes = 64 << 10

// trackerSecret is `qrtx tracker secret set|clear <name>`: it keeps the key a
// token_keychain binding names in the OS keychain. The value is read from a
// hidden prompt, or from stdin when it is not a terminal, and never from a
// flag (Rule 8: a key is not on a command line). It prints the name, never
// the value.
func trackerSecret(args []string, stdout io.Writer) error {
	const usage = "usage: qrtx tracker secret set <name> (the value on a hidden prompt, or on stdin) | clear <name>"
	if len(args) != 2 {
		return fmt.Errorf("tracker secret: %s", usage)
	}
	op, name := args[0], args[1]
	if strings.HasPrefix(name, "-") || strings.HasPrefix(op, "-") {
		return fmt.Errorf("tracker secret: unknown flag %q: the value is never a flag; %s", firstFlag(args), usage)
	}
	if !validSecretName(name) {
		return fmt.Errorf("tracker secret: %q is not a name (letters, digits, . _ -)", name)
	}
	switch op {
	case "set":
		value, err := readSecretValue(stdout, "Value for "+name+" (hidden): ")
		if err != nil {
			return fmt.Errorf("tracker secret: %w", err)
		}
		if err := qrtx.SetCredentialSecret(name, value); err != nil {
			return fmt.Errorf("tracker secret: could not store %s in the OS keychain: %w; on a machine with no keychain use token_command or a mounted file (docs/secrets.md)", name, err)
		}
		fmt.Fprintf(stdout, "stored the key %s in the OS keychain; bind it with `qrtx tracker setup <backend> --token-keychain %s`\n", name, name)
		return nil
	case "clear":
		had, err := qrtx.ClearCredentialSecret(name)
		if err != nil {
			return fmt.Errorf("tracker secret: %w", err)
		}
		if !had {
			fmt.Fprintf(stdout, "%s was not set\n", name)
			return nil
		}
		fmt.Fprintf(stdout, "removed the key %s from the OS keychain\n", name)
		return nil
	}
	return fmt.Errorf("tracker secret: unknown subcommand %q; %s", op, usage)
}

func firstFlag(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

// readSecretValue reads one value: from stdin when it is not a terminal, else
// from a prompt with the echo turned off.
func readSecretValue(stdout io.Writer, prompt string) (string, error) {
	if !isTerminal() {
		raw, err := io.ReadAll(io.LimitReader(promptIn, maxSecretBytes+1))
		if err != nil {
			return "", err
		}
		if len(raw) > maxSecretBytes {
			return "", errors.New("the value is longer than 64 KiB")
		}
		v := strings.TrimSpace(string(raw))
		if v == "" {
			return "", errors.New("no value on stdin")
		}
		return v, nil
	}
	return hiddenLine(stdout, prompt)
}

// hiddenLine prompts and reads a line with the terminal's echo off (stty, so
// qrtx takes no terminal dependency). Where that fails, it says to pipe the
// value instead of reading it in the clear.
func hiddenLine(stdout io.Writer, prompt string) (string, error) {
	off := exec.Command("stty", "-echo")
	off.Stdin = os.Stdin
	if err := off.Run(); err != nil {
		return "", errors.New("cannot turn the terminal echo off here; pipe the value on stdin instead")
	}
	defer func() {
		on := exec.Command("stty", "echo")
		on.Stdin = os.Stdin
		_ = on.Run()
		fmt.Fprintln(stdout)
	}()
	fmt.Fprint(stdout, prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no value entered")
	}
	v := strings.TrimSpace(line)
	if v == "" {
		return "", errors.New("no value entered")
	}
	return v, nil
}
