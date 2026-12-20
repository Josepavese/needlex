package transport

import (
	"fmt"
	"io"
	"strings"

	"github.com/josepavese/needlex/internal/config"
	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

// loadExploreSession reads the dialog handle before a surface builds its
// request: the stored URL scopes cookies and the capture destination.
func (r Runner) loadExploreSession(id string) (store.ExploreSession, error) {
	session, err := store.NewExploreStore(r.storeRoot).Load(strings.TrimSpace(id))
	if err != nil {
		return store.ExploreSession{}, err
	}
	return session, nil
}

// actVisualRequest captures the page an action lands on. The new map is the
// next step's map, so it always carries annotation. A responsive dialog keeps
// the CSS viewport the session has been rendering in; an explicit override on
// the act call wins and is bounded by the same limits as on a read.
func (r Runner) actVisualRequest(cfg config.Config, session store.ExploreSession, viewportWidth, viewportHeight int) (rendering.VisualRequest, error) {
	if viewportWidth == 0 && viewportHeight == 0 {
		viewportWidth, viewportHeight = session.ViewportWidth, session.ViewportHeight
	}
	return visualRequest(visualOptions{
		Mode:           string(rendering.VisualViewport),
		Render:         "required",
		ViewportWidth:  viewportWidth,
		ViewportHeight: viewportHeight,
	}, cfg, r.storeRoot, session.URL)
}

// actionFromSurfaces maps the caller phrases (--click/--type/--scroll on the
// CLI, action/ref/text/scroll_px in MCP) to the renderer contract. The ref is
// resolved against the stored map by the service; a scroll targets no control
// and only moves the viewport by a bounded delta.
func actionFromSurfaces(action, ref, text string, submit bool, scrollDY int) (*rendering.ActionRequest, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	ref = strings.TrimSpace(ref)
	switch action {
	case rendering.ActionClick:
		if ref == "" {
			return nil, fmt.Errorf("act requires a ref: e1, or a kind and position such as bottone 1")
		}
		return &rendering.ActionRequest{Action: rendering.ActionClick, Ref: ref}, nil
	case rendering.ActionType:
		if ref == "" {
			return nil, fmt.Errorf("act requires a ref: e1, or a kind and position such as campo 2")
		}
		if strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("act type requires the text to enter")
		}
		return &rendering.ActionRequest{Action: rendering.ActionType, Ref: ref, Text: text, Submit: submit}, nil
	case rendering.ActionScroll:
		if scrollDY == 0 {
			return nil, fmt.Errorf("act scroll requires a non-zero viewport delta in CSS pixels")
		}
		return &rendering.ActionRequest{Action: rendering.ActionScroll, ScrollDY: scrollDY}, nil
	default:
		return nil, fmt.Errorf("act action must be click, type or scroll")
	}
}

// renderActionText is the human receipt of one step: what was clicked, where it
// landed, and whether the page actually navigated.
func renderActionText(w io.Writer, action *rendering.ActionResult) {
	if action == nil {
		return
	}
	fmt.Fprintf(w, "Action: %s", action.Action)
	if action.Ref != "" {
		fmt.Fprintf(w, " %s", action.Ref)
	}
	if action.Kind != "" {
		fmt.Fprintf(w, " kind=%s", action.Kind)
	}
	if action.Name != "" {
		fmt.Fprintf(w, " name=%q", action.Name)
	}
	if action.Action == rendering.ActionScroll {
		fmt.Fprintf(w, " scroll_y=%.0f", action.ScrollY)
	}
	fmt.Fprintf(w, " navigated=%t", action.Navigated)
	if action.DurationMS > 0 {
		fmt.Fprintf(w, " duration=%dms", action.DurationMS)
	}
	if action.Error != "" {
		fmt.Fprintf(w, " error=%s", action.Error)
	}
	fmt.Fprintln(w)
}

// renderJourneyText is the human receipt of the state rebuild: what was
// re-applied before the action and what could not be.
func renderJourneyText(w io.Writer, journey *rendering.ReplayResult) {
	if journey == nil {
		return
	}
	fmt.Fprintf(w, "Journey: rebuilt replayed=%d skipped=%d diverged=%t\n", journey.Replayed, journey.Skipped, journey.Diverged)
	for _, step := range journey.Steps {
		if step.Outcome == rendering.ReplayOutcomeOK {
			continue
		}
		fmt.Fprintf(w, "  %s %s: %s %s\n", step.Action, step.Ref, step.Outcome, step.Reason)
	}
	if journey.Partial != "" {
		fmt.Fprintf(w, "  partial: %s\n", journey.Partial)
	}
}

// renderExploreText names the dialog handle an agent reuses for the next step.
func renderExploreText(w io.Writer, explore *coreservice.ExploreView) {
	if explore == nil {
		return
	}
	fmt.Fprintf(w, "Session: %s refs=%d steps=%d milestones=%d chain=%d url=%s\n", explore.ID, explore.Refs, explore.Steps, explore.Milestones, explore.Chain, explore.URL)
}
