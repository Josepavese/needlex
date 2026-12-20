package rendering

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// journeyFixture is the state-rebuild regression page. Opening the menu is a
// transient DOM change with no URL and no cookie, and the menu controls are
// created by script, so they do not exist at all on a fresh load: a second
// action can only land if the journey replay actually rebuilt the state.
func journeyFixture(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/next" {
			fmt.Fprint(w, `<!doctype html><title>Next page</title><main><h1>Next page</h1></main>`)
			return
		}
		fmt.Fprint(w, `<!doctype html><title>Journey fixture</title>
<main>
<h1>Journey fixture</h1>
<p>Opening the menu mutates only transient DOM state: no navigation and no cookie carries it to a later call.</p>
<button onclick="const d=document.createElement('div'); d.id='menu'; d.innerHTML='<button>Load more</button><button>Second entry</button>'; document.getElementById('slot').appendChild(d)">Open menu</button>
<div id="slot"></div>
<p id="result">idle</p>
<a href="/next">Next page</a>
</main>`)
	}))
	t.Cleanup(server.Close)
	return server
}

// TestJourneyReplayRebuildsTransientState is the dialog regression: a control
// that only exists in rebuilt transient state is unreachable without the
// journey replay and reachable with it, and the rebuild receipt says what was
// re-applied.
func TestJourneyReplayRebuildsTransientState(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := journeyFixture(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	ctx := context.Background()

	_, err := renderer.Render(ctx, Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Action:  &ActionRequest{Action: ActionClick, Ref: "e2", Kind: "button", Name: "Load more"},
	})
	if err == nil {
		t.Fatal("a transient menu control was actionable without a state rebuild")
	}

	page, err := renderer.Render(ctx, Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Replay: []ActionRequest{
			{Action: ActionClick, Ref: "e1", Kind: "button", Name: "Open menu", ExpectedURL: server.URL + "/"},
		},
		Action: &ActionRequest{Action: ActionClick, Ref: "e2", Kind: "button", Name: "Load more"},
	})
	if err != nil {
		t.Fatalf("render with journey replay: %v", err)
	}
	if page.Replay == nil || page.Replay.Replayed != 1 || page.Replay.Skipped != 0 || page.Replay.Diverged {
		t.Fatalf("journey receipt = %+v, want one rebuilt step", page.Replay)
	}
	if page.Action == nil || page.Action.Error != "" || page.Action.Navigated {
		t.Fatalf("action receipt = %+v, want a clean non-navigating click", page.Action)
	}
	if !strings.Contains(page.HTML, "Load more") {
		t.Fatal("the replayed menu state is missing from the captured page")
	}
}

// TestJourneyReplaySkipsUnrestorableStepsAndSaysSo keeps the rebuild honest:
// a step that no longer resolves is skipped with its reason and the rest of
// the rebuild still runs.
func TestJourneyReplaySkipsUnrestorableStepsAndSaysSo(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := journeyFixture(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Replay: []ActionRequest{
			{Action: ActionClick, Ref: "e1", Kind: "button", Name: "No such control", ExpectedURL: server.URL + "/"},
			{Action: ActionClick, Ref: "e1", Kind: "button", Name: "Open menu", ExpectedURL: server.URL + "/"},
		},
		Action: &ActionRequest{Action: ActionClick, Ref: "e2", Kind: "button", Name: "Second entry"},
	})
	if err != nil {
		t.Fatalf("render with journey replay: %v", err)
	}
	if page.Replay == nil || page.Replay.Replayed != 1 || page.Replay.Skipped != 1 {
		t.Fatalf("journey receipt = %+v, want one rebuilt and one skipped step", page.Replay)
	}
	if page.Replay.Steps[0].Outcome != ReplayOutcomeSkipped || page.Replay.Steps[0].Reason == "" {
		t.Fatalf("skipped step = %+v, want an explicit reason", page.Replay.Steps[0])
	}
	if page.Action == nil || page.Action.Name != "Second entry" {
		t.Fatalf("action receipt = %+v, want the action to land after a partial rebuild", page.Action)
	}
}

// TestJourneyReplayStopsAtDivergence refuses to rebuild onto a page the agent
// never saw: a step landing somewhere else stops the replay and marks the
// remaining steps as not rebuilt.
func TestJourneyReplayStopsAtDivergence(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := journeyFixture(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Replay: []ActionRequest{
			{Action: ActionClick, Ref: "e3", Kind: "link", Name: "Next page", ExpectedURL: server.URL + "/never"},
			{Action: ActionClick, Ref: "e1", Kind: "button", Name: "Open menu"},
		},
		Action: &ActionRequest{Action: ActionScroll, ScrollDY: 120},
	})
	if err != nil {
		t.Fatalf("render with diverging replay: %v", err)
	}
	if page.Replay == nil || !page.Replay.Diverged || page.Replay.Replayed != 0 {
		t.Fatalf("journey receipt = %+v, want divergence with nothing rebuilt", page.Replay)
	}
	if len(page.Replay.Steps) != 2 || page.Replay.Steps[1].Outcome != ReplayOutcomeSkipped {
		t.Fatalf("journey steps = %+v, want the rest marked as not rebuilt", page.Replay.Steps)
	}
	if !strings.Contains(page.Replay.Steps[0].Reason, "journey_diverge") {
		t.Fatalf("divergence reason = %q", page.Replay.Steps[0].Reason)
	}
}

// TestExecRendererScrollAction proves the feed primitive: a scroll moves the
// viewport, reports where it landed, and its lazy content is captured without
// any navigation.
func TestExecRendererScrollAction(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Scroll fixture</title>
<main>
<p>Feed fixture with a tall runway so the viewport can actually move.</p>
<div style="height: 2500px">runway</div>
<p id="lazy">below the fold</p>
<script>
window.addEventListener('scroll', () => {
  if (window.scrollY > 200) {
    document.getElementById('lazy').textContent = 'lazy content loaded';
  }
});
</script>
</main>`)
	}))
	t.Cleanup(server.Close)
	renderer := testRenderer(browserPath, 60*time.Second)

	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Action:  &ActionRequest{Action: ActionScroll, ScrollDY: 800},
	})
	if err != nil {
		t.Fatalf("render with scroll action: %v", err)
	}
	if page.Action == nil || page.Action.Action != ActionScroll || page.Action.Navigated {
		t.Fatalf("scroll receipt = %+v, want a clean non-navigating scroll", page.Action)
	}
	if page.Action.ScrollY < 200 {
		t.Fatalf("scroll receipt = %+v, want the viewport below 200px", page.Action)
	}
	if !strings.Contains(page.HTML, "lazy content loaded") {
		t.Fatal("scroll-triggered application data is missing from the captured page")
	}

	if _, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Action:  &ActionRequest{Action: ActionScroll},
	}); err == nil {
		t.Fatal("a scroll without a delta was accepted")
	}
}
