//go:build !windows

package cli

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"
)

// terminalCapable reports whether stdin and stdout are a terminal that can
// move the cursor, and nothing replaced the prompt input.
func terminalCapable(stdout io.Writer) bool {
	out, ok := stdout.(*os.File)
	return ok && promptIn == io.Reader(os.Stdin) &&
		os.Getenv("TERM") != "dumb" && os.Getenv("QRTX_PLAIN") != "1" &&
		term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(out.Fd()))
}

// rawTerminal puts stdin in raw mode until restore is called. A signal that
// ends the process restores it first.
func rawTerminal(out io.Writer) (restore func(), size func() (int, int), err error) {
	in := int(os.Stdin.Fd())
	state, err := term.MakeRaw(in)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read arrow keys from this terminal (%w); set QRTX_PLAIN=1", err)
	}
	signals := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(signals, restoreSignals...)
	go func() {
		select {
		case s := <-signals:
			_ = term.Restore(in, state)
			fmt.Fprintf(out, "\r\n%v\n", errCancelled)
			code := 1
			if n, ok := s.(syscall.Signal); ok {
				code = 128 + int(n)
			}
			os.Exit(code)
		case <-done:
		}
	}()
	restore = func() {
		signal.Stop(signals)
		close(done)
		_ = term.Restore(in, state)
	}
	size = func() (int, int) {
		f, ok := out.(*os.File)
		if ok {
			if w, h, err := term.GetSize(int(f.Fd())); err == nil && w > 0 && h > 0 {
				return w, h
			}
		}
		return 80, 24
	}
	return restore, size, nil
}
