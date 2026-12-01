package telemetry

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"time"
)

// RoutingRecord is one line of the routing records that `qrtx change
// route-log` writes: one attempt at a phase.
type RoutingRecord struct {
	Time        time.Time `json:"time"`
	Project     string    `json:"project"`
	ProjectHash string    `json:"project_hash"`
	Slug        string    `json:"slug"`
	Phase       string    `json:"phase"`
	Tier        string    `json:"tier"`
	Source      string    `json:"source"`
	Enabled     bool      `json:"enabled"`
	Attempt     int       `json:"attempt"`
	Result      string    `json:"result"`
	Model       string    `json:"model"`
	Agent       string    `json:"agent"`
	Session     string    `json:"session"`
}

// ReadRouting reads every routing record in the store, oldest file first. It
// changes nothing. A line that cannot be read, or has no project, is counted in
// the second result, not returned.
func ReadRouting(dir string) ([]RoutingRecord, int, error) {
	var out []RoutingRecord
	broken := 0
	for _, path := range sourceFiles(dir, sourceRouting) {
		f, err := os.Open(path)
		if err != nil {
			return nil, 0, err
		}
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadBytes('\n')
			if len(bytes.TrimSpace(line)) > 0 {
				var rec RoutingRecord
				if json.Unmarshal(line, &rec) != nil || rec.Project == "" {
					broken++
				} else {
					out = append(out, rec)
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				f.Close()
				return nil, 0, err
			}
		}
		f.Close()
	}
	return out, broken, nil
}
