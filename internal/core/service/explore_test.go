package service

import (
	"strings"
	"testing"
	"time"

	"github.com/josepavese/needlex/internal/core"
	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

func exploreTestElements() []store.ExploreElement {
	return []store.ExploreElement{
		{Ref: "e1", Key: "k1", Kind: "link", Name: "Guide"},
		{Ref: "e2", Key: "k2", Kind: "button", Name: "Sign in"},
		{Ref: "e3", Key: "k3", Kind: "button", Name: "Search"},
		{Ref: "e4", Key: "k4", Kind: "input", Name: "Query"},
		{Ref: "e5", Key: "k5", Kind: "disabled", Name: "Archive"},
	}
}

func TestResolveExploreTarget(t *testing.T) {
	elements := exploreTestElements()
	cases := []struct {
		raw  string
		want string
	}{
		{"e3", "e3"},
		{"E3", "e3"},
		{"[e4]", "e4"},
		{"bottone 1", "e2"},
		{"pulsante 2", "e3"},
		{"button 2", "e3"},
		{"campo 1", "e4"},
		{"input 1", "e4"},
		{"disabilitato 1", "e5"},
		{"link 1", "e1"},
	}
	for _, test := range cases {
		got, err := resolveExploreTarget(elements, test.raw)
		if err != nil {
			t.Fatalf("resolveExploreTarget(%q): %v", test.raw, err)
		}
		if got.Ref != test.want {
			t.Fatalf("resolveExploreTarget(%q) = %s, want %s", test.raw, got.Ref, test.want)
		}
	}
}

func TestResolveExploreTargetRefusesUnknownTargets(t *testing.T) {
	elements := exploreTestElements()
	cases := []struct {
		raw  string
		want string
	}{
		{"e9", "not in the current map"},
		{"bottone 3", "not 3"},
		{"campo 9", "not 9"},
		{"link 2", "not 2"},
		{"js 1", "no js controls"},
		{"1", "neither a ref"},
		{"pulsante zero", "positive position"},
		{"menu 1", "unknown control kind"},
		{"", "neither a ref"},
	}
	for _, test := range cases {
		_, err := resolveExploreTarget(elements, test.raw)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("resolveExploreTarget(%q) error = %v, want %q", test.raw, err, test.want)
		}
	}
}

func TestExploreElementsPrefersTheWholeCapture(t *testing.T) {
	capture := &rendering.VisualCapture{Interactive: &rendering.VisualInteractive{
		Elements: []rendering.VisualElement{{Ref: "e1", Kind: "link"}},
		Window:   []rendering.VisualElement{{Ref: "e1", Kind: "link"}, {Ref: "e2", Kind: "button"}},
	}}
	got := exploreElements(capture)
	if len(got) != 2 || got[1].Ref != "e2" {
		t.Fatalf("exploreElements = %+v, want the complete capture", got)
	}
	if elements := exploreElements(nil); len(elements) != 0 {
		t.Fatalf("exploreElements(nil) = %+v", elements)
	}
}

func TestExploreViewReportsTheMap(t *testing.T) {
	view := exploreView(store.ExploreSession{
		ID:        "exp_test0001",
		URL:       "https://example.com",
		Elements:  exploreTestElements(),
		Steps:     []store.ExploreStep{{Action: "click"}},
		CreatedAt: time.Now().UTC(),
	})
	if view.Refs != 5 || view.Steps != 1 || view.ID != "exp_test0001" {
		t.Fatalf("exploreView = %+v", view)
	}
}

func TestRequireExploreVisualExplainsMissingMap(t *testing.T) {
	if err := requireExploreVisual(nil); err == nil || !strings.Contains(err.Error(), "explore_requires_visual") {
		t.Fatalf("nil capture error = %v", err)
	}
	capture := &rendering.VisualCapture{Interactive: &rendering.VisualInteractive{}}
	if err := requireExploreVisual(capture); err == nil || !strings.Contains(err.Error(), "explore_requires_controls") {
		t.Fatalf("empty map error = %v", err)
	}
}

