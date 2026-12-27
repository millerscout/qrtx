package qrtx

import (
	"encoding/json"
	"fmt"
	"strings"
)

func configString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

// needsPlace reports whether the rule names a workspace to find or create each
// repository's project in, rather than one fixed place.
func (r *trackerRule) needsPlace() bool {
	return configString(r.Config, "workspace") != "" && configString(r.Config, "project") == ""
}

// forgetHint names the command that drops a repository's stored place.
func forgetHint(repo string) string {
	return "`qrtx tracker setup --global --forget " + repo + "`"
}

// checkStored refuses a stored place that the rule no longer points at: it is
// never replaced without the person asking.
func (r *trackerRule) checkStored(repo string, p TrackerPlace) error {
	url, parent := normalizeTrackerURL(configString(r.Config, "url")), configString(r.Config, "workspace")
	if p.Backend == r.Backend && p.URL == url && p.Parent == parent {
		return nil
	}
	return fmt.Errorf("%s uses project %q (%s) on %s workspace %s, but the rule %s in %s now points at %s workspace %s; run %s to resolve it again",
		repo, p.Name, p.ID, p.URL, p.Parent, r.Match, r.file, url, parent, forgetHint(repo))
}

// resolveRulePlace gives e, built from rule, the project of the repository at
// root: the stored one, else one the plugin finds or creates, which is then
// stored. It runs before e's first plugin call.
func resolveRulePlace(root string, rule *trackerRule, e *execTracker) error {
	repo, ok := originRepo(root)
	if !ok {
		return fmt.Errorf("the repository has no origin remote")
	}
	file, err := trackerPlacesPath()
	if err != nil {
		return err
	}
	places, err := loadTrackerPlaces(file)
	if err != nil {
		return err
	}
	stored, ok := places[placeKey(repo)]
	// A hook only reads: finding or creating a project is left to a command.
	if !ok && e.bound != nil {
		return fmt.Errorf("no project for %s is stored yet; a %s tracker command finds or creates it", repo, CLIName)
	}
	if !ok {
		unlock, err := lockTrackerPlaces(file)
		if err != nil {
			return err
		}
		defer unlock()
		if places, err = loadTrackerPlaces(file); err != nil {
			return err
		}
		if stored, ok = places[placeKey(repo)]; !ok {
			if stored, err = ensureRulePlace(repo, rule, e, places); err != nil {
				return fmt.Errorf("no project for %s at %s yet (nothing was stored): %w", repo, configString(rule.Config, "url"), err)
			}
			places[placeKey(repo)] = stored
			if err := saveTrackerPlaces(file, places); err != nil {
				return err
			}
		}
	}
	if err := rule.checkStored(repo, stored); err != nil {
		return err
	}
	return e.usePlace(repo, stored.ID)
}

// usePlace sets config.project for every later call.
func (e *execTracker) usePlace(repo, id string) error {
	m := map[string]any{}
	if len(e.config) > 0 {
		if err := json.Unmarshal(e.config, &m); err != nil {
			return err
		}
	}
	m["project"] = id
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	e.config, e.placeID, e.placeRepo = b, id, repo
	return nil
}

// ensureRulePlace asks the plugin for the project named after repo, and for
// <owner>/<name> when another repository holds that one.
func ensureRulePlace(repo string, rule *trackerRule, e *execTracker, places trackerPlaces) (TrackerPlace, error) {
	probe := &execTracker{name: e.name, config: e.config, timeout: e.timeout, stderr: e.stderr}
	caps, err := probe.Capabilities()
	if err != nil {
		return TrackerPlace{}, err
	}
	if !caps.Has(OpEnsurePlace) {
		return TrackerPlace{}, probe.fail(OpEnsurePlace, &AdapterError{Code: ErrCodeUnsupported,
			Message: probe.bin() + " cannot find or create a project; run `qrtx plugin update`"})
	}
	parts := strings.Split(repo, "/")
	names := []string{parts[len(parts)-1]}
	if len(parts) > 1 {
		names = append(names, strings.Join(parts[len(parts)-2:], "/"))
	}
	holder := ""
	for _, name := range names {
		var got Place
		if err := probe.call(OpEnsurePlace, EnsurePlaceArgs{Name: name, Parent: configString(rule.Config, "workspace")}, &got); err != nil {
			return TrackerPlace{}, err
		}
		if got.ID == "" {
			return TrackerPlace{}, probe.fail(OpEnsurePlace, &AdapterError{Code: ErrCodeUnavailable, Message: "the result has no id"})
		}
		p := TrackerPlace{Backend: rule.Backend, URL: normalizeTrackerURL(configString(rule.Config, "url")),
			Parent: configString(rule.Config, "workspace"), ID: got.ID, Name: name}
		if holder = places.holder(p, repo); holder == "" {
			return p, nil
		}
	}
	return TrackerPlace{}, fmt.Errorf("every project name for this repository is in use (%s holds the last one)", holder)
}

// unresolvedPlaceError refuses a queued write for a repository whose rule's
// project is not known: a write with no place would later go to whichever one
// is resolved.
func unresolvedPlaceError(repoRoot, backend string) error {
	rule, err := ruleFor(repoRoot)
	if err != nil || rule == nil || rule.Backend != backend || !rule.needsPlace() {
		return err
	}
	return fmt.Errorf("the %s project of this repository could not be read, so nothing was queued; `qrtx tracker check` says why", backend)
}
