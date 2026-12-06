package qrtx

import "testing"

// GORACE reaches a plugin, so a race-built test binary acting as the plugin
// does not sleep at exit (the CI race job relies on it); no other Go runtime
// knob does.
func TestPluginEnvGoRace(t *testing.T) {
	for name, want := range map[string]bool{"GORACE": true, "GODEBUG": false, "GOFLAGS": false} {
		if got := pluginBaseEnv(name); got != want {
			t.Errorf("pluginBaseEnv(%s) = %v, want %v", name, got, want)
		}
	}
}
