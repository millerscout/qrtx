package qrtx

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// legacyClaimKeyRE matches the claim keys older versions wrote:
// sha256(root)[:12] + "|" + key, one namespace per worktree. A syncScope key
// starts with "repo:" or "path:".
var legacyClaimKeyRE = regexp.MustCompile(`^[0-9a-f]{12}\|`)

// rekeyClaims moves the claims stored under legacy keys to
// scope(claim.Root)|key and keeps one claim per new key. Of one session's
// claims the newest stays; between sessions a live one's wins, else the
// newest.
//
// It returns the claims it removed because another session's claim won
// (dropped, one per losing session), and the keys of the legacy claims whose
// root no longer exists (gone): those cannot be placed, so they stay where
// they are. Without legacy keys it changes nothing and never calls scope.
func rekeyClaims(claims map[string]*syncClaim, live func(session string) bool, scope func(root string) string) (gone []string, dropped []*syncClaim) {
	var legacy []string
	for k := range claims {
		if legacyClaimKeyRE.MatchString(k) {
			legacy = append(legacy, k)
		}
	}
	sort.Strings(legacy)
	scopes := map[string]string{}
	// groups holds, per new key, the current keys of the claims that map to it.
	groups := map[string][]string{}
	var targets []string
	for _, k := range legacy {
		c := claims[k]
		if _, err := os.Stat(c.Root); os.IsNotExist(err) {
			gone = append(gone, k)
			continue
		}
		s, ok := scopes[c.Root]
		if !ok {
			s = scope(c.Root)
			scopes[c.Root] = s
		}
		full := s + "|" + c.Key
		if groups[full] == nil {
			targets = append(targets, full)
			if _, ok := claims[full]; ok {
				groups[full] = []string{full}
			}
		}
		groups[full] = append(groups[full], k)
	}
	for _, full := range targets {
		var group []*syncClaim
		for _, k := range groups[full] {
			group = append(group, claims[k])
			delete(claims, k)
		}
		// Best first.
		sort.SliceStable(group, func(i, j int) bool {
			a, b := group[i], group[j]
			if la, lb := live(a.Session), live(b.Session); la != lb {
				return la
			}
			return a.At.After(b.At)
		})
		claims[full] = group[0]
		seen := map[string]bool{group[0].Session: true}
		for _, c := range group[1:] {
			if !seen[c.Session] {
				seen[c.Session] = true
				dropped = append(dropped, c)
			}
		}
	}
	return gone, dropped
}

// migrateClaims rewrites legacy claim keys (see rekeyClaims) and expires,
// with an event, each claim that loses its key to another session or whose
// root is gone. Git runs only when there are legacy keys.
func (tx *syncTx) migrateClaims() {
	gone, dropped := rekeyClaims(tx.state.Claims, tx.live, syncScope)
	for _, k := range gone {
		dropped = append(dropped, tx.state.Claims[k])
		delete(tx.state.Claims, k)
	}
	for _, c := range dropped {
		tx.emitClaim(EventClaimExpired, c)
	}
}

// scopeFromFiles is syncScope found by looking for .git instead of running
// git, for reads that must stay cheap. It only places claims for display.
func scopeFromFiles(repoRoot string) string {
	root := canonicalRoot(repoRoot)
	for top := root; ; top = filepath.Dir(top) {
		if _, err := os.Stat(filepath.Join(top, ".git")); err == nil {
			if rel, err := filepath.Rel(top, root); err == nil && !strings.HasPrefix(rel, "..") {
				return "repo:" + filepath.ToSlash(rel)
			}
			break
		}
		if filepath.Dir(top) == top {
			break
		}
	}
	// Outside git syncScope calls a root its own top level.
	return "repo:."
}
