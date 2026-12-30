package rendering

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/josepavese/needlex/internal/config"
)

func TestParseVisualMode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		input   string
		want    VisualMode
		wantErr bool
	}{
		{"", VisualOff, false},
		{"viewport", VisualViewport, false},
		{" FULL ", VisualFull, false},
		{"region", VisualRegion, false},
		{"screenshot", VisualOff, true},
	}
	for _, testCase := range cases {
		mode, err := ParseVisualMode(testCase.input)
		if testCase.wantErr {
			if err == nil {
				t.Fatalf("ParseVisualMode(%q) accepted an unknown mode", testCase.input)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseVisualMode(%q): %v", testCase.input, err)
		}
		if mode != testCase.want {
			t.Fatalf("ParseVisualMode(%q) = %q, want %q", testCase.input, mode, testCase.want)
		}
	}
}

func TestVisualClipForRespectsBudgets(t *testing.T) {
	t.Parallel()
	metrics := visualMetrics{PageWidth: 1200, PageHeight: 9000, ViewportWidth: 1200, ViewportHeight: 800, DPR: 1}
	full, cappedBy, err := visualClipFor(VisualRequest{Mode: VisualFull, MaxPixels: 24_000_000, MaxHeight: 20_000}, metrics)
	if err != nil {
		t.Fatalf("full clip: %v", err)
	}
	if cappedBy != "" || full.Height != 9000 {
		t.Fatalf("full clip = %+v capped %q, want the whole page", full, cappedBy)
	}
	capped, cappedBy, err := visualClipFor(VisualRequest{Mode: VisualFull, MaxPixels: 600_000, MaxHeight: 20_000}, metrics)
	if err != nil {
		t.Fatalf("capped clip: %v", err)
	}
	if cappedBy != "max_pixels" {
		t.Fatalf("capped_by = %q, want max_pixels", cappedBy)
	}
	if pixels := capped.Width * capped.Height; pixels > 600_000 {
		t.Fatalf("capped clip has %v pixels, above the budget", pixels)
	}
	if capped.Height < 1 {
		t.Fatalf("capped clip height = %v", capped.Height)
	}
	short, cappedBy, err := visualClipFor(VisualRequest{Mode: VisualFull, MaxPixels: 24_000_000, MaxHeight: 2000}, metrics)
	if err != nil {
		t.Fatalf("height cap clip: %v", err)
	}
	if cappedBy != "max_height" || short.Height != 2000 {
		t.Fatalf("height cap = %+v capped %q, want max_height at 2000", short, cappedBy)
	}
}

func TestEncodeVisualJPEGAcceptsOpaqueCapturePixels(t *testing.T) {
	t.Parallel()
	// Chrome decodes to RGBA; the downgrade must not depend on the decoder's
	// concrete type.
	source := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			source.Set(x, y, color.RGBA{R: uint8(x * 6), G: uint8(y * 8), B: 90, A: 255})
		}
	}
	var pngBuffer bytes.Buffer
	if err := png.Encode(&pngBuffer, source); err != nil {
		t.Fatal(err)
	}
	jpegData, err := encodeVisualJPEG(pngBuffer.Bytes())
	if err != nil {
		t.Fatalf("encodeVisualJPEG: %v", err)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(jpegData))
	if err != nil {
		t.Fatalf("decode downgraded artifact: %v", err)
	}
	if format != "jpeg" || config.Width != 40 || config.Height != 30 {
		t.Fatalf("downgraded artifact = %s %dx%d, want jpeg 40x30", format, config.Width, config.Height)
	}
}

func TestVisualClipForFractionalRegionIsNotACap(t *testing.T) {
	t.Parallel()
	metrics := visualMetrics{PageWidth: 765, PageHeight: 9747, ViewportWidth: 765, ViewportHeight: 700, DPR: 1}
	// A descendant-union selector reports fractional edges. Flooring to whole
	// output pixels must not be reported as budget-capped coverage.
	region, cappedBy, err := visualClipFor(VisualRequest{
		Mode:      VisualRegion,
		MaxPixels: 24_000_000,
		Rect:      &VisualRect{X: 16, Y: 94.390625, Width: 733, Height: 8943.453125},
	}, metrics)
	if err != nil {
		t.Fatalf("region clip: %v", err)
	}
	if cappedBy != "" {
		t.Fatalf("capped_by = %q, want no cap for sub-pixel flooring", cappedBy)
	}
	if region.Width != 733 || region.Height != 8943 {
		t.Fatalf("region = %+v, want 733x8943 whole pixels", region)
	}
}

