package rendering

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/josepavese/needlex/internal/config"
)

// VisualMode selects the page region a capture covers. Capture is evidence
// derived from a render that already happened: it never participates in
// ranking and it is never converted back into semantic text.
type VisualMode string

const (
	VisualOff      VisualMode = ""
	VisualViewport VisualMode = "viewport"
	VisualFull     VisualMode = "full"
	VisualRegion   VisualMode = "region"
)

// ParseVisualMode validates a caller-provided mode name.
func ParseVisualMode(value string) (VisualMode, error) {
	switch mode := VisualMode(strings.ToLower(strings.TrimSpace(value))); mode {
	case VisualOff, VisualViewport, VisualFull, VisualRegion:
		return mode, nil
	default:
		return VisualOff, fmt.Errorf("visual mode must be one of viewport, full, region")
	}
}

// ParseVisualAnnotate validates the annotation mode. The default is resolved
// from configuration, not hard-coded here.
func ParseVisualAnnotate(value string) (string, error) {
	switch mode := strings.ToLower(strings.TrimSpace(value)); mode {
	case "", VisualAnnotateOff, VisualAnnotateElements:
		return mode, nil
	default:
		return "", fmt.Errorf("visual annotate must be one of off, elements")
	}
}

// VisualRequest is the caller's capture intent. Zero limits are resolved from
// the configured visual policy; Dir is required for any non-off mode.
type VisualRequest struct {
	Mode     VisualMode
	Dir      string
	Selector string
	Rect     *VisualRect
	Tiles    bool
	Annotate string
	// ReadyCondition is the opt-in paint-readiness gate: a CSS selector that
	// must match at least one painted element before the frame is captured.
	// It is what tells an agent whether the raster shows the page the site
	// finally painted or the state it was still loading.
	ReadyCondition string
	// ReadyTimeout bounds that wait; zero resolves from the configured visual
	// policy. The remaining render deadline always wins.
	ReadyTimeout time.Duration

	MaxPixels   int64
	MaxHeight   int
	MaxBytes    int64
	TileHeight  int
	MaxTiles    int
	MaxElements int
}

// VisualRect is a page-coordinate region in CSS pixels.
type VisualRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// VisualCapture is the manifest of one capture. It is the contract an agent
// reads instead of guessing from a file path.
type VisualCapture struct {
	Mode          string             `json:"mode"`
	Capture       string             `json:"capture"`
	Path          string             `json:"path,omitempty"`
	Format        string             `json:"format,omitempty"`
	Bytes         int64              `json:"bytes,omitempty"`
	Width         int                `json:"width,omitempty"`
	Height        int                `json:"height,omitempty"`
	BodyHeight    int                `json:"body_height,omitempty"`
	PageWidth     float64            `json:"page_width,omitempty"`
	PageHeight    float64            `json:"page_height,omitempty"`
	Region        *VisualRect        `json:"region,omitempty"`
	Tiles         []VisualTile       `json:"tiles,omitempty"`
	Interactive   *VisualInteractive `json:"interactive,omitempty"`
	Annotated     bool               `json:"annotated,omitempty"`
	Complete      bool               `json:"complete"`
	Readiness     *VisualReadiness   `json:"readiness,omitempty"`
	CappedBy      string             `json:"capped_by,omitempty"`
	LazyTriggered bool               `json:"lazy_triggered,omitempty"`
	Degraded      bool               `json:"degraded,omitempty"`
	DegradeReason string             `json:"degrade_reason,omitempty"`
	Error         string             `json:"error,omitempty"`
	CapturedAt    time.Time          `json:"captured_at"`
}

// VisualTile is a readable slice of a tall capture. Tiles exist because a
// multi-megapixel image is unreadable once a vision consumer downsizes it.
type VisualTile struct {
	Path       string `json:"path"`
	Y          int    `json:"y"`
	Height     int    `json:"height"`
	Bytes      int64  `json:"bytes,omitempty"`
	Downscaled bool   `json:"downscaled,omitempty"`
}

// resolveVisual fills zero limits from the configured policy.
func (r Request) resolveVisual(policy config.RenderVisualConfig) Request {
	visual := r.Visual
	if visual.Mode == VisualOff {
		return r
	}
	visual.MaxPixels = firstPositiveInt64(visual.MaxPixels, policy.MaxPixels)
	visual.MaxHeight = firstPositiveInt(visual.MaxHeight, policy.MaxHeight)
	visual.MaxBytes = firstPositiveInt64(visual.MaxBytes, policy.MaxBytes)
	visual.TileHeight = firstPositiveInt(visual.TileHeight, policy.TileHeight)
	visual.MaxTiles = firstPositiveInt(visual.MaxTiles, policy.MaxTiles)
	visual.MaxElements = firstPositiveInt(visual.MaxElements, policy.MaxElements)
	visual.ReadyTimeout = firstPositiveDuration(visual.ReadyTimeout, time.Duration(policy.ReadyTimeoutMS)*time.Millisecond)
	if strings.TrimSpace(visual.Annotate) == "" {
		visual.Annotate = VisualAnnotateOff
		if policy.Annotate {
			visual.Annotate = VisualAnnotateElements
		}
	}
	r.Visual = visual
	return r
}

