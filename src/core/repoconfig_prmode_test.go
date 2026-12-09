package qrtx

import "testing"

func TestResolvePRMode(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		bad      bool
	}{
		{"", PRModeChange, false},
		{"change", PRModeChange, false},
		{" phase ", PRModePhase, false},
		{"per-phase", PRModeChange, true},
	} {
		got, err := RepoConfig{PRMode: tc.in}.ResolvePRMode()
		if (err != nil) != tc.bad || got != tc.want {
			t.Errorf("pr_mode %q: got %q, err %v", tc.in, got, err)
		}
	}
}
