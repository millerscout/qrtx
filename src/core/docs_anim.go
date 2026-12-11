package qrtx

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The animated images of a docs run: which formats were asked for, what was
// drawn, and what the report says about each file. Without a format asked for
// nothing here runs and the output is the same as before.

// DefaultAnimMaxKB is the size limit of one animated image, in KiB.
const DefaultAnimMaxKB = 512

// AnimFile is one animated image that was drawn.
type AnimFile struct {
	Asset   string // the wiki asset path, such as generated/spec__flow.gif
	Format  string
	Data    []byte
	Frames  int
	Percent int
}

// AnimRow is one line of the report: a file that was drawn or one that was left out.
type AnimRow struct {
	Name   string // file name, such as spec__flow.gif
	Format string
	Size   int
	Frames int
	Skip   string // why no file was written; empty when one was
}

// WithAnimation asks for an animated image of each flow in format (gif, apng
// or webp). The first format asked for is the one the wiki page embeds. maxKB
// is the size limit of one image; 0 keeps DefaultAnimMaxKB.
func WithAnimation(format string, maxKB int) DocsOption {
	return func(o *docsOpts) {
		for _, f := range o.anim {
			if f == format {
				return
			}
		}
		o.anim = append(o.anim, format)
		if maxKB > 0 {
			o.animMaxKB = maxKB
		}
	}
}

// animExt is the file extension of a format.
func animExt(format string) string { return "." + format }

// animate draws the animated images of flow f of s, one per format asked for,
// and returns the markdown picture line that embeds the first one written, or
// "" when none was (the page then keeps its SVG line). asset is the wiki path
// of the SVG of the flow; the images sit beside it.
func (o *DocsOutput) animate(s DocSpec, f DocFlow, asset string, alt string, pl pageLinks) string {
	return o.animateWith(len(f.Steps), AnimTitle(s, f), asset, alt, pl, func(format string, limit int) (AnimResult, error) {
		return RenderFlowAnimation(s, f, format, limit)
	})
}

// animateSequence is animate for a sequence diagram, whose messages are the steps.
func (o *DocsOutput) animateSequence(s DocSpec, asset string, alt string, pl pageLinks) string {
	return o.animateWith(len(s.Messages), AnimSequenceTitle(s), asset, alt, pl, func(format string, limit int) (AnimResult, error) {
		return RenderSequenceAnimation(s, format, limit)
	})
}

func (o *DocsOutput) animateWith(steps int, title, asset, alt string, pl pageLinks, render func(format string, limit int) (AnimResult, error)) string {
	if len(o.animFormats) == 0 || steps == 0 {
		return ""
	}
	base := strings.TrimSuffix(asset, ".svg")
	limit := o.animMaxKB * 1024
	embed := ""
	for _, format := range o.animFormats {
		path := base + animExt(format)
		name := filepath.Base(path)
		if _, done := o.Animations[path]; done {
			if embed == "" {
				embed = path
			}
			continue
		}
		res, err := render(format, limit)
		if err != nil {
			o.AnimRows = append(o.AnimRows, AnimRow{Name: name, Format: format, Size: len(res.Data), Frames: res.Frames, Skip: err.Error()})
			o.Warnings = append(o.Warnings, fmt.Sprintf("%s image of %s (%q) skipped: %v", format, name, alt, err))
			continue
		}
		if o.Animations == nil {
			o.Animations = map[string]AnimFile{}
		}
		o.Animations[path] = AnimFile{Asset: path, Format: format, Data: res.Data, Frames: res.Frames, Percent: res.Percent}
		o.Assets[path] = res.Data
		o.AnimRows = append(o.AnimRows, AnimRow{Name: name, Format: format, Size: len(res.Data), Frames: res.Frames})
		if embed == "" {
			embed = path
		}
	}
	if embed == "" {
		return ""
	}
	return fmt.Sprintf("![%s](%s \"%s\")", alt, pl.asset(embed), title)
}

// animLinks names, for each view of specs that got an image in this run, the
// file the local page links to: the first format asked for that was written.
// The keys are the ones htmlNav.animLink reads.
func (o *DocsOutput) animLinks(prefix string, specs []DocSpec) map[string]string {
	if len(o.Animations) == 0 {
		return nil
	}
	links := map[string]string{}
	first := func(key, base string) {
		for _, format := range o.animFormats {
			if _, ok := o.Animations[base+animExt(format)]; ok {
				links[key] = filepath.Base(base + animExt(format))
				return
			}
		}
	}
	for _, s := range specs {
		switch KindOf(s) {
		case KindSequence:
			first(s.ID, "generated/"+prefix+s.ID)
		case KindFlow:
			for _, f := range s.Flows {
				first(s.ID+"/"+f.ID, "generated/"+prefix+s.ID+"__"+f.ID)
			}
		}
	}
	return links
}

// AnimFileReport describes one file of docs/generated/anim after a run.
type AnimFileReport struct {
	Name    string
	Path    string
	URL     string
	Format  string
	Size    int
	Frames  int
	Written bool
}

// WriteDocsAnimations writes the images of out to docs/generated/anim and
// returns a report row for each, in name order. It writes nothing, and makes no
// folder, when there is no image; a file whose bytes are already there is left
// alone.
func WriteDocsAnimations(repoRoot string, out DocsOutput) ([]AnimFileReport, error) {
	if len(out.Animations) == 0 {
		return nil, nil
	}
	dir := filepath.Join(repoRoot, "docs", "generated", "anim")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(out.Animations))
	for p := range out.Animations {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var rows []AnimFileReport
	for _, p := range paths {
		a := out.Animations[p]
		name := filepath.Base(p)
		file := filepath.Join(dir, name)
		u := url.URL{Scheme: "file", Path: filepath.ToSlash(file)}
		if !strings.HasPrefix(u.Path, "/") {
			u.Path = "/" + u.Path
		}
		row := AnimFileReport{Name: name, Path: file, URL: u.String(), Format: a.Format, Size: len(a.Data), Frames: a.Frames}
		if cur, err := os.ReadFile(file); err != nil || string(cur) != string(a.Data) {
			if err := os.WriteFile(file, a.Data, 0o644); err != nil {
				return rows, err
			}
			row.Written = true
		}
		rows = append(rows, row)
	}
	return rows, nil
}
