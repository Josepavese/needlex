package rendering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	visualCaptureBudget = 10 * time.Second
	visualLazyBudget    = 3500 * time.Millisecond
	visualImageWait     = 1500 * time.Millisecond
	visualLazySteps     = 24
	// visualConsumerPixels is the raster size a vision consumer can ingest
	// without downscaling. Past it, body text becomes illegible.
	visualConsumerPixels = 1_100_000
)

type visualMetrics struct {
	PageWidth      float64
	PageHeight     float64
	ViewportWidth  float64
	ViewportHeight float64
	DPR            float64
}

func measureVisualPage(ctx context.Context, cdp *cdpClient, sessionID string) (visualMetrics, error) {
	measureCtx, cancel := context.WithTimeout(ctx, visualCaptureBudget)
	defer cancel()
	result, err := cdp.command(measureCtx, sessionID, "Page.getLayoutMetrics", map[string]any{})
	if err == nil {
		var metrics struct {
			CSSContentSize struct {
				Width  float64 `json:"width"`
				Height float64 `json:"height"`
			} `json:"cssContentSize"`
			CSSLayoutViewport struct {
				ClientWidth  float64 `json:"clientWidth"`
				ClientHeight float64 `json:"clientHeight"`
			} `json:"cssLayoutViewport"`
			ContentSize struct {
				Width  float64 `json:"width"`
				Height float64 `json:"height"`
			} `json:"contentSize"`
			LayoutViewport struct {
				ClientWidth  float64 `json:"clientWidth"`
				ClientHeight float64 `json:"clientHeight"`
			} `json:"layoutViewport"`
		}
		if json.Unmarshal(result, &metrics) == nil {
			pageWidth := maxFloat(metrics.CSSContentSize.Width, metrics.ContentSize.Width)
			pageHeight := maxFloat(metrics.CSSContentSize.Height, metrics.ContentSize.Height)
			viewportWidth := maxFloat(metrics.CSSLayoutViewport.ClientWidth, metrics.LayoutViewport.ClientWidth)
			viewportHeight := maxFloat(metrics.CSSLayoutViewport.ClientHeight, metrics.LayoutViewport.ClientHeight)
			if pageWidth > 0 && pageHeight > 0 && viewportWidth > 0 && viewportHeight > 0 {
				dpr, _ := evaluateFloat(measureCtx, cdp, sessionID, `window.devicePixelRatio || 1`)
				return visualMetrics{
					PageWidth:      pageWidth,
					PageHeight:     pageHeight,
					ViewportWidth:  viewportWidth,
					ViewportHeight: viewportHeight,
					DPR:            firstPositiveFloat(dpr, 1),
				}, nil
			}
		}
	}
	value, err := evaluateJSONText(measureCtx, cdp, sessionID, `JSON.stringify({
		w: Math.max(document.documentElement ? document.documentElement.scrollWidth : 0, document.body ? document.body.scrollWidth : 0),
		h: Math.max(document.documentElement ? document.documentElement.scrollHeight : 0, document.body ? document.body.scrollHeight : 0),
		vw: window.innerWidth, vh: window.innerHeight, dpr: window.devicePixelRatio || 1
	})`)
	if err != nil {
		return visualMetrics{}, fmt.Errorf("measure visual page: %w", err)
	}
	var fallback struct {
		W   float64 `json:"w"`
		H   float64 `json:"h"`
		VW  float64 `json:"vw"`
		VH  float64 `json:"vh"`
		DPR float64 `json:"dpr"`
	}
	if err := json.Unmarshal([]byte(value), &fallback); err != nil {
		return visualMetrics{}, fmt.Errorf("parse visual metrics: %w", err)
	}
	if fallback.W <= 0 || fallback.H <= 0 || fallback.VW <= 0 || fallback.VH <= 0 {
		return visualMetrics{}, errors.New("renderer reported empty page geometry")
	}
	return visualMetrics{
		PageWidth:      fallback.W,
		PageHeight:     fallback.H,
		ViewportWidth:  fallback.VW,
		ViewportHeight: fallback.VH,
		DPR:            firstPositiveFloat(fallback.DPR, 1),
	}, nil
}

