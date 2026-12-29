package qrtx

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// claim-aware-next: who holds a change, so that the choice of the next one can
// skip it. The claim stays the check that decides; this only reads.

// ChangeHolder is another live session that holds a change through one claim.
type ChangeHolder struct {
	Session string `json:"session"`
	// Name is the peer name SendMessage takes; NameShared says another running
	// session carries it too.
	Name       string `json:"name,omitempty"`
	NameShared bool   `json:"name_shared,omitempty"`
	Key        string `json:"key"`
	Worktree   string `json:"worktree,omitempty"`
	Branch     string `json:"branch,omitempty"`
	// OrcaChat is the Orca chat that made the claim, OrcaChatName its title
	// now.
	OrcaChat     string `json:"orca_chat,omitempty"`
	OrcaChatName string `json:"orca_chat_name,omitempty"`
}

// Label names the holder in one line: peer name and short id, else the whole
// id, then the Orca chat.
func (h ChangeHolder) Label() string {
	out := h.Session
	if h.Name != "" {
		short := h.Session
		if len(short) > 8 {
			short = short[:8]
		}
		if h.NameShared {
			short += ", shared name"
		}
		out = fmt.Sprintf("%s (%s)", h.Name, short)
	}
	if h.OrcaChat != "" {
		out += ", orca chat "
		if h.OrcaChatName != "" {
			out += h.OrcaChatName + " "
		}
		out += h.OrcaChat
	}
	return out
}

// changesHeld is the one matching rule (D1): the changes that the claim key
// holds, out of slugs. docs holds manifests and docs[i] belongs to
// slugs[owner[i]]. A task key names its change; an issue ref holds the changes
// whose manifest links it. known is false when no link was found but a tracker
// that was needed gave no answer.
func changesHeld(links *linker, root, key string, slugs, docs []string, owner []int) (held map[int]bool, known bool) {
	held, known = map[int]bool{}, true
	if isIssueKey(key) {
		var found []int
		found, known = links.linkingDocs(root, key, docs)
		for _, i := range found {
			held[owner[i]] = true
		}
		return held, known
	}
	for i, slug := range slugs {
		if strings.HasPrefix(key, slug+"/") {
			held[i] = true
		}
	}
	return held, known
}

// ChangeHolders maps each of slugs to the other live sessions that hold it,
// ordered by claim key. It writes nothing. The error says the claims could not
// be read; warnings name the card claims it could not place (D7).
func ChangeHolders(repoRoot string, slugs []string, who SessionInfo, now time.Time) (map[string][]ChangeHolder, []string, error) {
	claims, err := ReadScopedClaims(repoRoot, now)
	if err != nil {
		return nil, nil, err
	}
	docs, owner := make([]string, len(slugs)), make([]int, len(slugs))
	for i, slug := range slugs {
		raw, _ := os.ReadFile(changeFilePath(repoRoot, slug))
		docs[i], owner[i] = string(raw), i
	}
	sort.Slice(claims, func(i, j int) bool { return claims[i].Key < claims[j].Key })
	links := newLinker(repoRoot)
	out := map[string][]ChangeHolder{}
	var warnings, ids, chats []string
	for _, c := range claims {
		if !c.Live || c.Session == who.ID {
			continue
		}
		held, known := changesHeld(links, repoRoot, c.Key, slugs, docs, owner)
		if !known {
			warnings = append(warnings, fmt.Sprintf("cannot tell which change links %s, claimed by session %s", c.Key, c.Session))
		}
		for i := range held {
			out[slugs[i]] = append(out[slugs[i]], ChangeHolder{Session: c.Session, Key: c.Key, Worktree: c.Worktree, Branch: c.Branch, OrcaChat: c.OrcaChat})
			ids = append(ids, c.Session)
			if c.OrcaChat != "" {
				chats = append(chats, c.OrcaChat)
			}
		}
	}
	peers, titles := PeerNames(ids), orcaChatNames(chats)
	for _, list := range out {
		for i := range list {
			p := peers[list[i].Session]
			list[i].Name, list[i].NameShared = p.Name, p.IsShared()
			list[i].OrcaChatName = titles[list[i].OrcaChat]
		}
	}
	return out, warnings, nil
}

// orcaNameTimeout bounds the one call that names chats: a listing must not wait
// for an Orca that does not answer.
const orcaNameTimeout = 3 * time.Second

// orcaChatNames maps each chat id to the title `orca agent list` gives it, on
// one line. An id it cannot name is left out; with no ids Orca is not asked.
func orcaChatNames(ids []string) map[string]string {
	out := map[string]string{}
	if len(ids) == 0 {
		return out
	}
	cli, _ := findOrcaCLI()
	if cli == "" {
		return out
	}
	raw, err := chainOrca(cli, orcaNameTimeout, "agent", "list")
	if err != nil {
		return out
	}
	var list struct {
		Agents []struct {
			ID    string `json:"orcaSessionId"`
			Title string `json:"title"`
		} `json:"agents"`
	}
	if json.Unmarshal(raw, &list) != nil {
		return out
	}
	for _, a := range list.Agents {
		for _, id := range ids {
			if a.ID == id {
				out[id] = strings.Join(strings.Fields(a.Title), " ")
			}
		}
	}
	return out
}
