package rendering

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"
	"time"
)

// visualLayoutTestPage is the acceptance fixture for the layout projection.
// It combines the reported cases: one heading whose computed font changes at
// 768 CSS pixels, two sections sharing the same H2 where a media query shows
// only one at each width, a header with a menu button, and an optional muted
// local video hero that a fixed consent panel can cover.
func visualLayoutTestPage(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		overlay := r.URL.Query().Get("overlay") == "1"
		withMedia := r.URL.Query().Get("media") != "0"
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><head><style>
body{margin:0;font-family:sans-serif}
#hero{height:240px;background:#274c77}
h1{font-size:24px;line-height:1.1;font-weight:700}
.duplicate{display:none}
@media (min-width: 768px){
  h1{font-size:40px;line-height:1.2}
  .duplicate.first{display:block}
  .duplicate.second{display:none}
}
@media (max-width: 767px){
  .duplicate.first{display:none}
  .duplicate.second{display:block}
}
%s
</style></head><body>
<header><nav><button>Menu</button></nav></header>
<div id="consent"></div>
%s
<h1>Launch day</h1>
<section class="duplicate first"><h2>Plans</h2></section>
<section class="duplicate second"><h2>Plans</h2></section>
</body></html>`,
			map[bool]string{true: "#consent{position:fixed;top:0;left:0;right:0;height:240px;background:#c00}", false: ""}[overlay],
			func() string {
				if !withMedia {
					return ""
				}
				return `<div id="hero"><video id="hero-video" muted preload="auto" src="/hero-media" style="width:100%;height:240px"></video></div>`
			}(),
		)
	})
	mux.HandleFunc("/hero-media", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(visualReadyWAV())
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestExecRendererVisualLayoutReportsResponsiveTypography(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualLayoutTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	for _, testCase := range []struct {
		name     string
		width    int
		height   int
		fontSize string
	}{
		{name: "phone typography", width: 390, height: 844, fontSize: "24px"},
		{name: "desktop typography", width: 1440, height: 900, fontSize: "40px"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			control, err := renderer.Render(context.Background(), Request{
				URL:     server.URL + "/?media=0",
				Timeout: 60 * time.Second,
				Visual: VisualRequest{
					Mode:           VisualViewport,
					Dir:            t.TempDir(),
					Annotate:       VisualAnnotateOff,
					ViewportWidth:  testCase.width,
					ViewportHeight: testCase.height,
				},
			})
			if err != nil {
				t.Fatalf("control render at %dx%d: %v", testCase.width, testCase.height, err)
			}
			page, err := renderer.Render(context.Background(), Request{
				URL:     server.URL + "/?media=0",
				Timeout: 60 * time.Second,
				Visual: VisualRequest{
					Mode:           VisualViewport,
					Dir:            t.TempDir(),
					Annotate:       VisualAnnotateOff,
					ViewportWidth:  testCase.width,
					ViewportHeight: testCase.height,
					Layout:         true,
				},
			})
			if err != nil {
				t.Fatalf("render at %dx%d: %v", testCase.width, testCase.height, err)
			}
			visual := page.Visual
			if visual == nil || visual.Error != "" || visual.Layout == nil {
				t.Fatalf("visual manifest = %+v, want a layout projection", visual)
			}
			layout := visual.Layout
			if layout.PrimaryHeading == nil || layout.PrimaryHeading.Text != "Launch day" {
				t.Fatalf("primary heading = %+v, want Launch day", layout.PrimaryHeading)
			}
			if got := layout.PrimaryHeading.Font; got == nil || got.Size != testCase.fontSize {
				t.Fatalf("primary font = %+v, want size %s from this render", got, testCase.fontSize)
			}
			if layout.PrimaryHeading.Rect == nil || layout.PrimaryHeading.Rect.Width <= 0 {
				t.Fatalf("primary heading rect = %+v, want real geometry", layout.PrimaryHeading.Rect)
			}
			// The duplicated H2 must be counted once: the frame shows one
			// section at each width even though the source contains both.
			if layout.HeadingsTotal != 2 {
				t.Fatalf("headings_total = %d, want 2 visible landmarks (h1 + one Plans)", layout.HeadingsTotal)
			}
			plans := 0
			for _, heading := range layout.Headings {
				if heading.Text == "Plans" {
					plans++
				}
			}
			if plans != 1 {
				t.Fatalf("visible Plans headings = %d, want 1 (display:none duplicates must not count)", plans)
			}
			if layout.HeaderNav == nil || !layout.HeaderNav.Visible || layout.HeaderNav.Rect == nil {
				t.Fatalf("header_nav = %+v, want a visible boxed region", layout.HeaderNav)
			}
			// Sampling must not add a single request to the render's policy:
			// the layout projection fetches nothing the control did not.
			if page.NetworkStats.HTTPRequests != control.NetworkStats.HTTPRequests {
				t.Fatalf("HTTP requests = %d with sampling vs %d without; the sampler must not fetch", page.NetworkStats.HTTPRequests, control.NetworkStats.HTTPRequests)
			}
		})
	}
}

func TestExecRendererVisualLayoutReportsMediaAndOcclusionStates(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualLayoutTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	for _, testCase := range []struct {
		name     string
		query    string
		occluded bool
	}{
		{name: "unobstructed hero", query: "/?media=1", occluded: false},
		{name: "fixed panel over the hero", query: "/?media=1&overlay=1", occluded: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			page, err := renderer.Render(context.Background(), Request{
				URL:     server.URL + testCase.query,
				Timeout: 60 * time.Second,
				Visual: VisualRequest{
					Mode:     VisualViewport,
					Dir:      t.TempDir(),
					Annotate: VisualAnnotateOff,
					Layout:   true,
				},
			})
			if err != nil {
				t.Fatalf("render %s: %v", testCase.query, err)
			}
			media := page.Visual.Layout.Media
			if media == nil || media.State != "visible" || media.Tag != "video" {
				t.Fatalf("media = %+v, want a visible video", media)
			}
			if media.Rect == nil || media.Rect.Width <= 0 || media.Rect.Height <= 0 {
				t.Fatalf("media rect = %+v, want real dimensions", media.Rect)
			}
			if !media.Muted {
				t.Fatal("the fixture video is muted; the receipt must report it")
			}
			if media.ReadyState == "nothing" || media.ReadyState == "" {
				t.Fatalf("media ready_state = %q, want the loaded local media state", media.ReadyState)
			}
			if media.Playback != "paused" {
				t.Fatalf("media playback = %q, want paused", media.Playback)
			}
			if media.Occluded != testCase.occluded {
				t.Fatalf("media occluded = %t, want %t (the hit-test must expose the fixed panel)", media.Occluded, testCase.occluded)
			}
		})
	}
}

func TestExecRendererVisualLayoutStatesMissingMedia(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualLayoutTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL + "/?media=0",
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:     VisualViewport,
			Dir:      t.TempDir(),
			Annotate: VisualAnnotateOff,
			Layout:   true,
		},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	layout := page.Visual.Layout
	if layout.Media == nil || layout.Media.State != "absent" {
		t.Fatalf("media = %+v, want an explicit absent state", layout.Media)
	}
	if layout.MediaTotal != 0 || len(layout.MediaItems) != 0 {
		t.Fatalf("media coverage = %d/%d, want no visible media", layout.MediaTotal, len(layout.MediaItems))
	}
	missing := strings.Join(layout.Missing, ",")
	if !strings.Contains(missing, "media") {
		t.Fatalf("missing = %v, must name media when the frame has none", layout.Missing)
	}
}

const visualLayoutTinyWebM = "GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAAH9EU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHYTbuMU6uEElTDZ1OsggEeTbuMU6uEHFO7a1OsggHn7AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmsirXsYMPQkBNgI1MYXZmNjAuMTYuMTAwV0GNTGF2ZjYwLjE2LjEwMESJiEBpAAAAAAAAFlSua8GuAQAAAAAAADjXgQFzxYimlNfL41jHY5yBACK1nIN1bmSIgQCGhVZfVlA4g4EBI+ODhAvrwgDgibCBILqBEpqBAhJUw2f8c3OgY8CAZ8iaRaOHRU5DT0RFUkSHjUxhdmY2MC4xNi4xMDBzc9ZjwItjxYimlNfL41jHY2fIoUWjh0VOQ09ERVJEh5RMYXZjNjAuMzEuMTAyIGxpYnZweGfIoUWjiERVUkFUSU9ORIeTMDA6MDA6MDAuMjAwMDAwMDAwAB9DtnXD54EAo76BAACAEAMAnQEqIAASAABHCIWFiIWEiAICAnWqA/gD+gIIWQy9AP79bvP/45k3MMT/jm3/8WE8DijI//FRABxTu2uRu4+zgQC3iveBAfGCAZ/wgQM="

// visualLayoutMediaCropPage reproduces the reported crop ambiguity: two muted
// videos from the same synthetic source, one cropped inside its own box with
// object-fit: cover and an off-center position, the other oversized inside an
// overflow: hidden wrapper with object-fit: contain.
func visualLayoutMediaCropPage(t *testing.T) *httptest.Server {
	t.Helper()
	webm, err := base64.StdEncoding.DecodeString(visualLayoutTinyWebM)
	if err != nil {
		t.Fatalf("decode tiny webm: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/media.webm" {
			w.Header().Set("Content-Type", "video/webm")
			_, _ = w.Write(webm)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><style>
body{margin:0}
.cover-wrap{width:200px;height:320px}
.cover-wrap video{width:180px;height:300px;object-fit:cover;object-position:75% 20%}
.clip-wrap{width:220px;height:120px;overflow:hidden}
.clip-wrap video{width:400px;height:160px;object-fit:contain}
</style></head><body>
<div class="cover-wrap"><video muted autoplay loop playsinline preload="auto" src="/media.webm"></video></div>
<div class="clip-wrap"><video muted autoplay loop playsinline preload="auto" src="/media.webm"></video></div>
<video id="no-metadata" muted preload="none" style="width:120px;height:80px"></video>
</body></html>`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestExecRendererVisualLayoutReportsEffectiveVideoCrop(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualLayoutMediaCropPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	for _, testCase := range []struct {
		width  int
		height int
	}{
		{width: 390, height: 844},
		{width: 1440, height: 900},
	} {
		t.Run(fmt.Sprintf("%dx%d", testCase.width, testCase.height), func(t *testing.T) {
			page, err := renderer.Render(context.Background(), Request{
				URL:     server.URL,
				Timeout: 60 * time.Second,
				Visual: VisualRequest{
					Mode:           VisualViewport,
					Dir:            t.TempDir(),
					Annotate:       VisualAnnotateOff,
					ViewportWidth:  testCase.width,
					ViewportHeight: testCase.height,
					Layout:         true,
				},
			})
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			layout := page.Visual.Layout
			if layout == nil || layout.MediaTotal != 3 || len(layout.MediaItems) != 3 {
				t.Fatalf("media coverage total=%d items=%d, want three visible media", layout.MediaTotal, len(layout.MediaItems))
			}
			cover := layout.MediaItems[0]
			cropped := layout.MediaItems[1]
			noMetadata := layout.MediaItems[2]
			if cover.ObjectFit != "cover" || cover.ObjectPosition == "" || cover.Clipping != "unclipped" || cover.VisibleBounds == nil {
				t.Fatalf("cover media = %+v, want cover position and unclipped visible bounds", cover)
			}
			if cover.Intrinsic == nil || cover.Intrinsic.Width != 32 || cover.Intrinsic.Height != 18 {
				t.Fatalf("cover intrinsic = %+v, want the synthetic source dimensions 32x18", cover.Intrinsic)
			}
			if cover.Playback != "playing" || cropped.Playback != "playing" || !cover.Muted || !cropped.Muted {
				t.Fatalf("playback cover=%+v cropped=%+v, want both muted videos playing while crops differ", cover, cropped)
			}
			if cropped.ObjectFit != "contain" || cropped.Clipping != "clipped" || cropped.VisibleBounds == nil {
				t.Fatalf("cropped media = %+v, want contain and clipped bounds", cropped)
			}
			if cropped.Rect == nil || cropped.Rect.Width <= cropped.VisibleBounds.Width || cropped.Rect.Height <= cropped.VisibleBounds.Height {
				t.Fatalf("cropped rect = %+v visible=%+v, want oversized element clipped to the wrapper", cropped.Rect, cropped.VisibleBounds)
			}
			if cover.ObjectFit == cropped.ObjectFit || cover.Rect.Width == cropped.Rect.Width {
				t.Fatalf("cover=%+v cropped=%+v, the two cases must be distinguishable", cover, cropped)
			}
			if noMetadata.ReadyState != "nothing" || noMetadata.Intrinsic != nil || noMetadata.ObjectFit == "" || noMetadata.Clipping != "unclipped" {
				t.Fatalf("no-metadata media = %+v, want unavailable intrinsic with visible crop evidence", noMetadata)
			}
		})
	}
}

// visualLayoutAssetPage is the acceptance fixture for the selected-asset and
// section projection: a responsive picture selects a different URL at each
// width, a repeated image keeps both placements, two labelled sections and a
// horizontally clipped card rail carry boxes, and one image never loads.
func visualLayoutAssetPage(t *testing.T) *httptest.Server {
	t.Helper()
	png := testVisualPNG(t, 20, 20)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><head><style>
body{margin:0;font-family:sans-serif}
section{padding:8px;border-bottom:1px solid #ccc}
.rail{display:flex;width:220px;overflow-x:hidden;gap:4px}
.rail img{flex:0 0 180px;height:60px}
</style></head><body>
<picture><source media="(min-width: 768px)" srcset="/wide.png"><img src="/narrow.png" width="120" height="60"></picture>
<h1>Responsive assets</h1>
<section aria-label="Story"><h2>Story</h2><img src="/hero.png" width="80" height="40"><img src="/hero.png" width="80" height="40"></section>
<section aria-label="Rail"><h2>Rail</h2><div class="rail">
  <img src="/card.png" width="180" height="60"><img src="/card.png" width="180" height="60"><img src="/card.png" width="180" height="60">
</div></section>
<section aria-label="Unloaded"><h2>Unloaded</h2><img src="/broken.png" width="80" height="40"></section>
</body></html>`))
			return
		}
		if r.URL.Path == "/broken.png" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestExecRendererVisualLayoutProjectsSelectedAssetsAndSections(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualLayoutAssetPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	for _, testCase := range []struct {
		name      string
		width     int
		height    int
		heroAsset string
	}{
		{name: "mobile", width: 390, height: 844, heroAsset: "/narrow.png"},
		{name: "desktop", width: 1440, height: 900, heroAsset: "/wide.png"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			page, err := renderer.Render(context.Background(), Request{
				URL:     server.URL,
				Timeout: 60 * time.Second,
				Visual: VisualRequest{
					Mode:           VisualViewport,
					Dir:            t.TempDir(),
					Annotate:       VisualAnnotateOff,
					ViewportWidth:  testCase.width,
					ViewportHeight: testCase.height,
					Layout:         true,
				},
			})
			if err != nil {
				t.Fatalf("render at %dx%d: %v", testCase.width, testCase.height, err)
			}
			visual := page.Visual
			if visual == nil || visual.Error != "" || visual.Layout == nil {
				t.Fatalf("visual manifest = %+v, want a layout projection", visual)
			}
			layout := visual.Layout
			if len(layout.Sections) != 3 || layout.SectionsTotal != 3 {
				t.Fatalf("sections = %+v total=%d, want three primary labelled sections", layout.Sections, layout.SectionsTotal)
			}
			wantLabels := []string{"Story", "Rail", "Unloaded"}
			for index, want := range wantLabels {
				if layout.Sections[index].Label != want || layout.Sections[index].Rect == nil {
					t.Fatalf("section %d = %+v, want %q with bounds", index, layout.Sections[index], want)
				}
			}
			if layout.Sections[0].Rect.Y >= layout.Sections[1].Rect.Y || layout.Sections[1].Rect.Y >= layout.Sections[2].Rect.Y {
				t.Fatalf("section bounds are not in rendered order: %+v", layout.Sections)
			}
			assets := map[string]VisualAsset{}
			for _, asset := range layout.Assets {
				assets[path.Base(strings.Split(asset.URL, "?")[0])] = asset
			}
			if _, ok := assets[strings.TrimPrefix(testCase.heroAsset, "/")]; !ok {
				t.Fatalf("assets = %v, want the browser-selected %s at width %d", assetNames(layout.Assets), testCase.heroAsset, testCase.width)
			}
			for _, unwanted := range []string{"wide.png", "narrow.png"} {
				if unwanted == strings.TrimPrefix(testCase.heroAsset, "/") {
					continue
				}
				if _, ok := assets[unwanted]; ok {
					t.Fatalf("assets include unselected variant %s at width %d", unwanted, testCase.width)
				}
			}
			if hero := assets["hero.png"]; len(hero.Placements) != 2 {
				t.Fatalf("repeated hero placements = %+v, want both preserved", hero.Placements)
			}
			rail := assets["card.png"]
			if len(rail.Placements) != 3 {
				t.Fatalf("rail placements = %+v, want three preserved", rail.Placements)
			}
			first, second, third := rail.Placements[0], rail.Placements[1], rail.Placements[2]
			if first.Section != "Rail" || first.SectionOrdinal != 2 {
				t.Fatalf("rail placement section = %q/%d, want Rail/2", first.Section, first.SectionOrdinal)
			}
			if first.Rect == nil || second.Rect == nil || third.Rect == nil || first.Rect.Y != second.Rect.Y || second.Rect.Y != third.Rect.Y {
				t.Fatalf("rail placements = %+v, want one horizontal row", rail.Placements)
			}
			if first.Rect.X >= second.Rect.X || second.Rect.X >= third.Rect.X {
				t.Fatalf("rail x positions = %v/%v/%v, want horizontal progression", first.Rect.X, second.Rect.X, third.Rect.X)
			}
			if !second.Clipped || third.Visible {
				t.Fatalf("rail placements = %+v, want clipped middle and invisible last card in the rail", rail.Placements)
			}
			unloaded := assets["broken.png"]
			if len(unloaded.Placements) != 1 || unloaded.Placements[0].Loaded || unloaded.Placements[0].State == "loaded" {
				t.Fatalf("unloaded placement = %+v, want explicit unloaded state", unloaded.Placements)
			}
		})
	}
}

func TestExecRendererVisualLayoutReportsExplicitSampleLimit(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualLayoutAssetPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:          VisualViewport,
			Dir:           t.TempDir(),
			Annotate:      VisualAnnotateOff,
			Layout:        true,
			LayoutSamples: 1,
		},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	layout := page.Visual.Layout
	if layout == nil || layout.Limits == nil || layout.Limits.Sections != 1 || layout.Limits.Assets != 1 {
		t.Fatalf("limits = %+v, want explicit limit 1", layout)
	}
	if !layout.SectionsTruncated || len(layout.Sections) != 1 || layout.SectionsTotal <= 1 {
		t.Fatalf("sections = %+v total=%d truncated=%t, want an explicit truncated sample", layout.Sections, layout.SectionsTotal, layout.SectionsTruncated)
	}
	if !layout.AssetsTruncated || len(layout.Assets) != 1 || layout.AssetsTotal <= 1 {
		t.Fatalf("assets = %+v total=%d truncated=%t, want an explicit truncated sample", layout.Assets, layout.AssetsTotal, layout.AssetsTruncated)
	}
}

// visualLayoutHeadingPage mirrors the reported live page: 24 visible labelled
// headings spread down the document inside generic wrappers, with no
// sections, so the heading list is the only geometry covering the lower half.
func visualLayoutHeadingPage(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><style>
body{margin:0;font-family:sans-serif}
.block{height:80px;padding:8px;border-bottom:1px solid #ddd}
h2{font-size:20px;line-height:1.2;margin:0}
</style></head><body><h1>Long document</h1>`))
		for index := 1; index <= 23; index++ {
			fmt.Fprintf(w, `<div class="block"><h2>Heading %02d</h2></div>`, index)
		}
		_, _ = w.Write([]byte(`</body></html>`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestExecRendererVisualLayoutHeadingLimitCoversLowerDocument(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualLayoutHeadingPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	for _, width := range []int{390, 1440} {
		t.Run(fmt.Sprintf("width %d", width), func(t *testing.T) {
			render := func(headings int) *VisualLayout {
				page, err := renderer.Render(context.Background(), Request{
					URL:     server.URL,
					Timeout: 60 * time.Second,
					Visual: VisualRequest{
						Mode:           VisualViewport,
						Dir:            t.TempDir(),
						Annotate:       VisualAnnotateOff,
						ViewportWidth:  width,
						ViewportHeight: 844,
						Layout:         true,
						LayoutHeadings: headings,
					},
				})
				if err != nil {
					t.Fatalf("render width %d: %v", width, err)
				}
				if page.Visual == nil || page.Visual.Layout == nil {
					t.Fatalf("visual manifest = %+v, want a layout projection", page.Visual)
				}
				return page.Visual.Layout
			}
			defaultLayout := render(0)
			if defaultLayout.HeadingsTotal != 24 || len(defaultLayout.Headings) != 12 || !defaultLayout.HeadingsTruncated {
				t.Fatalf("default headings = %d/%d truncated=%t, want the bounded 12-heading default over 25 visible headings", len(defaultLayout.Headings), defaultLayout.HeadingsTotal, defaultLayout.HeadingsTruncated)
			}
			if defaultLayout.Limits == nil || defaultLayout.Limits.Headings != 12 {
				t.Fatalf("default limits = %+v, want headings limit 12", defaultLayout.Limits)
			}
			if defaultLayout.SectionsTotal != 0 {
				t.Fatalf("sections_total = %d, want 0 for the generic-wrapper fixture", defaultLayout.SectionsTotal)
			}
			full := render(24)
			if full.HeadingsTotal != 24 || len(full.Headings) != 24 || full.HeadingsTruncated {
				t.Fatalf("opt-in headings = %d/%d truncated=%t, want all 25 headings", len(full.Headings), full.HeadingsTotal, full.HeadingsTruncated)
			}
			if full.Limits == nil || full.Limits.Headings != 24 {
				t.Fatalf("opt-in limits = %+v, want headings limit 24", full.Limits)
			}
			last := full.Headings[len(full.Headings)-1]
			if last.Text != "Heading 23" || last.Rect == nil || last.Rect.Y <= full.Headings[11].Rect.Y {
				t.Fatalf("last heading = %+v, want lower-page geometry below the default window", last)
			}
			if full.PrimaryHeading == nil || full.PrimaryHeading.Text != "Long document" {
				t.Fatalf("primary heading = %+v, want the retained document primary heading", full.PrimaryHeading)
			}
			partial := render(20)
			if partial.HeadingsTotal != 24 || len(partial.Headings) != 20 || !partial.HeadingsTruncated {
				t.Fatalf("partial headings = %d/%d truncated=%t, want truthful truncation at 20", len(partial.Headings), partial.HeadingsTotal, partial.HeadingsTruncated)
			}
			if got := partial.Headings[len(partial.Headings)-1].Text; got != "Heading 19" {
				t.Fatalf("last partial heading = %q, want Heading 19", got)
			}
		})
	}
}

func assetNames(assets []VisualAsset) []string {
	names := make([]string, 0, len(assets))
	for _, asset := range assets {
		names = append(names, asset.URL)
	}
	return names
}
