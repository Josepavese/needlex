package rendering

import (
	"context"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// visualViewportTestPage is the acceptance fixture for responsive captures:
// one page that renders different text below and above 768 CSS pixels, so a
// capture's text and raster can only match if the viewport was pinned before
// layout.
func visualViewportTestPage(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><head><style>body{margin:0;background:#eef2f7}p{font:24px sans-serif;padding:16px}</style></head><body>
<p id="variant">pending</p>
<script>
document.getElementById('variant').textContent =
	window.matchMedia('(min-width: 768px)').matches ? 'WIDE_' + 'VARIANT' : 'NARROW_' + 'VARIANT';
</script>
</body></html>`)
	}))
	t.Cleanup(server.Close)
	return server
}

func requireViewportCapture(t *testing.T, capture *VisualCapture, width, height int) {
	t.Helper()
	if capture == nil || capture.Error != "" {
		t.Fatalf("capture manifest = %+v", capture)
	}
	if capture.ViewportWidth != width || capture.ViewportHeight != height {
		t.Fatalf("effective viewport = %dx%d, want %dx%d (the receipt must report the layout viewport)", capture.ViewportWidth, capture.ViewportHeight, width, height)
	}
	if capture.Width != width || capture.Height != height {
		t.Fatalf("raster = %dx%d, want the pinned %dx%d viewport", capture.Width, capture.Height, width, height)
	}
	file, err := os.Open(capture.Path)
	if err != nil {
		t.Fatalf("open capture %q: %v", capture.Path, err)
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode capture %q: %v", capture.Path, err)
	}
	if config.Width != width || config.Height != height {
		t.Fatalf("capture file is %dx%d, want %dx%d", config.Width, config.Height, width, height)
	}
}

func TestExecRendererVisualViewportRendersResponsiveBreakpoint(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualViewportTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	for _, testCase := range []struct {
		name    string
		width   int
		height  int
		variant string
	}{
		{name: "phone breakpoint", width: 390, height: 844, variant: "NARROW_VARIANT"},
		{name: "desktop breakpoint", width: 1440, height: 900, variant: "WIDE_VARIANT"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			page, err := renderer.Render(context.Background(), Request{
				URL:     server.URL,
				Timeout: 60 * time.Second,
				Visual: VisualRequest{
					Mode:           VisualViewport,
					Dir:            t.TempDir(),
					ViewportWidth:  testCase.width,
					ViewportHeight: testCase.height,
				},
			})
			if err != nil {
				t.Fatalf("render at %dx%d: %v", testCase.width, testCase.height, err)
			}
			if !strings.Contains(page.HTML, testCase.variant) {
				t.Fatalf("rendered text lacks %s at %dx%d", testCase.variant, testCase.width, testCase.height)
			}
			other := "NARROW_VARIANT"
			if testCase.variant == other {
				other = "WIDE_VARIANT"
			}
			if strings.Contains(page.HTML, other) {
				t.Fatalf("rendered text carries %s at %dx%d; the breakpoint did not apply", other, testCase.width, testCase.height)
			}
			requireViewportCapture(t, page.Visual, testCase.width, testCase.height)
		})
	}
}

// visualActionFixture is the explore-action regression page: a responsive
// heading and a consent button that disappears after use, so a click can be
// observed without navigation.
func visualActionFixture(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Viewport fixture</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<main>
<h1>Responsive fixture</h1>
<p>This page provides a simple reconstruction fixture with a named interactive control and enough text for deterministic surface extraction. Its button simply disappears after use.</p>
<button onclick="this.remove()">Decline cookies</button>
<button>Keep reading</button>
</main>`)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestExecRendererActionKeepsPinnedViewport(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualActionFixture(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	for _, testCase := range []struct {
		name   string
		width  int
		height int
	}{
		{name: "phone breakpoint", width: 390, height: 844},
		{name: "desktop breakpoint", width: 1440, height: 900},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			page, err := renderer.Render(context.Background(), Request{
				URL:     server.URL,
				Timeout: 60 * time.Second,
				Action:  &ActionRequest{Action: ActionClick, Ref: "e1", Kind: "button", Name: "Decline cookies"},
				Visual: VisualRequest{
					Mode:           VisualViewport,
					Dir:            t.TempDir(),
					Annotate:       VisualAnnotateOff,
					ViewportWidth:  testCase.width,
					ViewportHeight: testCase.height,
				},
			})
			if err != nil {
				t.Fatalf("render with action at %dx%d: %v", testCase.width, testCase.height, err)
			}
			if page.Action == nil || page.Action.Error != "" || page.Action.Navigated {
				t.Fatalf("action receipt = %+v, want a clean non-navigating click", page.Action)
			}
			if strings.Contains(page.HTML, "Decline cookies") {
				t.Fatal("the clicked consent button is still on the page")
			}
			requireViewportCapture(t, page.Visual, testCase.width, testCase.height)
		})
	}
}
