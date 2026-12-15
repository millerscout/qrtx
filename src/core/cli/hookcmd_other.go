//go:build !windows

package cli

import "io"

// existingHookShim is "" outside Windows: no console window opens there, so
// the hooks call qrtx itself.
func existingHookShim() string { return "" }

// ensureHookShim does nothing outside Windows.
func ensureHookShim(w io.Writer) {}
