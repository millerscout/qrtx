package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// StampFile records, next to the installed skills, the qrtx version that wrote
// them and the hash of each file as written. A file whose hash still matches
// is an untouched copy of an older bundle, so Refresh may replace it; any
// other difference is a local edit.
const StampFile = ".qrtx-skills.json"

type stamp struct {
	Version string `json:"version"`
	// Skills holds one hash per file, keyed by stampKey.
	Skills map[string]string `json:"skills"`
	// Agents is the same record for the agent file (see agent.go).
	Agents map[string]string `json:"agents,omitempty"`
}

func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func readStamp(dir string) stamp {
	var st stamp
	if raw, err := os.ReadFile(filepath.Join(dir, StampFile)); err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	if st.Skills == nil {
		st.Skills = map[string]string{}
	}
	return st
}

// RecordStamp stores the hash of each installed skill file that equals the
// bundled one, and the qrtx version. Files that differ keep their earlier
// entry. It writes nothing when no skill file exists under dir.
func RecordStamp(dir, version string) error { return writeStamp(dir, version, readStamp(dir)) }

// writeStamp rewrites the stamp only when its content changes, so a run that
// changes nothing leaves the file's modification time alone.
func writeStamp(dir, version string, st stamp) error {
	any := false
	for _, name := range Names {
		rels, err := Files(name)
		if err != nil {
			return err
		}
		for _, rel := range rels {
			want, err := ReadFile(name, rel)
			if err != nil {
				return err
			}
			have, err := os.ReadFile(filePath(dir, name, rel))
			if err != nil {
				continue
			}
			any = true
			if bytes.Equal(have, want) {
				st.Skills[stampKey(name, rel)] = hashOf(want)
			}
		}
	}
	if !any {
		return nil
	}
	st.Version = version
	out, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	p := filepath.Join(dir, StampFile)
	if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, out) {
		return nil
	}
	return os.WriteFile(p, out, 0o644)
}

// StampVersion is the qrtx version that last installed or refreshed the skills
// under dir, empty when there is no stamp.
func StampVersion(dir string) string { return readStamp(dir).Version }

// BaseVersion reads the vMAJOR.MINOR.PATCH start of a version and ignores what
// follows: a pseudo-version part (-0.2026…) or a +dirty suffix. ok is false for
// anything that does not start that way (empty, dev, a branch name).
func BaseVersion(v string) (triple [3]int, ok bool) {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "v") {
		return triple, false
	}
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v[1:], ".")
	if len(parts) != 3 {
		return triple, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return triple, false
		}
		triple[i] = n
	}
	return triple, true
}

