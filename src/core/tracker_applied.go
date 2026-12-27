package qrtx

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
)

// A hand edit is a tracker block that names another place than the one setup
// recorded in tracker.applied. While there is one, every tracker write is
// refused; reads keep working.

// blockWrites counts the tracker blocks this process wrote, so that a cached
// check is made again after one.
var blockWrites atomic.Int64

type handEditCache struct {
	done bool
	at   int64
	err  error
}

// checkHandEdit is detectHandEdit, asked once per Tracker until this process
// writes a tracker block.
func (t *Tracker) checkHandEdit() error {
	now := blockWrites.Load()
	if !t.guard.done || t.guard.at != now {
		t.guard = handEditCache{done: true, at: now, err: detectHandEdit(t.Root)}
	}
	return t.guard.err
}

// detectHandEdit returns why writes are refused when repoRoot's tracker block
// was edited by hand, and nil otherwise. A repository without tracker.applied
// is not checked, and neither is a host tracker. It starts a plugin only when
// the block's config differs from the applied one. Its error carries no adapter
// code, so a refused write stays queued.
func detectHandEdit(repoRoot string) error {
	if hostTracker != nil {
		return nil
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return nil // the commands that read the block report it
	}
	block, applied := cfg.Tracker, cfg.Tracker.Applied
	if applied == nil {
		return nil
	}
	backend := backendName(block)
	was := backendName(TrackerConfig{Backend: applied.Backend})
	if backend == was && sameConfig(block.Config, applied.Config) {
		return nil
	}
	// An older qrtx records the place it leaves and keeps applied as it was.
	for i := max(applied.PreviousCount, 0); i < len(block.Previous); i++ {
		p := block.Previous[i]
		if strings.TrimSpace(p.Backend) == was && (p.Scope == "" || applied.Scope == "" || p.Scope == applied.Scope) {
			return nil
		}
	}
	scope, why := "", ""
	if backend != fileBackendName {
		var serr error
		scope, serr = placeOf(repoRoot, block)
		if serr != nil {
			why = fmt.Sprintf(" (the new place could not be read: %v)", serr)
		}
	}
	if backend == was && why == "" && (scope == "" || scope == applied.Scope) {
		return nil
	}
	return fmt.Errorf("%s: the tracker block was edited by hand: setup applied %s, the block now names %s%s; writes are refused until you run `%s tracker setup`",
		RepoConfigFile, formatPlace(was, applied.Scope), formatPlace(backend, scope), why, CLIName)
}

// appliedConfig is block as setup last applied it.
func appliedConfig(block TrackerConfig) TrackerConfig {
	a := block.Applied
	c := TrackerConfig{Backend: a.Backend, Config: a.Config, Previous: block.Previous}
	if backendName(block) == backendName(c) {
		c.StatusMap, c.Timeout, c.Comments, c.Mirror = block.StatusMap, block.Timeout, block.Comments, block.Mirror
		c.ReviewStatus, c.AutoCard = block.ReviewStatus, block.AutoCard
	}
	// Off stays off whichever place was applied.
	c.AutoLand = block.AutoLand
	return c
}

// sameConfig compares two tracker.config maps as a plugin would read them:
// scalars by their text (12, 12.0 and "12" are equal), maps by key, lists in
// order, and a null value as an absent key.
func sameConfig(a, b map[string]any) bool {
	text := func(m map[string]any) string {
		if m == nil {
			m = map[string]any{}
		}
		out, err := json.Marshal(normalizeConfig(m))
		if err != nil {
			return fmt.Sprint(m)
		}
		return string(out)
	}
	return text(a) == text(b)
}

func normalizeConfig(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			if val != nil {
				out[k] = normalizeConfig(val)
			}
		}
		return out
	case map[any]any:
		m := map[string]any{}
		for k, val := range x {
			m[fmt.Sprint(k)] = val
		}
		return normalizeConfig(m)
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeConfig(val)
		}
		return out
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 32)
	default:
		return fmt.Sprint(x)
	}
}
