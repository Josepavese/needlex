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
	missing := strings.Join(layout.Missing, ",")
	if !strings.Contains(missing, "media") {
		t.Fatalf("missing = %v, must name media when the frame has none", layout.Missing)
	}
}
