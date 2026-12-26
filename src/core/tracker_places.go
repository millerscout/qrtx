package qrtx

import (
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
)

// Place is one place (project, board) a backend credential can reach.
type Place = tracker.Place

// PluginListsPlaces reports whether the qrtx-tracker-<name> plugin declares
// list_places, and so can feed a picker. A plugin that cannot be started or
// does not answer capabilities reports false with the reason.
func PluginListsPlaces(name string, config map[string]any, timeout time.Duration) (bool, error) {
	e, err := newExecTracker(name, config, timeout)
	if err != nil {
		return false, err
	}
	caps, err := e.Capabilities()
	if err != nil {
		return false, err
	}
	return caps.Has(OpListPlaces), nil
}

// ListPlaces asks the qrtx-tracker-<name> plugin for the places its credential
// reaches. config names the server but no place yet. Only `tracker setup`
// calls it, and the plugin must declare list_places. The credential is
// resolved as for any other op.
func ListPlaces(name string, config map[string]any, timeout time.Duration) ([]Place, error) {
	return listFrom(OpListPlaces, name, config, timeout)
}

// ListParents is ListPlaces for what places are made inside, such as Kaneo's
// workspaces. A plugin that does not declare list_parents is refused.
func ListParents(name string, config map[string]any, timeout time.Duration) ([]Place, error) {
	e, err := newExecTracker(name, config, timeout)
	if err != nil {
		return nil, err
	}
	caps, err := e.Capabilities()
	if err != nil {
		return nil, err
	}
	if !caps.Has(OpListParents) {
		return nil, e.fail(OpListParents, &AdapterError{Code: ErrCodeUnsupported,
			Message: e.bin() + " cannot list workspaces; run `qrtx plugin update`"})
	}
	return listFrom(OpListParents, name, config, timeout)
}

func listFrom(op, name string, config map[string]any, timeout time.Duration) ([]Place, error) {
	e, err := newExecTracker(name, config, timeout)
	if err != nil {
		return nil, err
	}
	var out struct {
		Places []Place `json:"places"`
	}
	if err := e.call(op, struct{}{}, &out); err != nil {
		return nil, err
	}
	return out.Places, nil
}
