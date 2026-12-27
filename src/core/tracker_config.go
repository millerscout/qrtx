package qrtx

import (
	"errors"
	"fmt"
	"strings"
)

// trackerSettings is a validated tracker block with defaults applied.
type trackerSettings struct {
	Backend   string
	Config    map[string]any
	StatusMap map[string]string
	Comments  string
	Mirror    string
	Timeout   int
	Previous  []PreviousTracker
	// ReviewStatus is the native status between apply and merge; "" is off.
	ReviewStatus string
	// AutoCard is whether propose creates a card for a change with none.
	AutoCard bool
	// AutoLand is false when tracker.auto_land turns auto-land off.
	AutoLand bool
	// Rule is set when the settings come from a trackers.yaml rule.
	Rule *trackerRule
}

// validateTrackerConfig checks the tracker block when a command resolves a
// backend. LoadRepoConfig never calls it, so other commands keep working.
func validateTrackerConfig(c TrackerConfig) (trackerSettings, error) {
	s := trackerSettings{
		Backend:   strings.TrimSpace(c.Backend),
		Config:    c.Config,
		StatusMap: c.StatusMap,
		Comments:  strings.TrimSpace(c.Comments),
		Mirror:    strings.TrimSpace(c.Mirror),
		Timeout:   c.Timeout,
		Previous:  c.Previous,

		ReviewStatus: strings.TrimSpace(c.ReviewStatus),
	}
	if s.Backend == "" {
		s.Backend = fileBackendName
	}
	// Cards are created on hosted trackers only; the file backend is the repo's
	// own backlog and gets none unless asked.
	s.AutoCard = s.Backend != fileBackendName
	if c.AutoCard != nil {
		s.AutoCard = *c.AutoCard
	}
	s.AutoLand = c.AutoLand == nil || *c.AutoLand
	if err := checkBackendName(s.Backend); err != nil {
		return s, fmt.Errorf("%s tracker.backend: %w", RepoConfigFile, err)
	}
	// A GitHub issue is open or closed (plus a started label): it has no status
	// to hold a review stage, and its transition ignores the name, so the move
	// would silently be "started". Refuse it instead.
	if s.Backend == githubBackendName && s.ReviewStatus != "" {
		return s, fmt.Errorf("%s tracker.review_status %q: GitHub issues have no review status; remove it (the card goes to started, then closed)", RepoConfigFile, s.ReviewStatus)
	}
	switch s.Mirror {
	case "":
		s.Mirror = mirrorChange
	case mirrorChange, mirrorPhases:
	default:
		return s, fmt.Errorf("%s tracker.mirror %q: use change or phases", RepoConfigFile, s.Mirror)
	}
	switch s.Comments {
	case "":
		s.Comments = "summary"
	case "summary", "minimal", "off":
	default:
		return s, fmt.Errorf("%s tracker.comments %q: use summary, minimal or off", RepoConfigFile, s.Comments)
	}
	for k := range s.StatusMap {
		if !ValidCategory(k) {
			return s, fmt.Errorf("%s tracker.status_map key %q is not one of %v", RepoConfigFile, k, StatusCategories)
		}
	}
	if s.Timeout <= 0 {
		s.Timeout = 30
	}
	for i, p := range s.Previous {
		if err := checkBackendName(strings.TrimSpace(p.Backend)); err != nil {
			return s, fmt.Errorf("%s tracker.previous[%d].backend: %w", RepoConfigFile, i, err)
		}
		switch p.Mode {
		case MigrateCopy, MigrateKeep, MigrateNone:
		default:
			return s, fmt.Errorf("%s tracker.previous[%d].mode %q: use copy, keep or none", RepoConfigFile, i, p.Mode)
		}
	}
	return s, nil
}

// validateTrackerBlock is validateTrackerConfig for a block read from
// elsewhere: at stands where an error would name .sdd.yaml tracker.
func validateTrackerBlock(c TrackerConfig, at string) (trackerSettings, error) {
	s, err := validateTrackerConfig(c)
	if err != nil {
		err = errors.New(strings.Replace(err.Error(), RepoConfigFile+" tracker.", at, 1))
	}
	return s, err
}

// loadTrackerSettings reads the tracker settings: the .sdd.yaml tracker block,
// or for a repository without one the trackers.yaml rule its origin matches.
// The returned RepoConfig is .sdd.yaml as written, never the rule.
func loadTrackerSettings(repoRoot string) (trackerSettings, RepoConfig, error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return trackerSettings{}, cfg, err
	}
	rule, err := ruleFor(repoRoot)
	if err != nil {
		return trackerSettings{}, cfg, err
	}
	if rule != nil {
		s, err := validateTrackerBlock(rule.block(), rule.file+": ")
		s.Rule = rule
		return s, cfg, err
	}
	s, err := validateTrackerConfig(cfg.Tracker)
	return s, cfg, err
}

// fileBackendName is the built-in backend over sdd/issues.jsonl.
const fileBackendName = "file"

// githubBackendName is the backend whose issues cannot hold a review status.
const githubBackendName = "github"