func TestVisualClipForRegionAndViewport(t *testing.T) {
	t.Parallel()
	metrics := visualMetrics{PageWidth: 1000, PageHeight: 4000, ViewportWidth: 1000, ViewportHeight: 700, DPR: 1}
	viewport, cappedBy, err := visualClipFor(VisualRequest{Mode: VisualViewport}, metrics)
	if err != nil || viewport != nil || cappedBy != "" {
		t.Fatalf("viewport clip = %+v capped %q err %v, want no clip", viewport, cappedBy, err)
	}
	region, _, err := visualClipFor(VisualRequest{
		Mode: VisualRegion,
		Rect: &VisualRect{X: 40, Y: 1200, Width: 600, Height: 800},
	}, metrics)
	if err != nil {
		t.Fatalf("region clip: %v", err)
	}
	if region.X != 40 || region.Y != 1200 || region.Width != 600 || region.Height != 800 {
		t.Fatalf("region clip = %+v, want the requested rectangle", region)
	}
	if _, _, err := visualClipFor(VisualRequest{Mode: VisualRegion}, metrics); err == nil {
		t.Fatal("region clip without a rectangle or selector was accepted")
	}
	if _, _, err := visualClipFor(VisualRequest{Mode: VisualRegion, Rect: &VisualRect{X: 0, Y: 0, Width: 0, Height: 10}}, metrics); err == nil {
		t.Fatal("empty region was accepted")
	}
}

func TestResolveVisualFillsConfiguredLimits(t *testing.T) {
	t.Parallel()
	policy := config.RenderVisualConfig{Enabled: true, MaxPixels: 1000, MaxHeight: 2000, MaxBytes: 3000, TileHeight: 400, MaxTiles: 5}
	req := Request{Visual: VisualRequest{Mode: VisualFull}}.resolveVisual(policy)
	if req.Visual.MaxPixels != 1000 || req.Visual.MaxHeight != 2000 || req.Visual.MaxBytes != 3000 {
		t.Fatalf("resolved visual limits = %+v", req.Visual)
	}
	if req.Visual.TileHeight != 400 || req.Visual.MaxTiles != 5 {
		t.Fatalf("resolved tile limits = %+v", req.Visual)
	}
	off := Request{Visual: VisualRequest{Mode: VisualOff}}.resolveVisual(policy)
	if off.Visual.MaxPixels != 0 {
		t.Fatalf("off mode gained limits: %+v", off.Visual)
	}
}

func TestCaptureVisualReportsDisabledPolicy(t *testing.T) {
	t.Parallel()
	renderer := chromiumRenderer{cfg: config.RenderConfig{Visual: config.RenderVisualConfig{Enabled: false}}}
	capture := renderer.captureVisual(context.Background(), nil, "", Request{Visual: VisualRequest{Mode: VisualFull, Dir: t.TempDir()}})
	if capture.Error == "" || capture.Capture != "" {
		t.Fatalf("capture = %+v, want a reported disabled policy", capture)
	}
}

func TestCaptureVisualRequiresDirectory(t *testing.T) {
	t.Parallel()
	renderer := chromiumRenderer{cfg: config.RenderConfig{Visual: config.RenderVisualConfig{Enabled: true}}}
	capture := renderer.captureVisual(context.Background(), nil, "", Request{Visual: VisualRequest{Mode: VisualViewport}})
	if capture.Error == "" {
		t.Fatalf("capture without a directory = %+v, want an error", capture)
	}
}

