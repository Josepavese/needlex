package transport

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/josepavese/needlex/internal/config"
	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

func TestActionFromSurfaces(t *testing.T) {
	click, err := actionFromSurfaces("click", " bottone 1 ", "", false, 0)
	if err != nil || click.Action != rendering.ActionClick || click.Ref != "bottone 1" {
		t.Fatalf("click = %+v, %v", click, err)
	}
	typed, err := actionFromSurfaces("type", "e3", "Milano", true, 0)
	if err != nil || typed.Action != rendering.ActionType || typed.Text != "Milano" || !typed.Submit {
		t.Fatalf("type = %+v, %v", typed, err)
	}
	if _, err := actionFromSurfaces("type", "e3", "", false, 0); err == nil {
		t.Fatal("type without text accepted")
	}
	if _, err := actionFromSurfaces("click", "", "", false, 0); err == nil {
		t.Fatal("empty ref accepted")
	}
	scrolled, err := actionFromSurfaces("scroll", "", "", false, 800)
	if err != nil || scrolled.Action != rendering.ActionScroll || scrolled.ScrollDY != 800 {
		t.Fatalf("scroll = %+v, %v", scrolled, err)
	}
	if _, err := actionFromSurfaces("scroll", "", "", false, 0); err == nil {
		t.Fatal("scroll without a delta accepted")
	}
	if _, err := actionFromSurfaces("tap", "e1", "", false, 0); err == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestRenderActionAndSessionText(t *testing.T) {
	var buffer bytes.Buffer
	renderActionText(&buffer, &rendering.ActionResult{
		Action: "click", Ref: "e4", Kind: "button", Name: "Search",
		Navigated: true, DurationMS: 120,
	})
	text := buffer.String()
	for _, want := range []string{"Action: click e4", "kind=button", "navigated=true", "120ms"} {
		if !strings.Contains(text, want) {
			t.Fatalf("action text %q missing %q", text, want)
		}
	}
	buffer.Reset()
	renderExploreText(&buffer, &coreservice.ExploreView{ID: "exp_test0001", Refs: 12, Steps: 2, URL: "https://example.com"})
	if !strings.Contains(buffer.String(), "Session: exp_test0001 refs=12 steps=2") {
		t.Fatalf("session text = %q", buffer.String())
	}
}

func TestCompactReadResponseCarriesDialog(t *testing.T) {
	resp := coreservice.ReadResponse{
		Action:  &rendering.ActionResult{Action: "type", Ref: "e2", Navigated: false},
		Explore: &coreservice.ExploreView{ID: "exp_test0001", Refs: 3, Steps: 1, UpdatedAt: time.Now().UTC()},
	}
	compact := compactReadResponse(resp)
	if compact.Action == nil || compact.Action.Ref != "e2" {
		t.Fatalf("compact action = %+v", compact.Action)
	}
	if compact.Explore == nil || compact.Explore.ID != "exp_test0001" {
		t.Fatalf("compact explore = %+v", compact.Explore)
	}
}

func TestCompactJourneyReportsRebuildHealth(t *testing.T) {
	full := compactJourneyFor(&rendering.ReplayResult{Replayed: 2})
	if full == nil || full.Rebuilt != "full" || full.Skipped != 0 {
		t.Fatalf("full journey = %+v", full)
	}
	partial := compactJourneyFor(&rendering.ReplayResult{
		Replayed: 1,
		Skipped:  1,
		Partial:  "journey journal hit its bound",
		Steps: []rendering.ReplayStepResult{
			{Action: "click", Ref: "e3", Outcome: rendering.ReplayOutcomeSkipped, Reason: "action_ref_stale"},
			{Action: "click", Ref: "e4", Outcome: rendering.ReplayOutcomeOK},
		},
	})
	if partial.Rebuilt != "partial" || partial.Partial == "" {
		t.Fatalf("partial journey = %+v, want the rebuild marked partial", partial)
	}
	if len(partial.SkippedRefs) != 1 || partial.SkippedRefs[0] != "e3" {
		t.Fatalf("skipped refs = %v, want the unrestorable control named", partial.SkippedRefs)
	}
	if compactJourneyFor(nil) != nil {
		t.Fatal("a session with nothing to rebuild must carry no journey block")
	}
}

func TestJourneyCommandShowsTheRecordedSteps(t *testing.T) {
	runner := Runner{loadConfig: config.Load, storeRoot: t.TempDir()}
	saved, err := store.NewExploreStore(runner.storeRoot).Save(store.ExploreSession{
		URL: "https://example.com/docs",
		Steps: []store.ExploreStep{
			{Action: "click", Ref: "e1", Kind: "link", Name: "Docs", Navigated: true, Replay: true, FromURL: "https://example.com", ToURL: "https://example.com/docs"},
			{Action: "type", Ref: "e2", Kind: "input", Name: "Password", Replay: false},
			{Action: "scroll", Ref: "", ScrollDY: 800, ScrollY: 800, Replay: true},
		},
	})
	if err != nil {
		t.Fatalf("save session: %v", err)
	}

	var out, errOut bytes.Buffer
	if code := runner.runJourney([]string{saved.ID}, &out, &errOut); code != 0 {
		t.Fatalf("journey exit %d: %s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{"steps=3", "milestones=1", "> click e1", "not-replayable", "dy=800"} {
		if !strings.Contains(text, want) {
			t.Fatalf("journey text %q missing %q", text, want)
		}
	}

	out.Reset()
	if code := runner.runJourney([]string{saved.ID, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("journey --json exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"needlex.explore.v2"`) || !strings.Contains(out.String(), "https://example.com/docs") {
		t.Fatalf("journey json = %q", out.String())
	}

	if code := runner.runJourney([]string{"exp_missing01"}, &out, &errOut); code == 0 {
		t.Fatal("a missing session was accepted")
	}
}
