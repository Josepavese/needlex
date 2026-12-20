package service

import (
	"fmt"

	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

// journeyState carries what the state rebuild cannot cover before the render
// runs: journey steps that will not be re-applied and a journal cut that
// shortened the chain. It becomes the honest caveat of the journey receipt.
type journeyState struct {
	partial string
}

// journeyReplaySteps turns the session's live state chain into the render's
// rebuild plan: the steps after the last navigation milestone, each carrying
// the identity a faithful re-application needs. Steps whose text is not
// retained are dropped and reported as a partial rebuild, never replayed
// without their content.
func journeyReplaySteps(session store.ExploreSession) ([]rendering.ActionRequest, string) {
	chain := store.JourneyChain(session.Steps)
	steps := make([]rendering.ActionRequest, 0, len(chain))
	partial := ""
	for _, step := range chain {
		if !step.Replay {
			partial = fmt.Sprintf("journey step %s %s is not replayable (its text is not retained); the state rebuild is partial", step.Action, step.Ref)
			continue
		}
		steps = append(steps, rendering.ActionRequest{
			Action:      step.Action,
			Ref:         step.Ref,
			Key:         step.Key,
			Kind:        step.Kind,
			Name:        step.Name,
			Text:        step.Text,
			Submit:      step.Submit,
			ScrollDY:    step.ScrollDY,
			ExpectedURL: step.ToURL,
		})
	}
	if partial == "" && session.JourneyTruncated {
		partial = "journey journal hit its bound and dropped oldest chain steps; the state rebuild is partial"
	}
	return steps, partial
}
