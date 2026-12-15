package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The docs queue holds publishes that have not reached the wiki. It sits next
// to the tracker outbox, in trackerStateDir, which git never tracks. Archive
// queues after the move, so a wiki failure cannot block or undo an archive.

const docsQueueDir = "docs-queue"

// DocsQueueEntry is one archived change waiting to be published.
type DocsQueueEntry struct {
	Slug string `json:"slug"`
	// Queued is when the entry was written; it is queue state, never output.
	Queued string `json:"queued"`
	// TickPending is set when the docs were published but the ## Wiki box
	// could not be written; the entry stays so a retry ticks it later.
	TickPending bool `json:"tick_pending,omitempty"`
}

func docsQueuePath(repoRoot string) string {
	dir, _ := trackerStateDir(repoRoot)
	return filepath.Join(dir, docsQueueDir)
}

// QueueDocsPublish records that slug must be published. It is atomic and
// idempotent: queueing the same slug again keeps one entry.
func QueueDocsPublish(repoRoot, slug string) error {
	if !ValidChangeSlug(slug) {
		return fmt.Errorf("invalid change slug %q", slug)
	}
	return writeDocsQueueEntry(repoRoot, DocsQueueEntry{Slug: slug, Queued: time.Now().UTC().Format(time.RFC3339)})
}

func writeDocsQueueEntry(repoRoot string, e DocsQueueEntry) error {
	if _, err := ensureTrackerStateDir(repoRoot); err != nil {
		return err
	}
	dir := docsQueuePath(repoRoot)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, _ := json.Marshal(e)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, e.Slug+".json"))
}

// ListDocsQueue returns the queued publishes, sorted by slug.
func ListDocsQueue(repoRoot string) ([]DocsQueueEntry, error) {
	ents, err := os.ReadDir(docsQueuePath(repoRoot))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []DocsQueueEntry
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(docsQueuePath(repoRoot), e.Name()))
		if err != nil {
			return nil, err
		}
		var q DocsQueueEntry
		if err := json.Unmarshal(raw, &q); err != nil || !ValidChangeSlug(q.Slug) {
			continue
		}
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

// RetryResult is the outcome of sending the queue.
type RetryResult struct {
	Sent, Remaining int
	// TickPending counts published changes whose ## Wiki box could not be
	// written; their entries stay queued and the next retry ticks them.
	TickPending int
	// TickWarnings says why.
	TickWarnings []string
}

