package cli

import (
	"errors"
	"io"
)

// Windows keeps the line prompts.
func terminalCapable(io.Writer) bool { return false }

func rawTerminal(io.Writer) (func(), func() (int, int), error) {
	return nil, nil, errors.New("arrow keys are not supported on Windows")
}
