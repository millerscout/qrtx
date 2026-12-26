package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// TrackerPlacesFileName is the user-level file of the places qrtx resolved for
// repositories a trackers.yaml rule covers. It sits beside that file and only
// qrtx writes it.
const TrackerPlacesFileName = "tracker-places.json"

// TrackerPlace is the place one repository uses.
type TrackerPlace struct {
	Backend string `json:"backend"`
	URL     string `json:"url"`
	Parent  string `json:"parent"`
	ID      string `json:"id"`
	Name    string `json:"name"`
}

// trackerPlaces maps a repository's lower-cased name to its place.
type trackerPlaces map[string]TrackerPlace

func placeKey(repo string) string { return strings.ToLower(repo) }

func normalizeTrackerURL(u string) string { return strings.TrimRight(strings.TrimSpace(u), "/") }

// holder is the other repository that uses p's project, or "".
func (m trackerPlaces) holder(p TrackerPlace, repo string) string {
	var out []string
	for name, o := range m {
		if name != placeKey(repo) && o.Backend == p.Backend && o.URL == p.URL && o.ID == p.ID {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func trackerPlacesPath() (string, error) {
	p, err := trackerDefaultsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), TrackerPlacesFileName), nil
}

func loadTrackerPlaces(path string) (trackerPlaces, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return trackerPlaces{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Places trackerPlaces `json:"places"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	if doc.Places == nil {
		doc.Places = trackerPlaces{}
	}
	return doc.Places, nil
}

// writeUserFile replaces path with data at mode 0600, in a 0700 directory.
func writeUserFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".qrtx-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func saveTrackerPlaces(path string, m trackerPlaces) error {
	b, err := json.MarshalIndent(map[string]any{"places": m}, "", "  ")
	if err != nil {
		return err
	}
	return writeUserFile(path, append(b, '\n'))
}

// placesLockWait covers a resolve: two ensure_place calls at the longest
// timeout a rule is likely to set.
const placesLockWait = 5 * time.Minute

// lockTrackerPlaces serialises changes to the places file on this machine. The
// lock is the operating system's, so a process that dies releases it.
func lockTrackerPlaces(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return lockWithin(path+".lock", placesLockWait)
}
