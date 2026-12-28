package qrtx

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// waitPoll is how often `change wait --timeout` checks again; tests shorten it.
// Each check is one listing of the open issues and one fetch of the default
// branch, so it is not made faster.
var waitPoll = 3 * time.Minute

// waitCheck is one look at the blockers of a change; tests replace it.
var waitCheck = checkBlockersLanded

// WaitOptions are the options of WaitForBlockers.
type WaitOptions struct {
	// Timeout keeps checking until the blockers land. Zero checks once.
	Timeout time.Duration
}

// WaitBlocker is a blocker that has not landed.
type WaitBlocker struct {
	Ref   string
	Slug  string // the change the blocker's card names, when it names one
	Title string
}

// WaitResult is what a look at the blockers found.
type WaitResult struct {
	Open []WaitBlocker
	// Note says why nothing is open when that is not because every blocker
	// landed (the change links no issue).
	Note string
}

// WaitOpenError is returned while a blocker has not landed: right away for a
// single check, after the timeout otherwise. Exit code 1.
type WaitOpenError struct {
	Slug     string
	Open     []WaitBlocker
	TimedOut bool
}

func (e *WaitOpenError) Error() string {
	why := "blocked"
	if e.TimedOut {
		why = "timed out waiting"
	}
	return fmt.Sprintf("%s: %s for %d blocker(s) that have not landed: %s", e.Slug, why, len(e.Open), waitNames(e.Open))
}

// ExitCode is 1: wait longer.
func (e *WaitOpenError) ExitCode() int { return 1 }

// WaitUnknownError is returned when the check could not be made, so nothing is
// known about the blockers. Exit code 2.
type WaitUnknownError struct {
	Slug   string
	Reason string
}

func (e *WaitUnknownError) Error() string {
	return fmt.Sprintf("cannot tell whether the blockers of %s have landed: %s", e.Slug, e.Reason)
}

// ExitCode is 2: the answer is unknown.
func (e *WaitUnknownError) ExitCode() int { return 2 }

// WaitExitCode is the exit code of a `change wait` error: 1 while a blocker
// has not landed, 2 when it cannot be told. ok is false for any other error.
func WaitExitCode(err error) (code int, ok bool) {
	var open *WaitOpenError
	var unknown *WaitUnknownError
	switch {
	case errors.As(err, &open):
		return open.ExitCode(), true
	case errors.As(err, &unknown):
		return unknown.ExitCode(), true
	}
	return 0, false
}

// WaitForBlockers checks that every blocker of change slug has landed. With
// opt.Timeout it checks again every waitPoll until they have or the time is
// up; without it, once. It returns nil when none is open, a *WaitOpenError
// while one is, and a *WaitUnknownError when it cannot tell. Progress goes to
// out. Unstable until v1.
func WaitForBlockers(repoRoot, slug string, opt WaitOptions, out io.Writer) (WaitResult, error) {
	deadline := chainNow().Add(opt.Timeout)
	for {
		res, err := waitCheck(repoRoot, slug)
		if err != nil {
			return res, &WaitUnknownError{Slug: slug, Reason: err.Error()}
		}
		if len(res.Open) == 0 {
			return res, nil
		}
		left := deadline.Sub(chainNow())
		if opt.Timeout <= 0 || left <= 0 {
			return res, &WaitOpenError{Slug: slug, Open: res.Open, TimedOut: opt.Timeout > 0}
		}
		fmt.Fprintf(out, "waiting for %d blocker(s) of %s: %s\n", len(res.Open), slug, waitNames(res.Open))
		chainSleep(min(waitPoll, left))
	}
}

func waitNames(open []WaitBlocker) string {
	var names []string
	for _, b := range open {
		n := b.Ref
		if b.Slug != "" {
			n += " (" + b.Slug + ")"
		}
		names = append(names, n)
	}
	return strings.Join(names, ", ")
}

