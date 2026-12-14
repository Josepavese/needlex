package rendering

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/josepavese/needlex/internal/platform"
)

// Interactive map modes. The map is evidence of what a page offers an agent;
// it never performs an action.
const (
	VisualAnnotateOff      = "off"
	VisualAnnotateElements = "elements"
)

const (
	visualKindLink   = "link"
	visualKindButton = "button"
	visualKindInput  = "input"
	visualKindJS     = "js"
	visualKindOff    = "disabled"
)

const (
	visualColorLink     = "#1E6FFF"
	visualColorButton   = "#12A150"
	visualColorInput    = "#E0930B"
	visualColorJS       = "#A855F7"
	visualColorDisabled = "#6B7280"
)

// VisualElement is one actionable control found in the rendered DOM, in page
// coordinates. Ref is the short index drawn on the annotated capture.
type VisualElement struct {
	Ref         string     `json:"ref"`
	Key         string     `json:"key,omitempty"`
	Kind        string     `json:"kind"`
	Tag         string     `json:"tag"`
	Type        string     `json:"type,omitempty"`
	Role        string     `json:"role,omitempty"`
	Name        string     `json:"name,omitempty"`
	Label       string     `json:"label,omitempty"`
	Placeholder string     `json:"placeholder,omitempty"`
	Required    bool       `json:"required,omitempty"`
	Filled      bool       `json:"filled,omitempty"`
	Href        string     `json:"href,omitempty"`
	Scripted    bool       `json:"scripted,omitempty"`
	Disabled    bool       `json:"disabled,omitempty"`
	Rect        VisualRect `json:"rect"`
}

// VisualLegend is the color contract carried by every surface, so an agent
// reading only text and an agent reading only the image see the same map.
type VisualLegend struct {
	Kind  string `json:"kind"`
	Color string `json:"color"`
	Label string `json:"label"`
}

// VisualInteractive is the manifest of the actionable map: totals per kind,
// the elements themselves (bounded) and where the complete list lives.
type VisualInteractive struct {
	Elements    []VisualElement `json:"elements,omitempty"`
	Total       int             `json:"total"`
	Captured    int             `json:"captured,omitempty"`
	Truncated   bool            `json:"truncated,omitempty"`
	MaxElements int             `json:"max_elements,omitempty"`
	Counts      map[string]int  `json:"counts,omitempty"`
	Legend      []VisualLegend  `json:"legend,omitempty"`
	Path        string          `json:"path,omitempty"`
	Annotated   bool            `json:"annotated"`
	Error       string          `json:"error,omitempty"`
	// Origin is the capture's top-left in page coordinates: the annotation
	// transform, not part of the public manifest.
	Origin VisualRect `json:"-"`
	// Window is every control inside the capture, including the ones beyond
	// the packet's max_elements head. It is written to interactive.json only.
	Window []VisualElement `json:"-"`
	// CollectionTruncated reports that the page-side collection bound stopped
	// the scan, so even interactive.json is incomplete.
	CollectionTruncated bool `json:"-"`
}