// RetryDocsQueue publishes every queued change. An entry is removed only after
// the wiki accepted its pages and assets; a failure leaves it queued and the
// next entry is still tried. The change's ## Wiki task is ticked in its
// archived manifest when it has one: a missing section is left alone, and one
// that cannot be written is a warning, never a failure.
func RetryDocsQueue(repoRoot string, w io.Writer) (RetryResult, error) {
	var res RetryResult
	entries, err := ListDocsQueue(repoRoot)
	if err != nil {
		return res, err
	}
	for _, e := range entries {
		pending, err := publishOne(repoRoot, e.Slug, w, &res)
		if err != nil {
			res.Remaining++
			fmt.Fprintf(w, "docs: %s stays queued: %v\n", e.Slug, err)
			continue
		}
		if pending {
			e.TickPending = true
			if werr := writeDocsQueueEntry(repoRoot, e); werr != nil {
				fmt.Fprintf(w, "docs: warning: could not record the pending ## Wiki tick of %s: %v\n", e.Slug, werr)
			}
			res.TickPending++
			res.Sent++
			continue
		}
		if err := os.Remove(filepath.Join(docsQueuePath(repoRoot), e.Slug+".json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			res.Remaining++
			fmt.Fprintf(w, "docs: %s published but its queue entry could not be removed: %v\n", e.Slug, err)
			continue
		}
		res.Sent++
	}
	return res, nil
}

func publishOne(repoRoot, slug string, w io.Writer, res *RetryResult) (tickPending bool, err error) {
	mode, err := WikiMode(repoRoot)
	if err != nil {
		return false, err
	}
	// a bad docs.animate keeps the entry queued, before anything is written
	setting, err := AnimateSettings(repoRoot)
	if err != nil {
		return false, err
	}
	var out DocsOutput
	var rep PublishReport
	if mode == WikiModePR {
		if out, err = GenerateDocsWith(repoRoot, []string{slug}, SyntacticFinder, setting.Options(0)...); err != nil {
			return false, err
		}
		pr, err := PublishDocsPR(repoRoot, slug, out, w)
		if err != nil {
			return false, err
		}
		switch {
		case pr.UpToDate:
			fmt.Fprintf(w, "docs: %s: the wiki is up to date, no pull request needed\n", slug)
		default:
			fmt.Fprintf(w, "docs: %s: draft pull request %s (branch %s)\n", slug, pr.URL, pr.Branch)
		}
		rep = PublishReport{Pages: pr.Pages, Assets: pr.Assets}
	} else {
		store, _, err := OpenDocsWiki(repoRoot)
		if err != nil {
			return false, err
		}
		if out, err = GenerateDocsWith(repoRoot, []string{slug}, SyntacticFinder, setting.Options(0)...); err != nil {
			return false, err
		}
		if rep, err = PublishDocs(store, out); err != nil {
			return false, err
		}
	}
	if _, err := WriteDocsHTML(repoRoot, out); err != nil {
		return false, err
	}
	// the local pages link to these images
	if _, err := WriteDocsAnimations(repoRoot, out); err != nil {
		return false, fmt.Errorf("animated images: %w", err)
	}
	for _, r := range out.AnimRows {
		if r.Skip != "" {
			fmt.Fprintf(w, "docs: warning: %s: %s skipped: %s\n", slug, r.Name, r.Skip)
		}
	}
	if err := RecordDocsState(repoRoot, out); err != nil {
		fmt.Fprintf(w, "docs: warning: could not record docs state: %v\n", err)
	}
	fmt.Fprintf(w, "docs: published %s (%d page(s), %d asset(s) written)\n", slug, rep.Pages, rep.Assets)
	switch ticked, found, terr := TickWikiTask(repoRoot, slug); {
	case terr != nil:
		res.TickWarnings = append(res.TickWarnings, terr.Error())
		tickPending = true
		fmt.Fprintf(w, "docs: warning: could not tick ## Wiki: %v; the next `docs publish --retry` tries again\n", terr)
	case !found:
		fmt.Fprintf(w, "docs: %s has no ## Wiki task to tick\n", slug)
	case ticked:
		fmt.Fprintf(w, "docs: ticked ## Wiki in %s\n", slug)
	}
	return tickPending, nil
}

var wikiBoxRE = regexp.MustCompile(`^(\s*- )\[ \]( .*)$`)

// TickWikiTask ticks the unticked checkboxes under `## Wiki` in the change's
// manifest, found under sdd/changes or its archive. found is false when the
// manifest has no such section; ticked is false when it had nothing to tick.
func TickWikiTask(repoRoot, slug string) (ticked, found bool, err error) {
	path := changeFilePath(repoRoot, slug)
	if _, serr := os.Stat(path); serr != nil {
		matches, _ := filepath.Glob(filepath.Join(changesRoot(repoRoot), archiveDirName, "*-"+slug, "change.sdd.md"))
		if len(matches) == 0 {
			return false, false, nil
		}
		sort.Strings(matches)
		path = matches[len(matches)-1]
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, false, err
	}
	lines := strings.Split(string(raw), "\n")
	inFence, inWiki := false, false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inWiki = strings.TrimSpace(strings.TrimPrefix(line, "## ")) == "Wiki"
			if inWiki {
				found = true
			}
			continue
		}
		if inWiki {
			if m := wikiBoxRE.FindStringSubmatch(line); m != nil {
				lines[i] = m[1] + "[x]" + m[2]
				ticked = true
			}
		}
	}
	if !ticked {
		return false, found, nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return false, true, fmt.Errorf("%s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return false, true, fmt.Errorf("%s: %w", path, err)
	}
	return true, true, nil
}
