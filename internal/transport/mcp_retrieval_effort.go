package transport

import (
	"fmt"
	"strings"

	"github.com/josepavese/needlex/internal/config"
)

const (
	retrievalEffortMinimal    = "minimal"
	retrievalEffortLight      = "light"
	retrievalEffortBalanced   = "balanced"
	retrievalEffortStandard   = "standard"
	retrievalEffortExhaustive = "exhaustive"
)

var retrievalEffortLanes = map[string]int{
	retrievalEffortMinimal:    0,
	retrievalEffortLight:      1,
	retrievalEffortBalanced:   2,
	retrievalEffortStandard:   3,
	retrievalEffortExhaustive: 4,
}

func retrievalEffortSchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"enum":        []string{retrievalEffortMinimal, retrievalEffortLight, retrievalEffortBalanced, retrievalEffortStandard, retrievalEffortExhaustive},
		"default":     retrievalEffortStandard,
		"description": "Optional retrieval effort for semantic extraction and internal escalation. This is not a result count, page count, crawl depth, or candidate limit. Omit it for standard behavior.",
	}
}

func renderModeSchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"enum":        []string{"auto", "off", "required"},
		"default":     "auto",
		"description": "Optional JavaScript rendering mode for the final page read. auto reads declared agent-readable sources first, then renders when the static surface is thin, client-rendered, or does not cover the objective, capturing rendered DOM plus textual application data from fetch/XHR, SSE, and received WebSocket frames; the result reports content_source, network_truncated, and render_degraded so application data delivery stays checkable. off forbids browser rendering. required forces a browser read and fails if the rendered DOM cannot be obtained.",
	}
}

func applyMCPRetrievalEffort(args map[string]any, cfg *config.Config) error {
	if _, ok := args["lane_max"]; ok {
		return fmt.Errorf("unsupported field lane_max; use retrieval_effort with one of: %s", retrievalEffortValues())
	}
	if _, ok := args["quality_budget"]; ok {
		return fmt.Errorf("unsupported field quality_budget; use retrieval_effort with one of: %s", retrievalEffortValues())
	}
	raw, ok := args["retrieval_effort"]
	if !ok || raw == nil {
		return nil
	}
	value, ok := raw.(string)
	if !ok {
		return fmt.Errorf("retrieval_effort must be a string with one of: %s", retrievalEffortValues())
	}
	return applyRetrievalEffort(value, cfg)
}

func applyRetrievalEffort(value string, cfg *config.Config) error {
	effort := strings.ToLower(strings.TrimSpace(value))
	if effort == "" {
		return nil
	}
	lane, ok := retrievalEffortLanes[effort]
	if !ok {
		return fmt.Errorf("retrieval_effort must be one of: %s", retrievalEffortValues())
	}
	cfg.Runtime.LaneMax = lane
	return nil
}

func retrievalEffortValues() string {
	return strings.Join([]string{retrievalEffortMinimal, retrievalEffortLight, retrievalEffortBalanced, retrievalEffortStandard, retrievalEffortExhaustive}, ", ")
}

func visualModeSchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"enum":        []string{"off", "viewport", "full", "region"},
		"default":     "off",
		"description": "Optional raster evidence from the same browser render, delivered as a file plus a visual_capture manifest. viewport captures the visible frame; full captures the whole page within render.visual.max_pixels/max_height and reports capped_by when it stops short; region captures visual_region or visual_selector. Capture requires a rendered HTML page, so it forces a render; combine with render=off is rejected. Docs, data tables and dashboards can then be checked visually without a second browser session. This is not OCR: pixels never become ranking text.",
	}
}

func visualRegionSchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"description": "Region rectangle x,y,width,height in CSS pixels for visual=region. Coordinates are page coordinates, not viewport coordinates, so any section can be addressed without scrolling. Implies visual=region.",
	}
}

func visualSelectorSchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"description": "CSS selector whose bounding box is captured for visual=region; fails with a visible visual_capture.error when nothing matches or the box is empty. Implies visual=region.",
	}
}

func visualTilesSchema() map[string]any {
	return map[string]any{
		"type":        "boolean",
		"description": "Split a tall full-page or region capture into readable vertical tiles (default true). A multi-megapixel image is downscaled by vision consumers until text is illegible, so tiles are the readable artifact.",
	}
}

func visualAnnotateSchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"enum":        []string{"elements", "off"},
		"description": "Annotate the captured image with the interactive map (default elements, from render.visual.annotate). Every actionable control gets a bordered box in its kind color and a numbered ref drawn on the pixels; a legend band below the page pixels names each color and its count. Colors: #1E6FFF link (a/area with a real href), #12A150 button (button, submit inputs, summary, role=button/tab/menuitem), #E0930B input (text inputs, select, textarea, contenteditable, role=checkbox/radio/textbox/combobox), #A855F7 js (non-native control driven by a click handler or javascript: href), #6B7280 disabled (disabled attribute or aria-disabled=true). The packet's visual_capture.interactive carries the same list as text plus total, captured, legend, counts and per-element ref, key, kind, tag, role, name, href, scripted flag and rect in page coordinates, bounded by render.visual.max_elements; interactive.json beside the image holds the whole capture (up to 2000 controls, collection_limit); a truncated flag inside that sidecar means the collection bound was hit. Refs are valid for this capture only: correlate captures with key, a stable hash of the DOM path. Use off for a clean image.",
	}
}

func visualReadySchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"description": "Opt-in paint-readiness condition for the capture: a CSS selector that must match at least one painted element (non-empty box, visible computed style) before the raster is taken. Use it when the page paints late — a delayed video hero, a hydration layer, a spinner replaced by content — so the frame shows what the page finally painted instead of its loading state. Strict: the wait is bounded by visual_ready_timeout_ms and by the render deadline, and on expiry the packet still returns the frame but reports visual_capture.readiness.satisfied=false with reason deadline_expired (or operation_deadline) and marks the capture degraded; it never waits unbounded and never silently pretends the loading state is the final page. Choose the selector that names the painted state (for example the hero content that replaces the loading layer), since an element covered by an overlay still counts as painted. Requires visual.",
	}
}

func visualReadyTimeoutSchema() map[string]any {
	return map[string]any{
		"type":        "integer",
		"description": "Readiness wait deadline in milliseconds for visual_ready (default render.visual.ready_timeout_ms = 10000). The remaining render deadline always caps the wait; visual_capture.readiness reports the effective deadline_ms and waited_ms. Requires visual_ready.",
	}
}

func visualViewportSchema(dimension string) map[string]any {
	return map[string]any{
		"type":        "integer",
		"description": "Pin the render's CSS viewport " + dimension + " in pixels (1-4096). Applied before navigation and layout, so responsive breakpoints render at the requested size instead of being cropped after the fact — use it for mobile-versus-desktop visual comparisons. Must be set together with viewport_" + oppositeVisualViewportDimension(dimension) + "; requires visual. The receipt's viewport_width/viewport_height report the effective layout viewport, so a comparison can be validated against what actually rendered.",
	}
}

func oppositeVisualViewportDimension(dimension string) string {
	if dimension == "width" {
		return "height"
	}
	return "width"
}

func visualLayoutSchema() map[string]any {
	return map[string]any{
		"type":        "boolean",
		"description": "Add the bounded layout projection to the receipt (visual_capture.layout), sampled from the same render with no supplied JavaScript and no extra navigation: the primary visible heading with its bounding box and computed font (family, size, weight, line height), the bounded list of visible heading landmarks in page coordinates (headings_total/headings_truncated, so a responsive duplicate that is display:none is not counted; visual_layout_headings raises the 12-heading default up to the cap), the header/nav box and position, the media state (absent/hidden/visible with dimensions, ready state, playback and a center-point occlusion hit-test; visible video adds intrinsic dimensions when ready, computed object_fit/object_position, tri-state clipping and visible_bounds, with media_items/media_total/media_truncated for the bounded same-frame list), primary rendered section outlines in document order with their vertical bounds, and selected image/media URLs grouped by the URL the browser actually chose at this viewport (repeated URLs keep their placements, with the containing section ordinal/label, rendered box, loaded/unobserved state and clipping visibility). Absent sections are listed in missing; sections_total/assets_total/asset_placements_total, the truncated flags and limits report sample bounds. Independent of the raster and the control map. Requires visual.",
	}
}

func visualLayoutLimitSchema() map[string]any {
	return map[string]any{
		"type":        "integer",
		"minimum":     1,
		"maximum":     visualLayoutSamplesMax,
		"description": "Bound each layout projection list (sections, media items, distinct selected assets and placements per asset); defaults to render.visual.max_layout_samples. A lower explicit limit reports sections_truncated/assets_truncated/media_truncated and the effective limits in visual_capture.layout. Requires visual_layout=true.",
	}
}

func visualLayoutHeadingsSchema() map[string]any {
	return map[string]any{
		"type":        "integer",
		"minimum":     1,
		"maximum":     visualLayoutHeadingsMax,
		"description": "Bound the layout projection heading list; defaults to render.visual.max_layout_headings (12). Raise it, within the cap, to sample headings below the first 12 while keeping the primary heading and truthful headings_total/headings_truncated/limits evidence. Requires visual_layout=true.",
	}
}

func visualOutputDirSchema() map[string]any {
	return map[string]any{
		"type":        "string",
		"description": "Caller-owned directory for visual capture artifacts instead of the persistent state visual tree. The capture writes beneath this directory only and reports visual_capture.output.caller_owned=true with persistent_copies=false, so the caller can retire the rasters without losing reading metadata (trace/proof/fingerprint remain in the state root). Requires visual.",
	}
}