// NewerThan reports that the version the skills were written by is a higher
// release than the running one, by their vMAJOR.MINOR.PATCH bases. Equal bases,
// and any version that has no such base, are not newer, so the repair runs as
// it always did.
func NewerThan(stamp, running string) bool {
	a, ok1 := BaseVersion(stamp)
	b, ok2 := BaseVersion(running)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// Answer is what the user said about replacing an unstamped skill.
type Answer int

const (
	NoAnswer Answer = iota // input ended: skip, record nothing
	Replace                // replace it with the bundled skill
	Keep                   // keep it and do not ask again
)

// keptMark is stored for a skill file the user chose to keep, so refresh stops
// asking about it. It never equals a file hash.
const keptMark = "kept"

// Installed reports whether dir holds at least one bundled skill.
func Installed(dir string) bool {
	for _, name := range Names {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// RefreshResult is a Result with the reason a skill was skipped or kept.
type RefreshResult struct {
	Result
	Note string
}

// RefreshOptions tune RefreshWith.
type RefreshOptions struct {
	// Root is the project root. With it, a skill reached through a symlink is
	// written when the file resolves to a regular file under Root; without it
	// every symlinked file is skipped.
	Root string
	// DryRun reports what would happen and writes nothing, not even the stamp.
	// Actions are "would update" and "would keep" in place of "updated" and
	// "skipped" for local edits.
	DryRun bool
	// Version is recorded in the stamp.
	Version string
	// Ask decides an unstamped, differing file (see Answer). Nil skips it.
	Ask func(name, path string) Answer
}

// Refresh is RefreshWith with no project root: it never writes through a
// symlink.
func Refresh(dir, version string, ask func(name, path string) Answer) ([]Result, error) {
	rr, err := RefreshWith(dir, RefreshOptions{Version: version, Ask: ask})
	out := make([]Result, len(rr))
	for i, r := range rr {
		out[i] = r.Result
	}
	return out, err
}

// within reports whether path is root or lies under it. Both must be resolved.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveAbsent is where an absent file would be written: its nearest existing
// folder, resolved, with the rest of the path. A dangling link on the way is an
// error.
func resolveAbsent(p string) (string, error) {
	d, rest := filepath.Dir(p), filepath.Base(p)
	for {
		r, err := filepath.EvalSymlinks(d)
		if err == nil {
			return filepath.Join(r, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) || isSymlink(d) || filepath.Dir(d) == d {
			return "", err
		}
		d, rest = filepath.Dir(d), filepath.Join(filepath.Base(d), rest)
	}
}

// linkTarget is where a symlinked file is written, or why it is not. An absent
// file is allowed only for a reference, which refresh may create.
func linkTarget(p, rootReal string, mayCreate bool) (target, note string) {
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil && mayCreate && !isSymlink(p) {
		resolved, err = resolveAbsent(p)
	}
	switch {
	case rootReal == "":
		if err != nil {
			return "", "dangling symlink"
		}
		return "", "a symlink; not written through"
	case err != nil:
		return "", "dangling symlink"
	case !within(rootReal, resolved):
		return "", fmt.Sprintf("symlink to %s, outside the project", resolved)
	}
	fi, err := os.Stat(resolved)
	if mayCreate && errors.Is(err, fs.ErrNotExist) {
		return resolved, ""
	}
	if err != nil || !fi.Mode().IsRegular() {
		return "", fmt.Sprintf("symlink to %s, not a regular file", resolved)
	}
	return resolved, ""
}

type refresher struct {
	dir, rootReal string
	opt           RefreshOptions
	st            stamp
}

func (r *refresher) kept(name, p, note string) *RefreshResult {
	action := "skipped"
	if r.opt.DryRun {
		action = "would keep"
	}
	return &RefreshResult{Result{name, p, action}, note}
}

func (r *refresher) done(name, p, verb string) *RefreshResult {
	action := verb + "d"
	if r.opt.DryRun {
		action = "would " + verb
	}
	return &RefreshResult{Result{name, p, action}, ""}
}

// file refreshes one bundled file. It returns nil when an absent SKILL.md stays
// absent. blocked says the file cannot be reached, so for SKILL.md the whole
// skill is left alone.
func (r *refresher) file(name, rel string) (res *RefreshResult, blocked bool, err error) {
	want, err := ReadFile(name, rel)
	if err != nil {
		return nil, false, err
	}
	core := rel == coreFile
	p := filePath(r.dir, name, rel)
	unchanged := &RefreshResult{Result{name, p, "unchanged"}, ""}
	target := p
	if linkedPart(r.dir, name, rel) != "" {
		if have, err := os.ReadFile(p); !core && err == nil && bytes.Equal(have, want) {
			return unchanged, false, nil
		}
		resolved, note := linkTarget(p, r.rootReal, !core)
		if note != "" {
			return &RefreshResult{Result{name, p, "skipped"}, note}, true, nil
		}
		target = resolved
	}
	have, err := os.ReadFile(target)
	switch {
	case errors.Is(err, fs.ErrNotExist) && core:
		return nil, true, nil
	case errors.Is(err, fs.ErrNotExist):
		if !r.opt.DryRun {
			if err := writeFile(target, want); err != nil {
				return nil, false, err
			}
		}
		return r.done(name, p, "update"), false, nil
	case err != nil:
		return nil, false, err
	}
	key := stampKey(name, rel)
	recorded, stamped := r.st.Skills[key]
	switch {
	case bytes.Equal(have, want):
		return unchanged, false, nil
	case stamped && (recorded == keptMark || recorded != hashOf(have)):
		return r.kept(name, p, "local edits"), false, nil
	case !stamped && (r.opt.Ask == nil || r.opt.DryRun):
		return r.kept(name, p, "local edits"), false, nil
	case !stamped:
		switch r.opt.Ask(name, p) {
		case Replace:
		case Keep:
			r.st.Skills[key] = keptMark
			return r.kept(name, p, "local edits"), false, nil
		default:
			return r.kept(name, p, "local edits"), false, nil
		}
	}
	if !r.opt.DryRun {
		if err := os.WriteFile(target, want, 0o644); err != nil {
			return nil, false, err
		}
	}
	return r.done(name, p, "update"), false, nil
}

// droppedRefs are the stamp keys of references the bundle no longer ships. The
// stamp can come with a repository, so only a plain references/<file>.md is
// accepted: nothing else is ever removed.
func (r *refresher) droppedRefs(name string, rels []string) []string {
	var out []string
	for key := range r.st.Skills {
		rel, ok := strings.CutPrefix(key, name+"/")
		if !ok || slices.Contains(rels, rel) || strings.ContainsRune(rel, '\\') {
			continue
		}
		if path.Dir(rel) == refsDir && path.Ext(rel) == ".md" && filepath.IsLocal(filepath.FromSlash(rel)) {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

// drop removes an untouched reference the bundle dropped, and the references
// folder when that empties it; an edited one is kept. It returns nil when the
// file is already gone.
func (r *refresher) drop(name, rel string) (*RefreshResult, error) {
	key, p := stampKey(name, rel), filePath(r.dir, name, rel)
	if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		if !r.opt.DryRun {
			delete(r.st.Skills, key)
		}
		return nil, nil
	}
	if linkedPart(r.dir, name, rel) != "" {
		return r.kept(name, p, "a symlink; not removed"), nil
	}
	have, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	if r.st.Skills[key] != hashOf(have) {
		return r.kept(name, p, "local edits"), nil
	}
	if !r.opt.DryRun {
		if err := os.Remove(p); err != nil {
			return nil, err
		}
		_ = os.Remove(filepath.Dir(p)) // fails, and is ignored, unless empty
		delete(r.st.Skills, key)
	}
	return r.done(name, p, "remove"), nil
}

// skill refreshes one installed skill. Its last result stands for the skill;
// any before it name a kept reference, or a changed one beside a kept SKILL.md.
func (r *refresher) skill(name string) ([]RefreshResult, error) {
	rels, err := Files(name)
	if err != nil {
		return nil, err
	}
	main, blocked, err := r.file(name, coreFile)
	if err != nil || main == nil {
		return nil, err
	}
	// A SKILL.md that is itself a link does not stop the references of a real
	// folder; each is checked for links on its own.
	if blocked && isSymlink(filepath.Join(r.dir, name)) {
		return []RefreshResult{*main}, nil
	}
	var changed, kept []RefreshResult
	add := func(res *RefreshResult) {
		switch {
		case res == nil || res.Action == "unchanged":
		case res.Note != "":
			kept = append(kept, *res)
		default:
			changed = append(changed, *res)
		}
	}
	for _, rel := range rels[1:] {
		res, _, err := r.file(name, rel)
		if err != nil {
			return nil, err
		}
		add(res)
	}
	for _, rel := range r.droppedRefs(name, rels) {
		res, err := r.drop(name, rel)
		if err != nil {
			return nil, err
		}
		add(res)
	}
	out := kept
	switch {
	case len(changed) == 0:
	case main.Action == "unchanged":
		main = r.done(name, changed[0].Path, "update")
	case main.Note != "":
		out = append(out, changed...)
	}
	return append(out, *main), nil
}

// RefreshWith brings the skills already installed under dir up to the bundled
// files and records the stamp. It never creates a skill that is absent (a
// reference an installed skill lacks is written) and never replaces a file that
// differs from what the stamp says qrtx wrote ("skipped"). A copy with no stamp
// entry that differs from the bundle (installed before stamps existed) is
// replaced only when Ask returns Replace; Keep records the choice so it is not
// asked again; NoAnswer (input ended) and a nil Ask skip it without recording
// anything.
func RefreshWith(dir string, opt RefreshOptions) ([]RefreshResult, error) {
	r := &refresher{dir: dir, opt: opt, st: readStamp(dir)}
	if opt.Root != "" {
		if real, err := filepath.EvalSymlinks(opt.Root); err == nil {
			r.rootReal = real
		}
	}
	var out []RefreshResult
	for _, name := range Names {
		_, err := os.Lstat(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return out, err
		}
		res, err := r.skill(name)
		if err != nil {
			return out, err
		}
		out = append(out, res...)
	}
	if opt.DryRun {
		return out, nil
	}
	return out, writeStamp(dir, opt.Version, r.st)
}

// Summary folds the results of RefreshWith into one per skill: a kept file
// outranks a changed one, which outranks "unchanged".
func Summary(rr []RefreshResult) map[string]Result {
	rank := func(a string) int {
		switch a {
		case "skipped", "would keep":
			return 2
		case "unchanged":
			return 0
		}
		return 1
	}
	out := map[string]Result{}
	for _, r := range rr {
		if have, ok := out[r.Name]; !ok || rank(r.Action) > rank(have.Action) {
			out[r.Name] = r.Result
		}
	}
	return out
}

// State is how one bundled skill stands under a skills folder.
type State struct {
	Name, Path string // Path is the SKILL.md
	// State is "ok", "missing", "stale", "edited" or "linked".
	State string
	// CoreEdited says SKILL.md itself is the user's. When only a reference is,
	// Untouched lists the files that are still as qrtx wrote them.
	CoreEdited bool
	Untouched  []string
}

// States reads each bundled skill's state without writing anything. A skill is
// ok only when every bundled file matches; stale when `skills refresh` would
// change it (an untouched copy of an older bundle, by the stamp, or a missing
// reference); edited when refresh would keep any file.
func States(dir, version string) []State {
	results, _ := RefreshWith(dir, RefreshOptions{Version: version, DryRun: true})
	action := map[string]string{}
	for _, r := range results {
		action[r.Path] = r.Action
	}
	r := &refresher{dir: dir, opt: RefreshOptions{DryRun: true}, st: readStamp(dir)}
	var out []State
	for _, name := range Names {
		out = append(out, r.state(name, action))
	}
	return out
}

// leftovers are the references still as qrtx wrote them in a skill folder that
// lost its SKILL.md: equal to the bundled file or to the stamped hash.
func (r *refresher) leftovers(name string, rels []string) []string {
	var out []string
	for _, rel := range append(slices.Clone(rels[1:]), r.droppedRefs(name, rels)...) {
		p := filePath(r.dir, name, rel)
		have, err := os.ReadFile(p)
		if err != nil || linkedPart(r.dir, name, rel) != "" {
			continue
		}
		want, err := ReadFile(name, rel)
		if err == nil && bytes.Equal(have, want) || r.st.Skills[stampKey(name, rel)] == hashOf(have) {
			out = append(out, p)
		}
	}
	return out
}

func (r *refresher) state(name string, action map[string]string) State {
	dir := r.dir
	s := State{Name: name, Path: filePath(dir, name, coreFile), State: "ok"}
	info, err := os.Lstat(filepath.Join(dir, name))
	switch {
	case err != nil:
		s.State = "missing"
		return s
	case info.Mode()&fs.ModeSymlink != 0:
		s.State = "linked"
		return s
	}
	rels, _ := Files(name)
	var stale, edited bool
	for _, rel := range rels {
		p := filePath(dir, name, rel)
		want, _ := ReadFile(name, rel)
		have, err := os.ReadFile(p)
		switch {
		case err != nil && rel == coreFile:
			s.State, s.Untouched = "missing", r.leftovers(name, rels)
			return s
		case err != nil:
			stale = true
			continue
		case bytes.Equal(have, want):
		case rel == coreFile && action[p] != "would update":
			edited, s.CoreEdited = true, true
			continue
		case rel != coreFile && action[p] == "would keep", rel != coreFile && action[p] == "skipped":
			edited = true
			continue
		default:
			stale = true
		}
		if linkedPart(dir, name, rel) == "" {
			s.Untouched = append(s.Untouched, p)
		}
	}
	// References the bundle dropped.
	for _, rel := range r.droppedRefs(name, rels) {
		res, err := r.drop(name, rel)
		switch {
		case err != nil:
			edited = true
		case res == nil:
		case res.Action == "would remove":
			stale = true
			s.Untouched = append(s.Untouched, res.Path)
		default:
			edited = true
		}
	}
	switch {
	case edited:
		s.State = "edited"
	case stale:
		s.State = "stale"
	}
	return s
}