func visualTestPage(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><head><style>body{margin:0}section{height:700px}</style></head><body>
<section id="one" style="background:#eee">one</section>
<section id="two" style="background:#ddd">two</section>
<section id="three" style="background:#ccc">three</section>
</body></html>`)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestExecRendererCapturesFullPageVisual(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualTestPage(t)
	dir := t.TempDir()
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:       VisualFull,
			Dir:        dir,
			Tiles:      true,
			TileHeight: 500,
			MaxTiles:   8,
			MaxPixels:  24_000_000,
			MaxHeight:  20_000,
		},
	})
	if err != nil {
		t.Fatalf("render with visual: %v", err)
	}
	visual := page.Visual
	if visual == nil {
		t.Fatal("render returned no visual manifest")
	}
	if visual.Error != "" {
		t.Fatalf("visual error: %s", visual.Error)
	}
	if visual.Mode != "full" || visual.Format != "png" || !visual.Complete {
		t.Fatalf("manifest = %+v, want a complete png full capture", visual)
	}
	if visual.Width <= 0 || visual.Height < 2000 || visual.Height > 2300 {
		t.Fatalf("capture size = %dx%d, want the 2100px page", visual.Width, visual.Height)
	}
	if !visual.LazyTriggered {
		t.Fatal("a tall page was captured without triggering lazy loading")
	}
	info, err := os.Stat(visual.Path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("capture file %q: err=%v", visual.Path, err)
	}
	if len(visual.Tiles) != 5 {
		t.Fatalf("tiles = %d, want 5 for a 2100px image at 500px tiles", len(visual.Tiles))
	}
	covered := 0
	for _, tile := range visual.Tiles {
		tileInfo, err := os.Stat(tile.Path)
		if err != nil || tileInfo.Size() == 0 {
			t.Fatalf("tile %q missing: %v", tile.Path, err)
		}
		file, err := os.Open(tile.Path)
		if err != nil {
			t.Fatalf("open tile: %v", err)
		}
		config, _, err := image.DecodeConfig(file)
		file.Close()
		if err != nil {
			t.Fatalf("decode tile: %v", err)
		}
		if config.Width != visual.Width || config.Height != tile.Height {
			t.Fatalf("tile %q is %dx%d, want %dx%d", tile.Path, config.Width, config.Height, visual.Width, tile.Height)
		}
		covered += tile.Height
	}
	if covered != visual.Height {
		t.Fatalf("tiles cover %d of %d pixels", covered, visual.Height)
	}
}

func TestExecRendererCapturesViewportVisual(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual:  VisualRequest{Mode: VisualViewport, Dir: t.TempDir(), Tiles: true},
	})
	if err != nil {
		t.Fatalf("render with visual: %v", err)
	}
	visual := page.Visual
	if visual == nil || visual.Error != "" {
		t.Fatalf("viewport manifest = %+v", visual)
	}
	if visual.Capture != "viewport" || !visual.Complete {
		t.Fatalf("manifest = %+v, want a complete viewport capture", visual)
	}
	if float64(visual.Height) >= visual.PageHeight {
		t.Fatalf("viewport capture is %dpx tall for a %vpx page", visual.Height, visual.PageHeight)
	}
	if len(visual.Tiles) != 0 {
		t.Fatalf("viewport capture produced %d tiles, want none", len(visual.Tiles))
	}
}

func TestExecRendererCapturesSelectorRegion(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual:  VisualRequest{Mode: VisualRegion, Dir: t.TempDir(), Selector: "#two"},
	})
	if err != nil {
		t.Fatalf("render with visual: %v", err)
	}
	visual := page.Visual
	if visual == nil || visual.Error != "" {
		t.Fatalf("region manifest = %+v", visual)
	}
	if visual.Region == nil {
		t.Fatal("region capture lost its rectangle")
	}
	if visual.Region.Y < 600 || visual.Region.Y > 800 {
		t.Fatalf("region y = %v, want the second 700px section", visual.Region.Y)
	}
	if visual.Height < 600 || visual.Height > 800 {
		t.Fatalf("region height = %d, want the selector box", visual.Height)
	}
}

func TestExecRendererCapsFullPageVisualAtBudget(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:      VisualFull,
			Dir:       t.TempDir(),
			MaxPixels: 400_000,
			MaxHeight: 20_000,
		},
	})
	if err != nil {
		t.Fatalf("render with visual: %v", err)
	}
	visual := page.Visual
	if visual == nil || visual.Error != "" {
		t.Fatalf("capped manifest = %+v", visual)
	}
	if visual.Complete || visual.CappedBy != "max_pixels" {
		t.Fatalf("manifest = %+v, want an explicit max_pixels cap", visual)
	}
	if visual.Width*visual.Height > 400_000 {
		t.Fatalf("capped capture has %d pixels, above the budget", visual.Width*visual.Height)
	}
	pngConfig, err := os.Open(visual.Path)
	if err != nil {
		t.Fatalf("open capped capture: %v", err)
	}
	defer pngConfig.Close()
	if _, err := png.DecodeConfig(pngConfig); err != nil {
		t.Fatalf("decode capped capture: %v", err)
	}
}

func TestExecRendererReportsVisualUnavailableOnDumpDOMFallback(t *testing.T) {
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "fake-browser.sh")
	script := "#!/bin/sh\nfor arg in \"$@\"; do\n  case \"$arg\" in\n    --remote-debugging-port=*) exit 1;;\n  esac\ndone\nprintf '<html><body><main>fallback dom payload</main></body></html>'\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil { //nolint:gosec
		t.Fatalf("write fake browser: %v", err)
	}
	server := visualTestPage(t)
	renderer := testRenderer(scriptPath, 30*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 30 * time.Second,
		Visual:  VisualRequest{Mode: VisualFull, Dir: dir},
	})
	if err != nil {
		t.Fatalf("fallback render: %v", err)
	}
	if page.Visual == nil || page.Visual.Error == "" {
		t.Fatalf("fallback visual = %+v, want a reported unavailable capture", page.Visual)
	}
	if page.Visual.Capture != "unavailable" {
		t.Fatalf("fallback capture = %q, want unavailable", page.Visual.Capture)
	}
}

func TestExecRendererCallerOwnedCaptureStaysInOutputRoot(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualTestPage(t)
	renderer := testRenderer(browserPath, 60*time.Second)
	callerRoot := t.TempDir()
	for index := 0; index < 2; index++ {
		dir := filepath.Join(callerRoot, fmt.Sprintf("capture-%d", index+1))
		page, err := renderer.Render(context.Background(), Request{
			URL:     server.URL,
			Timeout: 60 * time.Second,
			Visual: VisualRequest{
				Mode:        VisualViewport,
				Dir:         dir,
				Root:        callerRoot,
				CallerOwned: true,
				Annotate:    VisualAnnotateOff,
			},
		})
		if err != nil {
			t.Fatalf("render %d: %v", index, err)
		}
		visual := page.Visual
		if visual == nil || visual.Error != "" || visual.Output == nil {
			t.Fatalf("manifest = %+v, want caller-owned output metadata", visual)
		}
		if !visual.Output.CallerOwned || visual.Output.PersistentCopies || visual.Output.Directory != dir {
			t.Fatalf("output = %+v, want caller-owned with no persistent copy at %q", visual.Output, dir)
		}
		if !strings.HasPrefix(visual.Path, dir+string(filepath.Separator)) {
			t.Fatalf("artifact path %q escaped the caller directory %q", visual.Path, dir)
		}
		if _, err := os.Stat(visual.Path); err != nil {
			t.Fatalf("stat caller artifact: %v", err)
		}
	}
	// A failed capture writes nothing outside and reports the error.
	failed, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:        VisualRegion,
			Selector:    "#does-not-exist",
			Dir:         filepath.Join(callerRoot, "failed"),
			Root:        callerRoot,
			CallerOwned: true,
			Annotate:    VisualAnnotateOff,
		},
	})
	if err != nil {
		t.Fatalf("failed render returned transport error: %v", err)
	}
	if failed.Visual == nil || failed.Visual.Error == "" {
		t.Fatalf("failed visual = %+v, want an explicit error", failed.Visual)
	}
	if _, err := os.Stat(filepath.Join(callerRoot, "failed")); !os.IsNotExist(err) {
		t.Fatalf("failed capture left a caller directory: %v", err)
	}
	// The caller can retire its rasters by deleting its own tree.
	if err := os.RemoveAll(callerRoot); err != nil {
		t.Fatalf("retire caller rasters: %v", err)
	}
}