type visualCollectorElement struct {
	Key         string  `json:"key"`
	Kind        string  `json:"kind"`
	Tag         string  `json:"tag"`
	Type        string  `json:"type"`
	Role        string  `json:"role"`
	Name        string  `json:"name"`
	Label       string  `json:"label"`
	Placeholder string  `json:"placeholder"`
	Required    bool    `json:"required"`
	Filled      bool    `json:"filled"`
	Href        string  `json:"href"`
	Scripted    bool    `json:"scripted"`
	Disabled    bool    `json:"disabled"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
}

type visualCollectorResult struct {
	Elements  []visualCollectorElement `json:"elements"`
	Total     int                      `json:"total"`
	Truncated bool                     `json:"truncated"`
	ScrollX   float64                  `json:"scroll_x"`
	ScrollY   float64                  `json:"scroll_y"`
	ViewportW float64                  `json:"viewport_width"`
	ViewportH float64                  `json:"viewport_height"`
}

// visualCollectionLimit bounds the controls collected inside the capture for
// the complete sidecar manifest. The packet is smaller; the sidecar is the
// whole map, up to a bound that keeps one read's memory predictable.
const visualCollectionLimit = 2000

// collectVisualElements reads the actionable controls of the rendered page.
// The capture window is passed to the page so a long page spends its element
// budget on the controls the image can actually show, not on the first ones in
// DOM order.
func collectVisualElements(ctx context.Context, cdp *cdpClient, sessionID string, maxElements int, clip *VisualRect) (visualCollectorResult, error) {
	window := VisualRect{}
	windowed := clip != nil
	if windowed {
		window = *clip
	}
	collect := maxElements
	if collect < visualCollectionLimit {
		collect = visualCollectionLimit
	}
	expression := fmt.Sprintf(visualElementsScript, collect, windowed, window.X, window.Y, window.Width, window.Height)
	raw, err := cdp.evaluate(ctx, sessionID, expression, false)
	if err != nil {
		return visualCollectorResult{}, err
	}
	var result visualCollectorResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return visualCollectorResult{}, fmt.Errorf("decode interactive map: %w", err)
	}
	markScriptedElements(ctx, cdp, sessionID, result.Elements)
	return result, nil
}

// markScriptedElements asks the debugger which non-native controls actually
// carry a click/pointer listener. The DOM cannot answer that question, so an
// inline-onclick check alone miscounts controls: a div with
// addEventListener('click') is scripted even with no attribute, and a role
// button with no listener is not. The probe is bounded so one read stays cheap.
func markScriptedElements(ctx context.Context, cdp *cdpClient, sessionID string, elements []visualCollectorElement) {
	const probeBudget = 60
	probed := 0
	for index := range elements {
		if probed >= probeBudget {
			return
		}
		item := &elements[index]
		if item.Scripted || !listenerCandidate(*item) {
			continue
		}
		selector, err := json.Marshal(item.Key)
		if err != nil {
			continue
		}
		raw, err := cdp.command(ctx, sessionID, "Runtime.evaluate", map[string]any{
			"expression":    fmt.Sprintf("document.querySelector(%s)", selector),
			"returnByValue": false,
		})
		if err != nil {
			continue
		}
		var node struct {
			Result struct {
				ObjectID string `json:"objectId"`
			} `json:"result"`
		}
		if json.Unmarshal(raw, &node) != nil || node.Result.ObjectID == "" {
			continue
		}
		probed++
		listeners, err := cdp.command(ctx, sessionID, "DOMDebugger.getEventListeners", map[string]any{
			"objectId": node.Result.ObjectID,
			"depth":    0,
			"pierce":   true,
		})
		if err != nil {
			continue
		}
		var found struct {
			Listeners []struct {
				Type string `json:"type"`
			} `json:"listeners"`
		}
		if json.Unmarshal(listeners, &found) != nil {
			continue
		}
		for _, listener := range found.Listeners {
			switch listener.Type {
			case "click", "pointerdown", "pointerup", "mousedown", "touchstart", "keydown":
				item.Scripted = true
			}
			if item.Scripted {
				break
			}
		}
	}
}

func listenerCandidate(item visualCollectorElement) bool {
	switch item.Tag {
	case "a", "area", "button", "input", "select", "textarea", "summary":
		return false
	default:
		return true
	}
}

// interactiveLegend is the single source of the color contract.
func interactiveLegend() []VisualLegend {
	return []VisualLegend{
		{Kind: visualKindLink, Color: visualColorLink, Label: "LINK"},
		{Kind: visualKindButton, Color: visualColorButton, Label: "BUTTON"},
		{Kind: visualKindInput, Color: visualColorInput, Label: "INPUT"},
		{Kind: visualKindJS, Color: visualColorJS, Label: "JS"},
		{Kind: visualKindOff, Color: visualColorDisabled, Label: "DISABLED"},
	}
}

// prepareInteractive keeps the controls the capture can actually show,
// numbers them in reading order, and reports what it had to leave out.
func prepareInteractive(result visualCollectorResult, clip *VisualRect, maxElements int) *VisualInteractive {
	interactive := &VisualInteractive{
		Total:       result.Total,
		MaxElements: maxElements,
		Legend:      interactiveLegend(),
		Counts:      map[string]int{},
	}
	if maxElements <= 0 {
		maxElements = 200
	}
	window := VisualRect{
		X:      result.ScrollX,
		Y:      result.ScrollY,
		Width:  result.ViewportW,
		Height: result.ViewportH,
	}
	if clip != nil {
		window = *clip
	}
	interactive.Origin = VisualRect{X: window.X, Y: window.Y}
	kept := make([]VisualElement, 0, min(len(result.Elements), maxElements))
	for _, item := range result.Elements {
		rect := VisualRect{X: item.X, Y: item.Y, Width: item.Width, Height: item.Height}
		if rect.Width < 4 || rect.Height < 4 {
			continue
		}
		if !rect.intersects(window) {
			continue
		}
		kind := normalizeVisualKind(item.Kind)
		if kind == visualKindLink && (item.Href == "" || strings.HasPrefix(item.Href, "#")) {
			// Without a real destination the control cannot navigate; say so
			// instead of promising a link click that only runs script.
			kind = visualKindJS
		}
		kept = append(kept, VisualElement{
			Key:         visualElementKey(item.Key),
			Kind:        kind,
			Tag:         item.Tag,
			Type:        item.Type,
			Role:        item.Role,
			Name:        strings.TrimSpace(item.Name),
			Label:       strings.TrimSpace(item.Label),
			Placeholder: strings.TrimSpace(item.Placeholder),
			Required:    item.Required,
			Filled:      item.Filled,
			Href:        item.Href,
			Scripted:    item.Scripted,
			Disabled:    item.Disabled,
			Rect:        rect,
		})
	}
	sort.SliceStable(kept, func(left, right int) bool {
		if kept[left].Rect.Y != kept[right].Rect.Y {
			return kept[left].Rect.Y < kept[right].Rect.Y
		}
		return kept[left].Rect.X < kept[right].Rect.X
	})
	for index := range kept {
		kept[index].Ref = fmt.Sprintf("e%d", index+1)
		if kept[index].Disabled {
			kept[index].Kind = visualKindOff
		}
		interactive.Counts[kept[index].Kind] += 1
	}
	interactive.Window = kept
	interactive.Captured = len(kept)
	interactive.Elements = kept
	if len(kept) > maxElements {
		interactive.Elements = kept[:maxElements]
		interactive.Truncated = true
	}
	interactive.CollectionTruncated = result.Truncated
	interactive.Truncated = interactive.Truncated || result.Truncated
	return interactive
}

func normalizeVisualKind(kind string) string {
	switch kind {
	case visualKindLink, visualKindButton, visualKindInput, visualKindJS:
		return kind
	default:
		return visualKindJS
	}
}

// visualElementKey is a short, stable identity for a control: the same DOM path
// yields the same key across captures, unlike the per-capture Ref.
func visualElementKey(path string) string {
	if path == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:4])
}

func (rect VisualRect) intersects(other VisualRect) bool {
	if rect.Width <= 0 || rect.Height <= 0 {
		return false
	}
	return rect.X < other.X+other.Width && rect.X+rect.Width > other.X &&
		rect.Y < other.Y+other.Height && rect.Y+rect.Height > other.Y
}

// interactiveManifest is the complete sidecar: the same contract as the
// packet, with every control the capture window holds instead of its head.
type interactiveManifest struct {
	Total           int             `json:"total"`
	Captured        int             `json:"captured"`
	Truncated       bool            `json:"truncated,omitempty"`
	MaxElements     int             `json:"max_elements,omitempty"`
	CollectionLimit int             `json:"collection_limit,omitempty"`
	Counts          map[string]int  `json:"counts,omitempty"`
	Legend          []VisualLegend  `json:"legend,omitempty"`
	Annotated       bool            `json:"annotated"`
	Error           string          `json:"error,omitempty"`
	Elements        []VisualElement `json:"elements,omitempty"`
}

// writeInteractiveManifest stores the complete map beside the image, because
// the packet carries only the head of the list.
func writeInteractiveManifest(dir string, interactive *VisualInteractive) (string, error) {
	data, err := json.MarshalIndent(interactiveManifest{
		Total:           interactive.Total,
		Captured:        interactive.Captured,
		Truncated:       interactive.CollectionTruncated,
		MaxElements:     interactive.MaxElements,
		CollectionLimit: visualCollectionLimit,
		Counts:          interactive.Counts,
		Legend:          interactive.Legend,
		Annotated:       interactive.Annotated,
		Error:           interactive.Error,
		Elements:        interactive.Window,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	return platform.WriteCaptureArtifact(dir, "interactive.json", append(data, '\n'))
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
