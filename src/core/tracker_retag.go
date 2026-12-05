package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	// issueKeyPrefix is a leading issue key such as "AB-12".
	issueKeyPrefix = regexp.MustCompile(`^[\p{L}\p{N}]+-[0-9]+(\s+|\[)`)
	titleTagGroup  = regexp.MustCompile(`^\s*\[([^\[\]]*)\]`)
)

// TitleTags splits the tags off a title: the run of bracketed groups at its
// start, or right after one leading issue key. It returns the trimmed tags,
// one per name ignoring case, and the title without them (the key, if any, and
// the text after the run). A blank group, or one followed by "(" as in a
// Markdown link, ends the run. Without tags it returns nil and title.
// Unstable until v1.
func TitleTags(title string) (tags []string, rest string) {
	text := strings.TrimSpace(title)
	key := ""
	if m := issueKeyPrefix.FindString(text); m != "" {
		key = strings.TrimSpace(strings.TrimSuffix(m, "["))
		text = strings.TrimSpace(text[len(key):])
	}
	for {
		m := titleTagGroup.FindStringSubmatch(text)
		if m == nil {
			break
		}
		name := strings.TrimSpace(m[1])
		if name == "" || strings.HasPrefix(text[len(m[0]):], "(") {
			break
		}
		if !hasLabel(tags, name) {
			tags = append(tags, name)
		}
		text = text[len(m[0]):]
	}
	if len(tags) == 0 {
		return nil, title
	}
	return tags, strings.TrimSpace(key + " " + strings.TrimSpace(text))
}

// RetagOptions tunes Retag.
type RetagOptions struct {
	// Write applies the changes; without it Retag only lists them.
	Write bool
	// Out receives one line per issue changed (or that would be) and the
	// record file's path; nil discards them.
	Out io.Writer
}

// RetagResult counts what Retag did.
type RetagResult struct {
	// Issues counts the titles changed, or that would be in a preview.
	Issues int
	// Skipped lists issues that cannot be converted as they are: nothing
	// would be left of the title, or the backend refused the change.
	Skipped []string
	// Failed lists issues that were not finished; running again retries them.
	Failed []string
	// Record is the file holding the old and new titles, empty when no title
	// change was tried.
	Record string
	// Truncated says the listing stopped at the page limit, so more issues
	// may remain.
	Truncated bool
}

type retagRecord struct {
	Ref string `json:"ref"`
	Old string `json:"old"`
	New string `json:"new"`
}

var errTitleEmpty = errors.New("nothing would be left of the title")

// Retag turns the tags at the start of issue titles into labels and removes
// them from the titles. Each title is sent only after a fresh read shows every
// one of its tags among the issue's labels, and is recorded first, so no
// failure loses a tag and Retag can be repeated. Unstable until v1.
func Retag(t *Tracker, opts RetagOptions) (RetagResult, error) {
	var res RetagResult
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	var issues []Issue
	if err := waitingOut(func() (err error) {
		if cl, ok := t.IssueTracker.(completeLister); ok {
			var complete bool
			issues, complete, err = cl.listComplete(IssueFilter{})
			res.Truncated = err == nil && !complete
			return err
		}
		issues, err = t.ListIssues(IssueFilter{})
		return err
	}); err != nil {
		return res, err
	}
	rec := &retagLog{root: t.Root, res: &res, out: opts.Out}
	defer rec.close()
	for _, is := range issues {
		tags, title := TitleTags(is.Title)
		if tags == nil {
			continue
		}
		ref := t.Ref("", "", is.ID)
		line := retagLine(ref, is.Title, title, MissingLabels(is.Labels, tags))
		var err error
		switch {
		case title == "":
			err = errTitleEmpty
		case opts.Write:
			line, err = retagIssue(t, ref, is.ID, rec)
		}
		switch code := adapterCode(err); {
		case err == nil:
			if line != "" {
				fmt.Fprintln(opts.Out, line)
				res.Issues++
			}
		case errors.Is(err, errTitleEmpty) || code == ErrCodeInvalid || code == ErrCodeNotFound:
			res.Skipped = append(res.Skipped, ref+": "+err.Error())
		default:
			res.Failed = append(res.Failed, ref+": "+err.Error())
		}
	}
	return res, nil
}

func retagLine(ref, old, title string, add []string) string {
	line := fmt.Sprintf("%s %q -> %q", ref, old, title)
	if len(add) > 0 {
		line += " add labels: " + strings.Join(add, ", ")
	}
	return line
}

// retagIssue converts one issue from fresh reads. The line is empty when the
// issue no longer has tags.
func retagIssue(t *Tracker, ref, id string, rec *retagLog) (string, error) {
	var is Issue
	read := func() (err error) { is, err = t.GetIssue(id); return err }
	if err := waitingOut(read); err != nil {
		return "", err
	}
	tags, title := TitleTags(is.Title)
	if tags == nil {
		return "", nil
	}
	if title == "" {
		return "", errTitleEmpty
	}
	added := MissingLabels(is.Labels, tags)
	if err := waitingOut(func() error { _, err := SetLabels(t, ref, tags, nil); return err }); err != nil {
		return "", err
	}
	line := ""
	// A retry after a rate limit reads and checks again.
	err := waitingOut(func() error {
		if err := read(); err != nil {
			return err
		}
		tags, title := TitleTags(is.Title)
		if tags == nil {
			return nil
		}
		if missing := MissingLabels(is.Labels, tags); len(missing) > 0 {
			return fmt.Errorf("title kept: tag %q is not among its labels; run it again", missing[0])
		}
		if title == "" {
			return errTitleEmpty
		}
		// The record names the place, so a restore after a move within the
		// backend cannot reach another issue with the same id.
		place := formatRef(t.Backend, t.Scope(), id)
		if err := rec.add(retagRecord{Ref: place, Old: is.Title, New: title}); err != nil {
			return fmt.Errorf("title kept: cannot record the old one: %w", err)
		}
		line = retagLine(ref, is.Title, title, added)
		got, err := t.UpdateIssue(id, UpdateIssueInput{Title: &title})
		if err != nil {
			return err
		}
		if strings.TrimSpace(got.Title) != title {
			return fmt.Errorf("tracker %s did not store the new title (update_issue ignored title)", t.Backend)
		}
		return nil
	})
	return line, err
}

// retagLog appends records to a file in the tracker state directory, made on
// the first record.
type retagLog struct {
	root string
	res  *RetagResult
	out  io.Writer
	f    *os.File
	last retagRecord
}

func (l *retagLog) add(r retagRecord) error {
	if r == l.last {
		return nil
	}
	if l.f == nil {
		dir, err := ensureTrackerStateDir(l.root)
		if err != nil {
			return err
		}
		path := filepath.Join(dir, fmt.Sprintf("retag-%s-%s.jsonl", rootKey(l.root), time.Now().UTC().Format("20060102T150405.000000000Z")))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		l.f, l.res.Record = f, path
		fmt.Fprintf(l.out, "old titles are recorded in %s\n", path)
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err := l.f.Write(append(b, '\n')); err != nil {
		return err
	}
	if err := l.f.Sync(); err != nil {
		return err
	}
	l.last = r
	return nil
}

func (l *retagLog) close() {
	if l.f != nil {
		_ = l.f.Close()
	}
}
