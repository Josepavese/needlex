package rendering

import (
	"context"
	"fmt"
	"strings"
)

// Journey replay rebuilds the transient page state a dialog session recorded
// (open menus, toggles, typed fields, lazy-loaded content) before the current
// action lands, so an action addresses the map it was chosen from even though
// every act opens the page fresh. It is state rebuild, not authorization: each
// step re-resolves its target on the current page and is skipped with a reason
// when it cannot be re-applied, never silently replaced by a different control.

const (
	ReplayOutcomeOK       = "ok"
	ReplayOutcomeSkipped  = "skipped"
	ReplayOutcomeDiverged = "diverged"
)

// ReplayStepResult is the receipt of one journey step re-applied during the
// state rebuild.
type ReplayStepResult struct {
	Action  string `json:"action"`
	Ref     string `json:"ref,omitempty"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

// ReplayResult reports how the state was rebuilt before the current action:
// which journey steps were re-applied, which could not be, and why. A rebuild
// is never silent about what it failed to restore, so an agent can tell a
// complete rebuild from a page that only looks right.
type ReplayResult struct {
	Steps    []ReplayStepResult `json:"steps,omitempty"`
	Replayed int                `json:"replayed"`
	Skipped  int                `json:"skipped"`
	Diverged bool               `json:"diverged,omitempty"`
	// Partial names why the rebuild could not be complete even before replay:
	// a journal cut mid-chain or a step whose text is not retained.
	Partial string `json:"partial,omitempty"`
}

// replayJourney re-applies the recorded steps after the page settled and
// before the current action runs. A step that lands on a different URL than it
// did originally stops the rebuild there (journey_diverge): replaying the rest
// onto a different page would fake state the agent never saw.
func (r chromiumRenderer) replayJourney(ctx context.Context, cdp *cdpClient, sessionID string, collector *networkCollector, interceptor *fetchInterceptor, req Request) *ReplayResult {
	result := &ReplayResult{}
	for i, step := range req.Replay {
		outcome := ReplayStepResult{Action: normalizeActionKind(step.Action), Ref: strings.TrimSpace(step.Ref)}
		applied := &ActionResult{}
		err := applyAction(ctx, cdp, sessionID, collector, interceptor, req, step, outcome.Action, applied)
		switch {
		case outcome.Action == "":
			outcome.Outcome = ReplayOutcomeSkipped
			outcome.Reason = fmt.Sprintf("action_unsupported: %q", step.Action)
		case err != nil:
			outcome.Outcome = ReplayOutcomeSkipped
			outcome.Reason = err.Error()
		case step.ExpectedURL != "" && applied.AfterURL != "" && applied.AfterURL != step.ExpectedURL:
			outcome.Outcome = ReplayOutcomeDiverged
			outcome.Reason = fmt.Sprintf("journey_diverge: the step landed on %s, not on %s", applied.AfterURL, step.ExpectedURL)
			result.Diverged = true
		default:
			outcome.Outcome = ReplayOutcomeOK
			result.Replayed++
		}
		if outcome.Outcome != ReplayOutcomeOK {
			result.Skipped++
		}
		result.Steps = append(result.Steps, outcome)
		if outcome.Outcome == ReplayOutcomeDiverged {
			for _, rest := range req.Replay[i+1:] {
				result.Steps = append(result.Steps, ReplayStepResult{
					Action:  normalizeActionKind(rest.Action),
					Ref:     strings.TrimSpace(rest.Ref),
					Outcome: ReplayOutcomeSkipped,
					Reason:  "journey_diverge: an earlier step landed on a different page",
				})
				result.Skipped++
			}
			break
		}
	}
	return result
}
