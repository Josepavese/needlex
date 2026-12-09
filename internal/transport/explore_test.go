package transport

import (
	"bytes"
	"strings"
	"testing"
	"time"

	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/rendering"
)

func TestActionFromSurfaces(t *testing.T) {
	click, err := actionFromSurfaces("click", " bottone 1 ", "", false)
	if err != nil || click.Action != rendering.ActionClick || click.Ref != "bottone 1" {
		t.Fatalf("click = %+v, %v", click, err)
	}
	typed, err := actionFromSurfaces("type", "e3", "Milano", true)
	if err != nil || typed.Action != rendering.ActionType || typed.Text != "Milano" || !typed.Submit {
		t.Fatalf("type = %+v, %v", typed, err)
	}
	if _, err := actionFromSurfaces("type", "e3", "", false); err == nil {
		t.Fatal("type without text accepted")
	}
	if _, err := actionFromSurfaces("click", "", "", false); err == nil {
		t.Fatal("empty ref accepted")
	}
	if _, err := actionFromSurfaces("scroll", "e1", "", false); err == nil {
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
