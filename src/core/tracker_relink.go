package qrtx

import (
	"errors"
	"fmt"
	"io"
	"time"
)

// RelinkOptions tunes Relink.
type RelinkOptions struct {
	// DryRun lists what would be sent and writes nothing.
	DryRun bool
	// Out receives one line per link; nil discards them.
	Out io.Writer
}

// RelinkResult counts what Relink did.
type RelinkResult struct {
	// Issues and Links count what was sent (or would be, in a dry run).
	Issues int
	Links  int
	// Skipped lists links the backend refused; they stay where they are.
	Skipped []string
	// Failed lists links that could not be sent; running again retries them.
	Failed []string
}

// relinkAttempts bounds the rate limit waits for one call.
const relinkAttempts = 20

// waitingOut calls f again after each rate_limited error that says how long to
// wait.
func waitingOut(f func() error) error {
	for attempt := 1; ; attempt++ {
		err := f()
		var ae *AdapterError
		if !errors.As(err, &ae) || ae.Code != ErrCodeRateLimited || attempt >= relinkAttempts {
			return err
		}
		time.Sleep(time.Duration(max(ae.RetryAfter, 1)) * time.Second)
	}
}

// Relink sends every issue's blocks and relates links back to a backend that
// stores links natively, one at a time, so links it holds elsewhere become its
// own relations. A stored link costs it no write, so Relink can be repeated.
// Unstable until v1.
func Relink(t *Tracker, opts RelinkOptions) (RelinkResult, error) {
	var res RelinkResult
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	var caps TrackerCaps
	if err := waitingOut(func() (err error) { caps, err = t.Capabilities(); return err }); err != nil {
		return res, err
	}
	if !caps.NativeLinks {
		return res, fmt.Errorf("tracker relink: backend %s does not declare native_links, so there is nothing to move (is its plugin up to date?)", t.Backend)
	}
	if !opts.DryRun {
		if err := t.checkHandEdit(); err != nil {
			return res, err
		}
	}
	var issues []Issue
	if err := waitingOut(func() (err error) { issues, err = t.ListIssues(IssueFilter{}); return err }); err != nil {
		return res, err
	}
	for _, is := range issues {
		sent := false
		for _, l := range is.Links {
			if l.Type != "blocks" && l.Type != "relates" {
				continue
			}
			what := fmt.Sprintf("%s %s %s", t.Ref("", "", is.ID), l.Type, t.Ref("", "", l.ID))
			if !opts.DryRun {
				err := waitingOut(func() error {
					_, err := t.UpdateIssue(is.ID, UpdateIssueInput{AddLinks: []IssueLink{l}})
					return err
				})
				switch code := adapterCode(err); {
				case err == nil:
				case code == ErrCodeInvalid || code == ErrCodeNotFound:
					res.Skipped = append(res.Skipped, what+": "+err.Error())
					continue
				default:
					res.Failed = append(res.Failed, what+": "+err.Error())
					continue
				}
			}
			fmt.Fprintln(opts.Out, what)
			res.Links++
			sent = true
		}
		if sent {
			res.Issues++
		}
	}
	return res, nil
}
