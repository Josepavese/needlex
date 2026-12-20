package service

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

// ExploreView is the public description of a dialog session. The map itself
// travels with the capture; this is the handle an agent reuses in the next act.
// Milestones count the navigations the journey reached and Chain the transient
// steps a next act will rebuild before acting.
type ExploreView struct {
	ID         string    `json:"id"`
	URL        string    `json:"url,omitempty"`
	Refs       int       `json:"refs"`
	Steps      int       `json:"steps"`
	Milestones int       `json:"milestones,omitempty"`
	Chain      int       `json:"chain,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

var exploreRefPattern = regexp.MustCompile(`^e([0-9]+)$`)

var exploreKindAliases = map[string]string{
	"link":         "link",
	"collegamento": "link",
	"button":       "button",
	"bottone":      "button",
	"pulsante":     "button",
	"input":        "input",
	"campo":        "input",
	"js":           "js",
	"disabled":     "disabled",
	"disabilitato": "disabled",
}

// prepareExploreAction resolves a continuation request against the stored map
// and rewrites the read so it renders the session page, rebuilds the transient
// state the map was captured in, and acts on that one control. The agent never
// supplies a selector or a page expression.
func (s *Service) prepareExploreAction(req *ReadRequest) (store.ExploreSession, journeyState, error) {
	session, err := s.explore.Load(req.SessionID)
	if err != nil {
		return store.ExploreSession{}, journeyState{}, err
	}
	if req.Explore {
		return store.ExploreSession{}, journeyState{}, errors.New("explore_session_conflict: start a session with explore, continue it with session_id, not both")
	}
	if req.Action == nil {
		return store.ExploreSession{}, journeyState{}, errors.New("explore_action_required: a session continuation needs click, type or scroll")
	}
	if strings.TrimSpace(session.URL) == "" {
		return store.ExploreSession{}, journeyState{}, fmt.Errorf("explore_session_empty: %s has no readable URL", session.ID)
	}
	action := *req.Action
	if !strings.EqualFold(strings.TrimSpace(action.Action), rendering.ActionScroll) {
		target, err := resolveExploreTarget(session.Elements, action.Ref)
		if err != nil {
			return store.ExploreSession{}, journeyState{}, err
		}
		action.Ref = target.Ref
		action.Key = target.Key
		action.Kind = target.Kind
		action.Name = target.Name
		if target.Kind == "disabled" {
			return store.ExploreSession{}, journeyState{}, fmt.Errorf("action_target_disabled: %s is disabled", target.Ref)
		}
	}
	req.URL = session.URL
	req.RenderMode = "required"
	req.Action = &action
	replay, partial := journeyReplaySteps(session)
	req.Replay = replay
	return session, journeyState{partial: partial}, nil
}

// resolveExploreTarget accepts the ref printed on the map (e1) or the same
// phrase a person would use (bottone 1, button 2, campo 3). Kind phrases select
// the n-th control of that kind in reading order.
func resolveExploreTarget(elements []store.ExploreElement, raw string) (store.ExploreElement, error) {
	value := strings.TrimSpace(raw)
	value = strings.Trim(value, "[]")
	normalized := strings.ToLower(value)
	if match := exploreRefPattern.FindStringSubmatch(normalized); match != nil {
		index, _ := strconv.Atoi(match[1])
		for _, element := range elements {
			if strings.EqualFold(element.Ref, fmt.Sprintf("e%d", index)) {
				return element, nil
			}
		}
		return store.ExploreElement{}, fmt.Errorf("explore_ref_unknown: %s is not in the current map; read the page again with explore to refresh the refs", value)
	}
	fields := strings.Fields(normalized)
	if len(fields) != 2 {
		return store.ExploreElement{}, fmt.Errorf("explore_ref_unknown: %q is neither a ref (e1) nor a kind and number (button 1)", raw)
	}
	kind, ok := exploreKindAliases[fields[0]]
	if !ok {
		return store.ExploreElement{}, fmt.Errorf("explore_ref_unknown: unknown control kind %q", fields[0])
	}
	position, err := strconv.Atoi(fields[1])
	if err != nil || position < 1 {
		return store.ExploreElement{}, fmt.Errorf("explore_ref_unknown: %q does not name a positive position", raw)
	}
	var matches []store.ExploreElement
	for _, element := range elements {
		countedKind := element.Kind
		if element.Kind == "disabled" {
			countedKind = "disabled"
		}
		if countedKind == kind {
			matches = append(matches, element)
		}
	}
	if len(matches) == 0 {
		return store.ExploreElement{}, fmt.Errorf("explore_ref_unknown: the map has no %s controls", kind)
	}
	if position > len(matches) {
		return store.ExploreElement{}, fmt.Errorf("explore_ref_unknown: the map has %d %s controls, not %d", len(matches), kind, position)
	}
	return matches[position-1], nil
}

// startExplore persists the map an agent just read, so the next call can act on
// a ref instead of guessing a selector.
func (s *Service) startExplore(response *ReadResponse) error {
	if err := requireExploreVisual(response.Visual); err != nil {
		return err
	}
	session := store.ExploreSession{
		URL:      explorePageURL(response, ""),
		Title:    response.Document.Title,
		Elements: exploreElements(response.Visual),
	}
	session.ViewportWidth, session.ViewportHeight = exploreViewport(response.Visual)
	saved, err := s.explore.Save(session)
	if err != nil {
		return err
	}
	response.Explore = exploreView(saved)
	return nil
}

// completeExploreAction records the journey step that led to this capture and
// publishes the rebuilt map. The step keeps the resolved identity and the
// inputs a faithful rebuild needs; a step whose text is not retained records
// its own refusal to be replayed.
func (s *Service) completeExploreAction(response *ReadResponse, session store.ExploreSession, request *rendering.ActionRequest, journey journeyState) error {
	if response.Visual != nil && response.Visual.Interactive != nil {
		session.Elements = exploreElements(response.Visual)
	}
	if response.Action != nil {
		step := store.ExploreStep{
			At:        time.Now().UTC(),
			Action:    response.Action.Action,
			Ref:       response.Action.Ref,
			Key:       response.Action.Key,
			Kind:      response.Action.Kind,
			Name:      response.Action.Name,
			ScrollY:   response.Action.ScrollY,
			Replay:    !response.Action.NotReplayable,
			FromURL:   response.Action.BeforeURL,
			ToURL:     response.Action.AfterURL,
			Navigated: response.Action.Navigated,
		}
		if request != nil {
			step.Text = request.Text
			step.Submit = request.Submit
			step.ScrollDY = request.ScrollDY
		}
		if response.Action.NotReplayable {
			step.Text = ""
		}
		if response.Action.Navigated {
			// A navigation lands on a URL a fresh load reproduces: the next
			// chain starts here and the old truncation no longer applies.
			session.JourneyTruncated = false
		}
		session.Steps = append(session.Steps, step)
	}
	session.URL = explorePageURL(response, session.URL)
	session.Title = response.Document.Title
	if width, height := exploreViewport(response.Visual); width > 0 {
		session.ViewportWidth, session.ViewportHeight = width, height
	}
	saved, err := s.explore.Save(session)
	if err != nil {
		return err
	}
	response.Explore = exploreView(saved)
	if journey.partial != "" {
		if response.Journey == nil {
			response.Journey = &rendering.ReplayResult{}
		}
		response.Journey.Partial = journey.partial
	}
	return nil
}

func requireExploreVisual(capture *rendering.VisualCapture) error {
	if capture == nil || strings.TrimSpace(capture.Error) != "" {
		return errors.New("explore_requires_visual: the capture has no visual evidence to map")
	}
	if capture.Interactive == nil {
		return errors.New("explore_requires_controls: enable visual annotation (visual_annotate=elements) to build a session map")
	}
	if len(exploreElements(capture)) == 0 {
		return errors.New("explore_requires_controls: the capture found no interactive controls")
	}
	return nil
}

// exploreViewport reads the effective layout viewport back from the capture,
// so the session retains what actually rendered rather than what was asked.
func exploreViewport(capture *rendering.VisualCapture) (int, int) {
	if capture == nil {
		return 0, 0
	}
	return capture.ViewportWidth, capture.ViewportHeight
}

func exploreElements(capture *rendering.VisualCapture) []store.ExploreElement {
	if capture == nil || capture.Interactive == nil {
		return nil
	}
	source := capture.Interactive.Window
	if len(source) == 0 {
		source = capture.Interactive.Elements
	}
	elements := make([]store.ExploreElement, 0, len(source))
	for _, element := range source {
		elements = append(elements, store.ExploreElement{
			Ref:  element.Ref,
			Key:  element.Key,
			Kind: element.Kind,
			Name: element.Name,
			Href: element.Href,
		})
	}
	return elements
}

func explorePageURL(response *ReadResponse, fallback string) string {
	if value := strings.TrimSpace(response.Document.FinalURL); value != "" {
		return value
	}
	if value := strings.TrimSpace(response.Document.URL); value != "" {
		return value
	}
	return fallback
}

func exploreView(session store.ExploreSession) *ExploreView {
	milestones := 0
	for _, step := range session.Steps {
		if step.Navigated {
			milestones++
		}
	}
	return &ExploreView{
		ID:         session.ID,
		URL:        session.URL,
		Refs:       len(session.Elements),
		Steps:      len(session.Steps),
		Milestones: milestones,
		Chain:      len(store.JourneyChain(session.Steps)),
		CreatedAt:  session.CreatedAt,
		UpdatedAt:  session.UpdatedAt,
	}
}
