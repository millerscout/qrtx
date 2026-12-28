package qrtx

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// ErrNeedsApproval is in the error of a launch the ask level holds back until
// the caller says the user approved it.
var ErrNeedsApproval = errors.New("needs approval")

// The reasons status shows for a refused launch.
const (
	reasonStopped  = "stopped"
	reasonCap      = "cap"
	reasonDup      = "duplicate"
	reasonUnknown  = "unknown"
	reasonClaimed  = "claimed"
	reasonBusy     = "busy"
	reasonApproval = "needs-approval"
	reasonNoOrca   = "no-orca"
	// reasonNotStartable is a change no launch can be made for as it is.
	reasonNotStartable = "not-startable"
)

// LaunchOptions are the flags of `orchestrate launch`.
type LaunchOptions struct {
	Slug, Role string
	// Approved says the user approved this launch. It is the caller's word.
	Approved bool
	// Forget removes the record of a launch, after the caller checked that no
	// session of it runs.
	Forget bool
}

// orchestrateCaller is the session that runs an orchestrate command, "" when it
// is not known.
func orchestrateCaller() string {
	return orElse(strings.TrimSpace(os.Getenv(orcaSessionEnv)), strings.TrimSpace(os.Getenv("QRTX_SESSION")))
}

// find returns the index of the record of change and role that holds the
// change, a refusal not being one, or -1.
func (r *OrchestrateRun) find(change, role string) int {
	return slices.IndexFunc(r.Launches, func(x OrchestrateRecord) bool {
		return x.Change == change && x.Role == role && x.State != launchRefused
	})
}

// refuse records rec as the last refusal of its change and role.
func (r *OrchestrateRun) refuse(rec OrchestrateRecord, reason string) {
	r.Launches = slices.DeleteFunc(r.Launches, func(x OrchestrateRecord) bool {
		return x.Change == rec.Change && x.Role == rec.Role && x.State == launchRefused
	})
	rec.State, rec.Reason = launchRefused, reason
	r.Launches = append(r.Launches, rec)
}

