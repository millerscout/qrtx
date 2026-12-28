package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// MaxWaitTimeout bounds one `orchestrate wait`.
const MaxWaitTimeout = 30 * time.Minute

const defaultWaitTimeout = 10 * time.Minute

// The clock of the wait; tests replace it.
var (
	orchestrateNow   = time.Now
	orchestrateSleep = time.Sleep
	orchestratePoll  = time.Second
)

// WaitOptions are the flags of `orchestrate wait`.
type WaitOptions struct {
	// Change, when set, is the only change whose events end the wait.
	Change string
	// Timeout is the default when zero.
	Timeout time.Duration
}

// OrchestrateWait prints the next event the sync daemon logged for a change of
// this project, as one JSON line, or "timeout". It reads the event log only,
// and never calls Orca.
func OrchestrateWait(repoRoot string, opt WaitOptions, out io.Writer) error {
	if err := RequireOrchestrator(repoRoot); err != nil {
		return err
	}
	limit := opt.Timeout
	if limit <= 0 {
		limit = defaultWaitTimeout
	}
	if limit > MaxWaitTimeout {
		return fmt.Errorf("--timeout is at most %s; run the command again to wait longer", MaxWaitTimeout)
	}
	if daemonDisabled() {
		return fmt.Errorf("cannot wait: the sync daemon is off (QRTX_NO_DAEMON=1, CI or --no-daemon), so nothing logs what changes")
	}
	// Makes the run when there is none, so that it starts at the log's end.
	if _, err := updateOrchestrateRun(repoRoot, func(*OrchestrateRun) error { return nil }); err != nil {
		return err
	}
	who := ResolveSession(repoRoot, "", "")
	lease := loadSyncSettings(repoRoot).Lease
	scope := syncScope(repoRoot)
	scopes := map[string]string{}
	for start := orchestrateNow(); ; orchestrateSleep(orchestratePoll) {
		now := orchestrateNow()
		// No hook runs during this call, so it keeps its own lease, and with it
		// the daemon.
		err := withSync(repoRoot, now, syncLockWait, true, func(tx *syncTx) error {
			tx.touchSession(who, lease)
			_, err := ensureDaemonLocked(repoRoot, tx.dir)
			return err
		})
		if err != nil {
			return err
		}
		run, err := ReadOrchestrateRun(repoRoot)
		if err != nil {
			return err
		}
		after := run.Seq
		if opt.Change != "" {
			after = max(after, run.ChangeSeq[opt.Change])
		}
		events, err := EventsAfter(repoRoot, after)
		if err != nil {
			return err
		}
		for _, e := range events {
			if e.Kind != EventTaskProgress && e.Kind != EventAutoLand {
				continue
			}
			if opt.Change != "" && !slices.Contains(strings.Split(e.Change, ", "), opt.Change) {
				continue
			}
			if e.Root != "" {
				if _, ok := scopes[e.Root]; !ok {
					scopes[e.Root] = syncScope(e.Root)
				}
				if scopes[e.Root] != scope {
					continue
				}
			}
			line, err := json.Marshal(e)
			if err != nil {
				return err
			}
			_, err = updateOrchestrateRun(repoRoot, func(r *OrchestrateRun) error {
				if opt.Change == "" {
					r.Seq = e.Seq
					return nil
				}
				if r.ChangeSeq == nil {
					r.ChangeSeq = map[string]int64{}
				}
				r.ChangeSeq[opt.Change] = e.Seq
				return nil
			})
			if err != nil {
				return err
			}
			fmt.Fprintln(out, string(line))
			return nil
		}
		if now.Sub(start) >= limit {
			fmt.Fprintln(out, "timeout")
			return nil
		}
	}
}