// captureVisual materializes the requested region of the already-rendered
// page. A capture failure degrades the manifest; it never discards the text
// page that was already delivered.
func (r chromiumRenderer) captureVisual(ctx context.Context, cdp *cdpClient, sessionID string, req Request) *VisualCapture {
	visual := req.Visual
	capture := &VisualCapture{
		Mode:       string(visual.Mode),
		CapturedAt: time.Now().UTC(),
	}
	if !r.cfg.Visual.Enabled {
		capture.Error = "visual capture disabled by render.visual.enabled"
		return capture
	}
	if strings.TrimSpace(visual.Dir) == "" {
		capture.Error = "visual capture directory is required"
		return capture
	}
	metrics, err := measureVisualPage(ctx, cdp, sessionID)
	if err != nil {
		capture.Error = err.Error()
		return capture
	}
	capture.PageWidth = metrics.PageWidth
	capture.PageHeight = metrics.PageHeight
	capture.Capture = visualCaptureName(visual.Mode)

	if visual.Mode == VisualFull {
		if triggerLazyLoad(ctx, cdp, sessionID, metrics) {
			capture.LazyTriggered = true
			if refreshed, refreshErr := measureVisualPage(ctx, cdp, sessionID); refreshErr == nil {
				metrics = refreshed
				capture.PageWidth = metrics.PageWidth
				capture.PageHeight = metrics.PageHeight
			}
		}
	}
	// The readiness wait gates the frame, not the text page: it runs after the
	// lazy-load pass and before region resolution.
	capture.applyVisualReadiness(ctx, cdp, sessionID, visual)
	if visual.Mode == VisualRegion && visual.Rect == nil {
		rect, rectErr := resolveVisualSelectorRect(ctx, cdp, sessionID, visual.Selector)
		if rectErr != nil {
			capture.Error = rectErr.Error()
			return capture
		}
		visual.Rect = &rect
	}
	clip, cappedBy, err := visualClipFor(visual, metrics)
	if err != nil {
		capture.Error = err.Error()
		return capture
	}
	if clip != nil {
		region := *clip
		capture.Region = &region
	}
	capture.CappedBy = cappedBy
	capture.Complete = cappedBy == ""

	pngData, err := captureVisualPNG(ctx, cdp, sessionID, visual.Mode, clip)
	if err != nil {
		// A full-page request that Chrome refuses still deserves an honest
		// viewport frame instead of a failed read.
		if visual.Mode == VisualFull {
			if fallback, fallbackErr := captureVisualPNG(ctx, cdp, sessionID, VisualViewport, nil); fallbackErr == nil {
				pngData = fallback
				clip = nil
				capture.Capture = "viewport"
				capture.Complete = false
				capture.CappedBy = "capture_failed"
				capture.Degraded = true
				capture.DegradeReason = "full_capture_failed: " + err.Error()
			}
		}
		if pngData == nil {
			capture.Error = err.Error()
			return capture
		}
	}

	if visual.Annotate != VisualAnnotateOff {
		capture.Interactive = r.captureInteractive(ctx, cdp, sessionID, visual, clip)
		if interactive := capture.Interactive; interactive != nil && len(interactive.Elements) > 0 {
			annotated, bodyHeight, annotateErr := annotateVisualPNG(pngData, interactive.Elements, interactive.Origin, interactive.Legend, interactive.Counts)
			if annotateErr != nil {
				interactive.Error = annotateErr.Error()
				capture.Degraded = true
				capture.DegradeReason = firstNonEmptyRenderString(capture.DegradeReason, "annotation_failed: "+annotateErr.Error())
			} else {
				pngData = annotated
				interactive.Annotated = true
				capture.Annotated = true
				capture.BodyHeight = bodyHeight
			}
		}
	}

	shot := finalizeVisualShot(pngData, visual.MaxBytes)
	capture.Format = shot.format
	capture.Degraded = capture.Degraded || shot.degraded
	capture.DegradeReason = firstNonEmptyRenderString(capture.DegradeReason, shot.degradeReason)

	width, height, err := imageSize(shot.data)
	if err != nil {
		capture.Error = err.Error()
		return capture
	}
	capture.Width = width
	capture.Height = height
	capture.Bytes = int64(len(shot.data))

	path, err := writeVisualCapture(visual.Dir, visual.Mode, shot.format, shot.data)
	if err != nil {
		capture.Error = err.Error()
		return capture
	}
	capture.Path = path

	if interactive := capture.Interactive; interactive != nil {
		if manifestPath, manifestErr := writeInteractiveManifest(visual.Dir, interactive); manifestErr == nil {
			interactive.Path = manifestPath
		} else {
			capture.Degraded = true
			capture.DegradeReason = firstNonEmptyRenderString(capture.DegradeReason, "interactive_manifest_failed: "+manifestErr.Error())
		}
	}

	if visual.Tiles && height > visual.TileHeight {
		bodyHeight := height
		if capture.BodyHeight > 0 {
			bodyHeight = capture.BodyHeight
		}
		tiles, tileErr := writeVisualTiles(visual.Dir, shot.data, bodyHeight, visual.TileHeight, visual.MaxTiles)
		if tileErr != nil {
			capture.Degraded = true
			capture.DegradeReason = firstNonEmptyRenderString(capture.DegradeReason, "tiles_failed: "+tileErr.Error())
		}
		capture.Tiles = tiles
	}
	return capture
}

// captureInteractive reads the actionable map. A failure is reported in the
// manifest; the capture itself can still be produced without annotations.
func (r chromiumRenderer) captureInteractive(ctx context.Context, cdp *cdpClient, sessionID string, visual VisualRequest, clip *VisualRect) *VisualInteractive {
	collectCtx, cancel := context.WithTimeout(ctx, visualCaptureBudget)
	defer cancel()
	result, err := collectVisualElements(collectCtx, cdp, sessionID, visual.MaxElements, clip)
	if err != nil {
		return &VisualInteractive{
			Error:  "interactive map unavailable: " + err.Error(),
			Legend: interactiveLegend(),
		}
	}
	return prepareInteractive(result, clip, visual.MaxElements)
}