func TestExploreSessionRetainsTheEffectiveViewport(t *testing.T) {
	service := &Service{explore: store.NewExploreStore(t.TempDir())}
	response := &ReadResponse{
		Document: core.Document{Title: "Fixture"},
		Visual: &rendering.VisualCapture{
			Capture:        "viewport",
			ViewportWidth:  390,
			ViewportHeight: 844,
			Interactive: &rendering.VisualInteractive{
				Elements: []rendering.VisualElement{{Ref: "e1", Kind: "button", Name: "Decline cookies"}},
			},
		},
	}
	if err := service.startExplore(response); err != nil {
		t.Fatalf("startExplore: %v", err)
	}
	session, err := service.explore.Load(response.Explore.ID)
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	if session.ViewportWidth != 390 || session.ViewportHeight != 844 {
		t.Fatalf("session viewport = %dx%d, want the effective 390x844", session.ViewportWidth, session.ViewportHeight)
	}
	// A later step without capture evidence must not lose the retained size.
	response = &ReadResponse{
		Document: core.Document{Title: "Fixture"},
		Visual:   &rendering.VisualCapture{Capture: "viewport", Interactive: &rendering.VisualInteractive{Elements: []rendering.VisualElement{{Ref: "e1", Kind: "button"}}}},
		Action:   &rendering.ActionResult{Action: "click", Ref: "e1"},
	}
	if err := service.completeExploreAction(response, session, nil, journeyState{}); err != nil {
		t.Fatalf("completeExploreAction: %v", err)
	}
	session, _ = service.explore.Load(session.ID)
	if session.ViewportWidth != 390 || session.ViewportHeight != 844 {
		t.Fatalf("session viewport after act = %dx%d, want the retained 390x844", session.ViewportWidth, session.ViewportHeight)
	}
	// An explicit override on an act sticks for the steps that follow.
	response = &ReadResponse{
		Document: core.Document{Title: "Fixture"},
		Visual:   &rendering.VisualCapture{Capture: "viewport", ViewportWidth: 1440, ViewportHeight: 900, Interactive: &rendering.VisualInteractive{Elements: []rendering.VisualElement{{Ref: "e1", Kind: "button"}}}},
		Action:   &rendering.ActionResult{Action: "click", Ref: "e1"},
	}
	if err := service.completeExploreAction(response, session, nil, journeyState{}); err != nil {
		t.Fatalf("completeExploreAction override: %v", err)
	}
	session, _ = service.explore.Load(session.ID)
	if session.ViewportWidth != 1440 || session.ViewportHeight != 900 {
		t.Fatalf("session viewport after override = %dx%d, want 1440x900", session.ViewportWidth, session.ViewportHeight)
	}
}

func TestExplorePageURLFallsBackToTheDocumentURL(t *testing.T) {
	response := &ReadResponse{Document: core.Document{URL: "https://example.com/a"}}
	if got := explorePageURL(response, "https://fallback"); got != "https://example.com/a" {
		t.Fatalf("explorePageURL = %q", got)
	}
	if got := explorePageURL(&ReadResponse{}, "https://fallback"); got != "https://fallback" {
		t.Fatalf("explorePageURL fallback = %q", got)
	}
}

func TestJourneyReplayStepsMapTheLiveChain(t *testing.T) {
	session := store.ExploreSession{
		Steps: []store.ExploreStep{
			{Action: "click", Ref: "e1", Key: "k1", Kind: "link", Name: "Docs", Navigated: true, Replay: true, ToURL: "https://example.com/docs"},
			{Action: "type", Ref: "e2", Key: "k2", Kind: "input", Name: "Password", Text: "segreto", Replay: false, ToURL: "https://example.com/docs"},
			{Action: "click", Ref: "e3", Key: "k3", Kind: "button", Name: "Open menu", Replay: true, ToURL: "https://example.com/docs"},
			{Action: "scroll", ScrollDY: 800, Replay: true, ToURL: "https://example.com/docs"},
		},
	}
	steps, partial := journeyReplaySteps(session)
	if len(steps) != 2 {
		t.Fatalf("replay steps = %+v, want the chain without the retained-secret step", steps)
	}
	if steps[0].Key != "k3" || steps[0].ExpectedURL != "https://example.com/docs" {
		t.Fatalf("replay step = %+v, want the resolved identity and landing URL", steps[0])
	}
	if steps[1].Action != rendering.ActionScroll || steps[1].ScrollDY != 800 {
		t.Fatalf("replay step = %+v, want the recorded scroll delta", steps[1])
	}
	if !strings.Contains(partial, "not replayable") {
		t.Fatalf("partial = %q, want the dropped secret step reported", partial)
	}

	session = store.ExploreSession{
		JourneyTruncated: true,
		Steps:            []store.ExploreStep{{Action: "click", Ref: "e1", Replay: true}},
	}
	_, partial = journeyReplaySteps(session)
	if !strings.Contains(partial, "bound") {
		t.Fatalf("partial = %q, want the journal bound reported", partial)
	}
}

func TestPrepareExploreActionScrollTargetsNoControl(t *testing.T) {
	service := &Service{explore: store.NewExploreStore(t.TempDir())}
	saved, err := service.explore.Save(store.ExploreSession{
		URL:      "https://example.com",
		Elements: []store.ExploreElement{{Ref: "e1", Kind: "button", Name: "Go"}},
	})
	if err != nil {
		t.Fatalf("save session: %v", err)
	}
	req := &ReadRequest{SessionID: saved.ID, Action: &rendering.ActionRequest{Action: rendering.ActionScroll, ScrollDY: 400}}
	if _, _, err := service.prepareExploreAction(req); err != nil {
		t.Fatalf("prepareExploreAction scroll: %v", err)
	}
	if req.Action.Action != rendering.ActionScroll || req.Action.ScrollDY != 400 {
		t.Fatalf("action = %+v, want the scroll carried through", req.Action)
	}
	if req.RenderMode != "required" || req.URL != "https://example.com" {
		t.Fatalf("request = url=%q render=%q, want the session page rendered", req.URL, req.RenderMode)
	}

	req = &ReadRequest{SessionID: saved.ID, Action: &rendering.ActionRequest{Action: rendering.ActionClick, Ref: "e9"}}
	if _, _, err := service.prepareExploreAction(req); err == nil || !strings.Contains(err.Error(), "explore_ref_unknown") {
		t.Fatalf("unknown ref error = %v, want explore_ref_unknown", err)
	}
}
