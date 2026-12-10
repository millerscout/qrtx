package qrtx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultWorkspaceLockFile is where a repository keeps the shared rules
	// of its workspace when `workspace.lock` names no other file.
	DefaultWorkspaceLockFile = "sdd/workspace-constitution.lock.md"
	// DefaultWorkspaceName prefixes the shared rules when `workspace.name` is empty.
	DefaultWorkspaceName = "W"
	// DefaultWorkspaceMaxAge is how old a lock with a header may be before it is stale.
	DefaultWorkspaceMaxAge = 30 * 24 * time.Hour

	workspaceLockMarker = "<!-- qrtx-workspace-lock:"
)

// Lock states. A lock with no header is a hand-kept file: it is never
// checked, so it never warns.
const (
	LockOK      = "ok"
	LockMissing = "missing"
	// LockUnreadable is a lock that exists but cannot be read: a directory, or
	// a link that leaves the repository.
	LockUnreadable = "unreadable"
	LockModified   = "modified"
	LockStale      = "stale"
	LockUnchecked  = "unchecked"
)

// WorkspaceLock is a parsed lock file. The first line may be a header, an
// HTML comment of key=value pairs written by the tool that manages the lock:
//
//	<!-- qrtx-workspace-lock: name=acme hub=github.com/acme/hub commit=abc123 sha256=<hex of body> fetched=2026-12-09T10:00:00Z -->
//
// The body is everything after that line (the whole file without a header).
type WorkspaceLock struct {
	HasHeader bool
	Name      string
	Hub       string
	Commit    string
	SHA256    string
	Fetched   time.Time
	Body      string
}

// ParseWorkspaceLock splits a lock file into its header and body.
func ParseWorkspaceLock(raw string) WorkspaceLock {
	first, rest, _ := strings.Cut(raw, "\n")
	first = strings.TrimSpace(first)
	if !strings.HasPrefix(first, workspaceLockMarker) || !strings.HasSuffix(first, "-->") {
		return WorkspaceLock{Body: raw}
	}
	lock := WorkspaceLock{HasHeader: true, Body: rest}
	pairs := strings.TrimSuffix(strings.TrimPrefix(first, workspaceLockMarker), "-->")
	for _, field := range strings.Fields(pairs) {
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		switch k {
		case "name":
			lock.Name = v
		case "hub":
			lock.Hub = v
		case "commit":
			lock.Commit = v
		case "sha256":
			lock.SHA256 = strings.ToLower(v)
		case "fetched":
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				lock.Fetched = t
			}
		}
	}
	return lock
}

// WorkspaceLockInfo is the state of a repository's lock file.
type WorkspaceLockInfo struct {
	// Path is the lock file, repository-relative.
	Path string
	// State is one of the Lock constants.
	State string
	// Message says what is wrong; empty for ok and unchecked.
	Message string
}

// WorkspaceLockStatus reports the state of the lock file of the repository's
// workspace. It returns false when .sdd.yaml has no `workspace:` block. It
// reads no network and no licence: only .sdd.yaml and the lock file.
func WorkspaceLockStatus(repoRoot string, now time.Time) (WorkspaceLockInfo, bool, error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return WorkspaceLockInfo{}, false, err
	}
	if cfg.Workspace == nil {
		return WorkspaceLockInfo{}, false, nil
	}
	rel := filepath.ToSlash(cfg.Workspace.Lock)
	info := WorkspaceLockInfo{Path: rel}
	raw, err := readWorkspaceLock(repoRoot, cfg.Workspace.Lock)
	if errors.Is(err, os.ErrNotExist) {
		info.State = LockMissing
		info.Message = fmt.Sprintf("workspace lock %s is missing, but %s sets `workspace:`; write it by hand or refresh it with the tool that manages it", rel, RepoConfigFile)
		return info, true, nil
	}
	if err != nil {
		info.State = LockUnreadable
		info.Message = fmt.Sprintf("workspace lock %s cannot be read: %v", rel, err)
		return info, true, nil
	}
	lock := ParseWorkspaceLock(string(raw))
	if !lock.HasHeader {
		info.State = LockUnchecked
		return info, true, nil
	}
	if lock.SHA256 != "" {
		sum := sha256.Sum256([]byte(lock.Body))
		if hex.EncodeToString(sum[:]) != lock.SHA256 {
			info.State = LockModified
			info.Message = fmt.Sprintf("workspace lock %s edited by hand: its body no longer matches the hash in its header", rel)
			return info, true, nil
		}
	}
	maxAge, _ := time.ParseDuration(cfg.Workspace.MaxAge)
	if !lock.Fetched.IsZero() && now.Sub(lock.Fetched) > maxAge {
		info.State = LockStale
		info.Message = fmt.Sprintf("workspace lock %s is stale: fetched %d days ago, max_age is %s", rel, int(now.Sub(lock.Fetched).Hours()/24), cfg.Workspace.MaxAge)
		return info, true, nil
	}
	info.State = LockOK
	return info, true, nil
}

// WorkspaceLockWarnings returns the warning lines a command prints for the
// repository's lock: one for a missing, edited or stale lock, none otherwise.
// A broken `.sdd.yaml` is not a warning here; the command reports it itself.
func WorkspaceLockWarnings(repoRoot string, now time.Time) []string {
	info, declared, err := WorkspaceLockStatus(repoRoot, now)
	if err != nil || !declared || info.Message == "" {
		return nil
	}
	return []string{info.Message}
}

// loadWorkspaceDoc returns the lock file as a constitution document whose
// rules carry the workspace name as a prefix, or nil when the repository has
// no workspace or its lock file is missing.
func loadWorkspaceDoc(repoRoot string) (*ConstitutionDoc, error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return nil, err
	}
	if cfg.Workspace == nil {
		return nil, nil
	}
	// A missing or unreadable lock adds no document; WorkspaceLockStatus
	// reports why.
	raw, err := readWorkspaceLock(repoRoot, cfg.Workspace.Lock)
	if err != nil {
		return nil, nil
	}
	body := ParseWorkspaceLock(string(raw)).Body
	var rules []string
	for _, r := range constitutionRules(body) {
		rules = append(rules, cfg.Workspace.Name+"/"+r)
	}
	return &ConstitutionDoc{Path: filepath.ToSlash(cfg.Workspace.Lock), Scope: "workspace", Rules: rules}, nil
}

// readWorkspaceLock reads the lock file after resolving links, and refuses a
// lock that resolves to somewhere outside the repository. A lock that does not
// exist returns an error that satisfies errors.Is(err, os.ErrNotExist).
func readWorkspaceLock(repoRoot, lock string) ([]byte, error) {
	resolved, err := filepath.EvalSymlinks(filepath.Join(repoRoot, lock))
	if err != nil {
		return nil, err
	}
	top, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		return nil, err
	}
	if rel, err := filepath.Rel(top, resolved); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, errors.New("it resolves to a path outside the repository")
	}
	return os.ReadFile(resolved)
}