// visualClipFor applies the configured budgets. Capped coverage is reported as
// a reason instead of a shorter page that looks complete.
func visualClipFor(visual VisualRequest, metrics visualMetrics) (*VisualRect, string, error) {
	maxPixels := firstPositiveInt64(visual.MaxPixels, 24_000_000)
	maxHeight := firstPositiveInt(visual.MaxHeight, 20_000)
	switch visual.Mode {
	case VisualViewport:
		return nil, "", nil
	case VisualFull:
		width := metrics.PageWidth
		if width <= 0 {
			return nil, "", errors.New("visual capture page width is empty")
		}
		height := metrics.PageHeight
		if limit := float64(maxHeight); height > limit {
			height = limit
		}
		clip := &VisualRect{X: 0, Y: 0, Width: width, Height: height}
		cappedBy := ""
		if fitVisualPixelBudget(clip, maxPixels) {
			cappedBy = "max_pixels"
		} else if height+1 < metrics.PageHeight {
			cappedBy = "max_height"
		}
		return clip, cappedBy, nil
	case VisualRegion:
		if visual.Rect == nil {
			return nil, "", errors.New("visual region requires a rectangle or a selector")
		}
		rect := *visual.Rect
		if rect.Width <= 0 || rect.Height <= 0 {
			return nil, "", errors.New("visual region width and height must be positive")
		}
		width := minFloat(rect.Width, metrics.PageWidth)
		height := minFloat(rect.Height, metrics.PageHeight)
		if width <= 0 || height <= 0 {
			return nil, "", errors.New("visual region is outside the page")
		}
		clip := &VisualRect{X: maxFloat(rect.X, 0), Y: maxFloat(rect.Y, 0), Width: width, Height: height}
		cappedBy := ""
		if fitVisualPixelBudget(clip, maxPixels) {
			cappedBy = "max_pixels"
		}
		return clip, cappedBy, nil
	}
	return nil, "", fmt.Errorf("unsupported visual mode %q", visual.Mode)
}

// fitVisualPixelBudget snaps the clip to whole output pixels and shrinks the
// height until width*height fits. Sub-pixel flooring is not a budget event, so
// only a real overflow reports capped coverage. The raster is
// device-independent here because the clip carries scale=1.
func fitVisualPixelBudget(clip *VisualRect, maxPixels int64) bool {
	clip.Width = math.Floor(clip.Width)
	clip.Height = math.Floor(clip.Height)
	if clip.Width < 1 {
		clip.Width = 1
	}
	if clip.Height < 1 {
		clip.Height = 1
	}
	if maxPixels <= 0 || int64(clip.Width)*int64(clip.Height) <= maxPixels {
		return false
	}
	clip.Height = math.Floor(float64(maxPixels) / clip.Width)
	if clip.Height < 1 {
		clip.Height = 1
	}
	return true
}