// OrchestrateLaunch starts the session of one change in role, once. It alone
// checks the level, the cap and duplicates; a launch is never repeated.
func OrchestrateLaunch(repoRoot string, opt LaunchOptions, now time.Time, out io.Writer) error {
	if err := RequireOrchestrator(repoRoot); err != nil {
		return err
	}
	slug, role := strings.TrimSpace(opt.Slug), orElse(opt.Role, HandoffRoleBuild)
	if !ValidChangeSlug(slug) {
		return fmt.Errorf("invalid change slug %q", slug)
	}
	if _, err := HandoffPromptFor(slug, role); err != nil {
		return err
	}
	if opt.Forget {
		_, err := updateOrchestrateRun(repoRoot, func(r *OrchestrateRun) error {
			i := r.find(slug, role)
			if i < 0 {
				return fmt.Errorf("no launch of %s (%s) is recorded", slug, role)
			}
			// A young one may still be in flight; an old one was left by a crash.
			if x := r.Launches[i]; x.State == launchLaunching && now.Sub(x.At) < orcaReadyWait+orcaLaunchTimeout {
				return fmt.Errorf("the launch of %s (%s) may still be running; try again in a few minutes", slug, role)
			}
			// The refusals that the record caused go with it.
			r.Launches = slices.DeleteFunc(r.Launches, func(x OrchestrateRecord) bool {
				return x.Change == slug && x.Role == role
			})
			return nil
		})
		if err == nil {
			fmt.Fprintf(out, "orchestrate: forgot the %s launch of %s\n", role, slug)
		}
		return err
	}

	rec := OrchestrateRecord{Change: slug, Role: role, Approved: opt.Approved, State: launchLaunching, At: now}
	if err := reserveLaunch(repoRoot, rec); err != nil {
		return err
	}
	// From here to the Orca launch, a refusal gives the reservation back.
	refuse := func(reason string, why error) error {
		_, err := updateOrchestrateRun(repoRoot, func(r *OrchestrateRun) error {
			if i := r.find(slug, role); i >= 0 {
				r.Launches = slices.Delete(r.Launches, i, i+1)
				r.Used = max(r.Used-1, 0)
			}
			r.refuse(rec, reason)
			return nil
		})
		return errors.Join(why, err)
	}

	caller := orchestrateCaller()
	plan, err := PlanOrcaStart(repoRoot, slug, "", SessionInfo{ID: caller}, now)
	if err != nil {
		var held *claimRefusal
		if errors.As(err, &held) {
			return refuse(reasonClaimed, err)
		}
		return refuse(reasonNotStartable, err)
	}
	if plan.Checkout == "" {
		return refuse(reasonNotStartable, fmt.Errorf("no checkout holds change %s: `%s workspace start %s` makes one and starts it", slug, CLIName, slug))
	}
	cli, looked := findOrcaCLI()
	if cli == "" {
		return refuse(reasonNoOrca, fmt.Errorf("no Orca CLI found (looked for %s); nothing was started", strings.Join(looked, ", ")))
	}
	if err := orcaReady(cli); err != nil {
		return refuse(reasonNoOrca, err)
	}
	busy, err := orcaBusyAgent(cli)
	if err != nil {
		return refuse(reasonNoOrca, err)
	}
	for _, a := range busy {
		if caller != "" && a.session == caller {
			continue
		}
		if a.path == "" {
			return refuse(reasonBusy, fmt.Errorf("orca agent list: unreadable worktreeId %q", a.id))
		}
		if slices.Contains(plan.guard, a.path) {
			return refuse(reasonBusy, fmt.Errorf("an agent is %s in %s (%q); not starting a second writer", a.state, a.path, a.title))
		}
	}
	h, err := WriteHandoffRole(plan.Checkout, slug, caller, role, false, now)
	if err != nil {
		return refuse(reasonNotStartable, err)
	}

	cfg, cfgErr := LoadRepoConfig(repoRoot)
	model, effort := handoffModelEffort(cfg, cfgErr)
	id, launchErr := chainStartSession(cli, plan.Checkout, h.Prompt, model, effort, slug, role, "orchestrate", out)
	state := launchStarted
	if launchErr != nil {
		state = launchUnknown
	}
	_, err = updateOrchestrateRun(repoRoot, func(r *OrchestrateRun) error {
		if i := r.find(slug, role); i >= 0 {
			r.Launches[i].State, r.Launches[i].Session = state, id
		}
		return nil
	})
	// The launch is made: an event that cannot be written does not undo it.
	evErr := withSync(repoRoot, now, syncLockWait, true, func(tx *syncTx) error {
		approval := "not approved"
		if opt.Approved {
			approval = "approved"
		}
		tx.emit(SyncEvent{Session: caller, Kind: EventOrchestrate, Root: canonicalRoot(repoRoot), Change: slug,
			Worktree: plan.Checkout, Branch: plan.Branch, Detail: fmt.Sprintf("%s %s, %s", role, state, approval)})
		return nil
	})
	if evErr != nil {
		fmt.Fprintf(out, "orchestrate: the event was not written: %v\n", evErr)
	}
	return errors.Join(launchErr, err)
}

// reserveLaunch records rec before anything is started, so that two launches
// at once start one session, or refuses it and records why.
func reserveLaunch(repoRoot string, rec OrchestrateRecord) error {
	var refused error
	_, err := updateOrchestrateRun(repoRoot, func(r *OrchestrateRun) error {
		i := r.find(rec.Change, rec.Role)
		var reason string
		switch {
		case r.Level == OrchestrateStop:
			reason, refused = reasonStopped, fmt.Errorf("stopped: the level is stop, so nothing starts; `%s orchestrate level ask` or `level auto --cap N` goes on", CLIName)
		case i >= 0:
			state := r.Launches[i].State
			reason = reasonDup
			if state == launchUnknown {
				reason = reasonUnknown
			}
			refused = fmt.Errorf("a launch of %s (%s) is recorded as %s; when `orca agent list` shows no session of it, `%s orchestrate launch %s --role %s --forget` removes the record", rec.Change, rec.Role, state, CLIName, rec.Change, rec.Role)
		case r.Level != OrchestrateAuto && !rec.Approved:
			reason, refused = reasonApproval, fmt.Errorf("%w: %s %s", ErrNeedsApproval, rec.Change, rec.Role)
		case r.Level == OrchestrateAuto && r.Used >= r.Cap:
			reason, refused = reasonCap, fmt.Errorf("cap reached (%d)", r.Cap)
		}
		if refused != nil {
			r.refuse(rec, reason)
			return nil
		}
		r.Launches = slices.DeleteFunc(r.Launches, func(x OrchestrateRecord) bool {
			return x.Change == rec.Change && x.Role == rec.Role
		})
		r.Launches = append(r.Launches, rec)
		r.Used++
		return nil
	})
	return errors.Join(refused, err)
}
