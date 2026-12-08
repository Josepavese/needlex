package sourceresolution

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/josepavese/needlex/internal/config"
	"github.com/josepavese/needlex/internal/pipeline"
	"github.com/josepavese/needlex/internal/proof"
	"github.com/josepavese/needlex/internal/rendering"
)

func visualTestPage() pipeline.RawPage {
	return pipeline.RawPage{
		URL:        "https://example.com",
		FinalURL:   "https://example.com",
		HTML:       "<title>Example</title><p>Static evidence</p>",
		SourceKind: "html",
	}
}

type failingRenderer struct{}

func (failingRenderer) Render(context.Context, rendering.Request) (rendering.Page, error) {
	return rendering.Page{}, errors.New("render disabled by configuration")
}

func TestMaybeRenderReportsVisualUnavailableWhenRenderIsDisabled(t *testing.T) {
	t.Parallel()
	cfg := config.Defaults()
	cfg.Render.Enabled = false
	resolver := Resolver{Config: cfg, Renderer: failingRenderer{}}
	page, _, err := resolver.MaybeRender(t.Context(), proof.NewRecorder("run", "trace", time.Now()), Request{
		Objective: "what the page shows",
		Visual:    rendering.VisualRequest{Mode: rendering.VisualViewport},
	}, visualTestPage(), pipeline.SimplifiedDOM{})
	if err != nil {
		t.Fatalf("static read with a visual request failed: %v", err)
	}
	if page.Visual == nil || !strings.Contains(page.Visual.Error, "disabled") {
		t.Fatalf("visual manifest = %+v, want an explicit disabled capture", page.Visual)
	}
}

func TestMaybeRenderKeepsRequiredRenderLoudWhenDisabled(t *testing.T) {
	t.Parallel()
	cfg := config.Defaults()
	cfg.Render.Enabled = false
	resolver := Resolver{Config: cfg, Renderer: failingRenderer{}}
	_, _, err := resolver.MaybeRender(t.Context(), proof.NewRecorder("run", "trace", time.Now()), Request{
		Objective:  "what the page shows",
		RenderMode: "required",
	}, visualTestPage(), pipeline.SimplifiedDOM{})
	if err == nil {
		t.Fatal("render=required must not degrade into a static read when the browser is disabled")
	}
}

func TestMaybeRenderReportsVisualUnavailableForNonHTMLSurfaces(t *testing.T) {
	t.Parallel()
	resolver := Resolver{Config: config.Defaults(), Renderer: failingRenderer{}}
	page := pipeline.RawPage{
		URL:        "https://example.com/readme.md",
		FinalURL:   "https://example.com/readme.md",
		HTML:       "# Readme",
		SourceKind: "text/markdown",
	}
	got, _, err := resolver.MaybeRender(t.Context(), proof.NewRecorder("run", "trace", time.Now()), Request{
		Objective: "what the page says",
		Visual:    rendering.VisualRequest{Mode: rendering.VisualFull},
	}, page, pipeline.SimplifiedDOM{})
	if err != nil {
		t.Fatalf("markdown read with a visual request failed: %v", err)
	}
	if got.Visual == nil || !strings.Contains(got.Visual.Error, "browser-rendered HTML pages only") {
		t.Fatalf("visual manifest = %+v, want an explicit non-HTML capture refusal", got.Visual)
	}
}