func resolveVisualSelectorRect(ctx context.Context, cdp *cdpClient, sessionID, selector string) (VisualRect, error) {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return VisualRect{}, errors.New("visual region requires a rectangle or a selector")
	}
	quoted, err := json.Marshal(selector)
	if err != nil {
		return VisualRect{}, err
	}
	rectCtx, cancel := context.WithTimeout(ctx, visualCaptureBudget)
	defer cancel()
	// Real pages ship hidden duplicates of the same landmark, so the first
	// painted match wins instead of the first match in document order.
	// A landmark such as <main> is often display:contents, so a zero box falls
	// back to the union of its painted descendants. Without this, the most
	// natural selector in the page fails while the page clearly has content.
	expression := fmt.Sprintf(`(() => {
		const nodes = Array.from(document.querySelectorAll(%s));
		if (nodes.length === 0) return JSON.stringify({kind: "missing"});
		const box = r => r.width > 0 && r.height > 0;
		for (const el of nodes) {
			const r = el.getBoundingClientRect();
			if (box(r)) {
				return JSON.stringify({kind: "box", x: r.left + window.scrollX, y: r.top + window.scrollY, width: r.width, height: r.height});
			}
		}
		for (const el of nodes) {
			let x1 = Infinity, y1 = Infinity, x2 = -Infinity, y2 = -Infinity, found = false;
			for (const child of Array.from(el.querySelectorAll("*")).slice(0, 200)) {
				const r = child.getBoundingClientRect();
				if (!box(r)) continue;
				found = true;
				x1 = Math.min(x1, r.left); y1 = Math.min(y1, r.top);
				x2 = Math.max(x2, r.right); y2 = Math.max(y2, r.bottom);
			}
			if (found) {
				return JSON.stringify({kind: "box", source: "descendants", x: x1 + window.scrollX, y: y1 + window.scrollY, width: x2 - x1, height: y2 - y1});
			}
		}
		return JSON.stringify({kind: "hidden", matches: nodes.length});
	})()`, quoted)
	value, err := evaluateJSONText(rectCtx, cdp, sessionID, expression)
	if err != nil {
		return VisualRect{}, fmt.Errorf("resolve visual selector: %w", err)
	}
	var resolved struct {
		Kind    string  `json:"kind"`
		Matches int     `json:"matches"`
		X       float64 `json:"x"`
		Y       float64 `json:"y"`
		Width   float64 `json:"width"`
		Height  float64 `json:"height"`
	}
	if err := json.Unmarshal([]byte(value), &resolved); err != nil {
		return VisualRect{}, fmt.Errorf("parse visual selector rectangle: %w", err)
	}
	switch resolved.Kind {
	case "missing":
		return VisualRect{}, fmt.Errorf("visual selector %q matched no element", selector)
	case "hidden":
		return VisualRect{}, fmt.Errorf("visual selector %q matched %d element(s), none with a visible box", selector, resolved.Matches)
	}
	if resolved.Width <= 0 || resolved.Height <= 0 {
		return VisualRect{}, fmt.Errorf("visual selector %q has no visible box", selector)
	}
	return VisualRect{X: resolved.X, Y: resolved.Y, Width: resolved.Width, Height: resolved.Height}, nil
}

// triggerLazyLoad scrolls the page through its height so deferred images and
// observers paint before a single beyond-viewport capture. Steps and time are
// bounded; a page that keeps growing is captured as far as it got.
func triggerLazyLoad(ctx context.Context, cdp *cdpClient, sessionID string, metrics visualMetrics) bool {
	if metrics.PageHeight <= metrics.ViewportHeight*1.1 {
		return false
	}
	lazyCtx, cancel := context.WithTimeout(ctx, visualLazyBudget)
	defer cancel()
	expression := fmt.Sprintf(`(async () => {
		const step = Math.max(window.innerHeight - 48, 320);
		const limit = Math.max(document.documentElement ? document.documentElement.scrollHeight : 0, document.body ? document.body.scrollHeight : 0);
		let y = 0, steps = 0;
		while (y < limit && steps < %d) {
			y += step;
			window.scrollTo(0, y);
			steps++;
			await new Promise(r => setTimeout(r, 60));
		}
		window.scrollTo(0, 0);
		await new Promise(r => setTimeout(r, 120));
		return steps;
	})()`, visualLazySteps)
	if _, err := evaluateJSONText(lazyCtx, cdp, sessionID, expression); err != nil {
		return false
	}
	waitCtx, waitCancel := context.WithTimeout(ctx, visualImageWait)
	defer waitCancel()
	_, _ = evaluateJSONText(waitCtx, cdp, sessionID, `new Promise(resolve => {
		const pending = Array.from(document.images).filter(img => !img.complete);
		if (pending.length === 0) return resolve(0);
		let left = pending.length;
		const done = () => { left--; if (left <= 0) resolve(pending.length); };
		pending.forEach(img => {
			img.addEventListener('load', done, {once: true});
			img.addEventListener('error', done, {once: true});
		});
		setTimeout(() => resolve(-pending.length), %d);
	})`)
	return true
}