// checkBlockersLanded lists the open blockers of the issues change slug links.
// A blocker is open while its card is open; a card that is closed has landed,
// and so has one whose change is archived on origin's default branch (the
// manifest there must list the card, since a slug can be used twice). It
// returns an error, never an empty answer, when it cannot tell.
func checkBlockersLanded(repoRoot, slug string) (WaitResult, error) {
	man, err := ParseChangeFile(repoRoot, slug)
	if err != nil {
		return WaitResult{}, err
	}
	if len(man.Issues) == 0 {
		return WaitResult{Note: "the change links no issue"}, nil
	}
	t, err := OpenTracker(repoRoot)
	if err != nil {
		return WaitResult{}, err
	}
	var refs []string
	seen := map[string]bool{}
	for _, ref := range man.Issues {
		r, err := t.ResolveRef(ref)
		if err != nil {
			return WaitResult{}, err
		}
		impl, err := t.For(r.Backend, r.Scope)
		if err != nil {
			return WaitResult{}, err
		}
		blockers, warn, incomplete, cause := checkBlockers(t, impl, r.Backend, r.Scope, r.ID)
		switch {
		case warn != "":
			return WaitResult{}, fmt.Errorf("%s", warn)
		case cause != nil:
			return WaitResult{}, fmt.Errorf("the listing of open issues failed: %w", cause)
		case incomplete:
			return WaitResult{}, fmt.Errorf("the listing of open issues was incomplete (page cap reached)")
		}
		for _, b := range blockers {
			if !seen[b] {
				seen[b] = true
				refs = append(refs, b)
			}
		}
	}
	repo := RepoName(repoRoot)
	var open []WaitBlocker
	named := false
	for _, ref := range refs {
		r, err := t.ResolveRef(ref)
		if err != nil {
			return WaitResult{}, err
		}
		impl, err := t.For(r.Backend, r.Scope)
		if err != nil {
			return WaitResult{}, err
		}
		is, err := impl.GetIssue(r.ID)
		if err != nil {
			return WaitResult{}, err
		}
		b := WaitBlocker{Ref: ref, Title: is.Title}
		for _, sr := range is.Refs {
			if sr.Repo == repo && sr.Change != "" && sr.Role != "deferred" && sr.Role != "domain" {
				b.Slug = sr.Change
				break
			}
		}
		if b.Slug != "" {
			named = true
		}
		open = append(open, b)
	}
	if !named {
		return WaitResult{Open: open}, nil
	}
	landed, err := waitLandedOnOrigin(repoRoot, t)
	if err != nil {
		return WaitResult{}, err
	}
	var still []WaitBlocker
	for _, b := range open {
		if b.Slug != "" && landed(b.Slug, b.Ref) {
			continue
		}
		still = append(still, b)
	}
	return WaitResult{Open: still}, nil
}

// waitLandedOnOrigin fetches origin's default branch and returns a test for
// "change slug is archived there with ref under issues:". Without a merge it
// can prove, it fails: nothing is landed on a guess.
func waitLandedOnOrigin(repoRoot string, t *Tracker) (func(slug, ref string) bool, error) {
	ref := originDefaultRef(repoRoot)
	// The null device holds no daemon stop file, which would cancel the fetch.
	if err := fetchDefaultBranch(repoRoot, os.DevNull, ref); err != nil {
		return nil, fmt.Errorf("fetching origin's default branch failed: %w", err)
	}
	if ref = originDefaultRef(repoRoot); ref == "" {
		return nil, fmt.Errorf("origin has no default branch here")
	}
	archives, blobs, err := refArchives(repoRoot, ref)
	if err != nil {
		return nil, err
	}
	return func(slug, issue string) bool {
		want := t.canonicalRef(issue)
		for _, folder := range archives[slug] {
			text, err := gitOut(repoRoot, "cat-file", "blob", blobs[folder])
			if err != nil {
				continue
			}
			man, err := ParseChangeMarkdown(text, folder)
			if err != nil {
				continue
			}
			for _, r := range man.Issues {
				if t.canonicalRef(r) == want {
					return true
				}
			}
		}
		return false
	}, nil
}
