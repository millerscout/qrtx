package qrtx

import (
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// hookPluginBudget is how long the tracker plugins that one SessionChange asks
// may take in all: a hook waits for them on every prompt and edit.
var hookPluginBudget = 2 * time.Second

// pluginBound holds the plugin runs of a tracker to a deadline and notes
// whether one of them gave no answer.
type pluginBound struct {
	deadline time.Time
	failed   atomic.Bool
}

// hold limits e to what is left of the bound. Its stderr is dropped, so a
// process the plugin leaves behind cannot keep the hook's own open.
func (b *pluginBound) hold(e *execTracker) {
	e.bound, e.stderr = b, io.Discard
	e.timeout = b.left(e.timeout)
}

// left is timeout cut to the time before the deadline. It is never 0, which
// would mean no limit of its own; a spent budget ends the run at once.
func (b *pluginBound) left(timeout time.Duration) time.Duration {
	return max(min(timeout, time.Until(b.deadline)), time.Millisecond)
}

// linker answers which manifests link an issue ref, for one SessionChange. It
// opens at most one tracker for each root and asks no plugin while the refs as
// written decide.
type linker struct {
	repoRoot string
	bound    pluginBound
	trackers map[string]*Tracker
	// gone is set when a comparison outlived the budget: it may still be
	// running, so nothing else is started.
	gone bool
}

func newLinker(repoRoot string) *linker {
	l := &linker{repoRoot: repoRoot, trackers: map[string]*Tracker{}}
	l.bound.deadline = time.Now().Add(hookPluginBudget)
	return l
}

// linking returns the indexes of the manifests at paths that link the issue
// ref key under issues:. The refs are compared as written first, then with the
// tracker of claimRoot, else of repoRoot. known is false when none links it
// but a plugin or a tracker that was needed gave no answer, so that one may.
func (l *linker) linking(claimRoot, key string, paths []string) (found []int, known bool) {
	docs := make([]string, len(paths))
	for i, path := range paths {
		if raw, err := os.ReadFile(path); err == nil {
			docs[i] = string(raw)
		}
	}
	return l.linkingDocs(claimRoot, key, docs)
}

// linkingDocs is linking for manifests already read, "" for one that could not.
func (l *linker) linkingDocs(claimRoot, key string, docs []string) (found []int, known bool) {
	refs := make([][]string, len(docs))
	hasRefs := false
	for i, doc := range docs {
		if doc == "" {
			continue
		}
		man, err := ParseChangeMarkdown(doc, "")
		if err != nil {
			continue
		}
		refs[i] = man.Issues
		hasRefs = hasRefs || len(man.Issues) > 0
		for _, r := range man.Issues {
			if strings.TrimSpace(r) == key {
				found = append(found, i)
				break
			}
		}
	}
	if len(found) > 0 || !hasRefs {
		return found, true
	}
	if l.gone {
		return nil, false
	}
	if _, err := os.Stat(claimRoot); err != nil {
		claimRoot = l.repoRoot
	}
	done := make(chan []int, 1)
	opened := true
	go func() {
		t := l.trackers[claimRoot]
		if t == nil {
			var err error
			if t, err = openTracker(claimRoot, &l.bound); err != nil {
				opened = false
				done <- nil
				return
			}
			l.trackers[claimRoot] = t
		}
		var out []int
		want := ""
		for i, list := range refs {
			for _, r := range list {
				if want == "" {
					want = t.canonicalMoved(key)
				}
				if t.canonicalRef(r) == key || t.canonicalMoved(r) == want {
					out = append(out, i)
					break
				}
			}
		}
		done <- out
	}()
	// The plugin runs end at the deadline; the second more covers what else a
	// tracker may run on the way, a credential helper for one.
	select {
	case found = <-done:
		return found, len(found) > 0 || opened && !l.bound.failed.Load()
	case <-time.After(time.Until(l.bound.deadline) + time.Second):
		l.gone = true
		return nil, false
	}
}
