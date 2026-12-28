package qrtx

import (
	"slices"
	"sync"
)

// sharedReview holds what the review hints read and compute while a run is open
// (shareReviewScan): score checks the same plan twice and lint-active reads the
// same sources for every change. Outside a run it holds nothing, so a later
// command sees files changed since.
var sharedReview reviewShare

type reviewShare struct {
	mu    sync.Mutex
	depth int
	repos map[string]*reviewScan // by repository root
	hints map[string][]ReviewHint
}

// reviewScan is one repository as a run read it.
type reviewScan struct {
	srcs  []sourceFile
	defs  map[string][]codeDef // goDefs of srcs; nil until asked
	index *refIndex            // buildRefIndex of srcs; nil until asked
}

// shareReviewScan opens a run; the returned func closes it. Runs nest, and the
// outermost one drops everything.
func shareReviewScan() func() {
	sharedReview.mu.Lock()
	sharedReview.depth++
	sharedReview.mu.Unlock()
	return func() {
		sharedReview.mu.Lock()
		defer sharedReview.mu.Unlock()
		if sharedReview.depth--; sharedReview.depth == 0 {
			sharedReview.repos, sharedReview.hints = nil, nil
		}
	}
}

// sources is loadSources, read once per run.
func (s *reviewShare) sources(root string) []sourceFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.depth == 0 {
		return loadSources(root)
	}
	if r := s.repos[root]; r != nil {
		return r.srcs
	}
	if s.repos == nil {
		s.repos = map[string]*reviewScan{}
	}
	r := &reviewScan{srcs: loadSources(root)}
	s.repos[root] = r
	return r.srcs
}

// repoOf is the run's entry whose sources are srcs itself, or nil. The caller
// holds mu.
func (s *reviewShare) repoOf(srcs []sourceFile) *reviewScan {
	for _, r := range s.repos {
		if len(srcs) > 0 && len(r.srcs) == len(srcs) && &r.srcs[0] == &srcs[0] {
			return r
		}
	}
	return nil
}

// goDefs is goDefs, parsed once per run. The map is the caller's to add to.
func (s *reviewShare) goDefs(root string, srcs []sourceFile) map[string][]codeDef {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repoOf(srcs)
	if r == nil {
		return goDefs(root, srcs)
	}
	if r.defs == nil {
		r.defs = goDefs(root, srcs)
	}
	out := make(map[string][]codeDef, len(r.defs))
	for name, defs := range r.defs {
		out[name] = slices.Clip(defs) // an append copies
	}
	return out
}

// refIndex is buildRefIndex, built once per run.
func (s *reviewShare) refIndex(srcs []sourceFile) refIndex {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repoOf(srcs)
	if r == nil {
		return buildRefIndex(srcs)
	}
	if r.index == nil {
		ix := buildRefIndex(srcs)
		r.index = &ix
	}
	return *r.index
}

// cachedHints returns the hints this run already computed for key, or computes
// and keeps them. compute runs unlocked: it reads through the run itself.
func (s *reviewShare) cachedHints(key string, compute func() []ReviewHint) []ReviewHint {
	s.mu.Lock()
	hints, ok := s.hints[key]
	s.mu.Unlock()
	if ok {
		return slices.Clone(hints)
	}
	hints = compute()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.depth > 0 {
		if s.hints == nil {
			s.hints = map[string][]ReviewHint{}
		}
		s.hints[key] = slices.Clone(hints)
	}
	return hints
}
