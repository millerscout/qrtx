package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/millerscout/qrtx/src/core"
)

// The `--out` form of the packet commands: the packet goes to a file in qrtx's
// state folder, so a reviewer can read it without the session pasting it, and
// stdout holds only what the author still has to answer. The file name comes
// from the slug alone, because these commands run without a permission prompt.

// writePacket writes the packet text, or pkt as JSON, to name in the state
// folder of root and prints where and how large it is.
func writePacket(root, name, text string, pkt any, asJSON bool, stdout io.Writer) error {
	data := []byte(text)
	if asJSON {
		raw, err := json.Marshal(pkt)
		if err != nil {
			return err
		}
		data = append(raw, '\n')
	}
	dir, err := qrtx.EnsureStateDir(root)
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", filepath.Join(qrtx.StateDir(root), name), err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s (%d bytes)\n", path, len(data))
	return nil
}

func writeReviewPacket(root string, pkt qrtx.ReviewPacket, asJSON bool, stdout io.Writer) error {
	if err := writePacket(root, "review-"+pkt.Slug+".md", qrtx.FormatReviewPacket(pkt), pkt, asJSON, stdout); err != nil {
		return err
	}
	for _, h := range pkt.Hints {
		_, _ = fmt.Fprintf(stdout, "- %s %s %s\n", h.Kind, strings.Join(h.Claims, ","), h.Text)
	}
	seen := map[string]bool{}
	for _, t := range pkt.Touches {
		if !t.Cited && !seen[t.Path] {
			seen[t.Path] = true
			_, _ = fmt.Fprintf(stdout, "uncited: %s\n", t.Path)
		}
	}
	return nil
}

func writeCriticPacket(root string, pkt qrtx.CriticPacket, asJSON bool, stdout io.Writer) error {
	if err := writePacket(root, "critic-"+pkt.Slug+".md", qrtx.FormatCriticPacket(pkt), pkt, asJSON, stdout); err != nil {
		return err
	}
	if pkt.Truncated {
		_, _ = fmt.Fprintln(stdout, "diff truncated")
	}
	return nil
}
