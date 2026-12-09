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

// Actions a caller can request on a control of the current map. The map is the
// authorization boundary: a target is addressable only through the element key
// it carried, never through a selector or a page expression.
const (
	ActionClick = "click"
	ActionType  = "type"
)

// ActionRequest asks the renderer to act on one control before the page is
// snapshotted. Key is the stable map key; Kind and Name are the stored identity
// used to refuse a target that changed between the capture and the action.
type ActionRequest struct {
	Action string `json:"action"`
	Ref    string `json:"ref"`
	Key    string `json:"key,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Name   string `json:"name,omitempty"`
	Text   string `json:"text,omitempty"`
	// Submit presses Enter after typing, so a form is submitted in the same
	// page state that received the text. It has no effect on click.
	Submit bool `json:"submit,omitempty"`
}

// ActionResult is the dialog receipt: what was clicked, whether the page
// navigated, and why the action could not be completed when it failed.
type ActionResult struct {
	Action     string `json:"action"`
	Ref        string `json:"ref"`
	Kind       string `json:"kind,omitempty"`
	Name       string `json:"name,omitempty"`
	MatchedBy  string `json:"matched_by,omitempty"`
	BeforeURL  string `json:"before_url,omitempty"`
	AfterURL   string `json:"after_url,omitempty"`
	Navigated  bool   `json:"navigated"`
	DurationMS int64  `json:"duration_ms"`
	// Focused and TextLength are the receipt of a type action: which control
	// received focus and how much text it holds after insertion.
	Focused    string `json:"focused,omitempty"`
	TextLength int    `json:"text_length,omitempty"`
	Error      string `json:"error,omitempty"`
}

func normalizeActionKind(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case ActionClick:
		return ActionClick
	case ActionType:
		return ActionType
	default:
		return ""
	}
}

// performAction resolves the stored target against the freshly loaded page,
// scrolls it into view and dispatches trusted input. The page is never mutated
// by a script of our own beyond scrolling.
func (r chromiumRenderer) performAction(ctx context.Context, cdp *cdpClient, sessionID string, collector *networkCollector, interceptor *fetchInterceptor, req Request) (*ActionResult, error) {
	started := time.Now()
	request := req.Action
	if request == nil {
		return nil, nil
	}
	kind := normalizeActionKind(request.Action)
	if kind == "" {
		return nil, fmt.Errorf("action_unsupported: %q", request.Action)
	}
	if strings.TrimSpace(request.Ref) == "" {
		return nil, errors.New("action_ref_required: an action needs the ref of a captured control")
	}
	result := &ActionResult{
		Action: kind,
		Ref:    strings.TrimSpace(request.Ref),
		Kind:   strings.TrimSpace(request.Kind),
		Name:   strings.TrimSpace(request.Name),
	}
	defer func() { result.DurationMS = time.Since(started).Milliseconds() }()
	if request.Kind == visualKindOff {
		return nil, fmt.Errorf("action_target_disabled: %s is disabled", result.Ref)
	}
	if kind == ActionType && strings.TrimSpace(request.Text) == "" {
		return nil, errors.New("action_text_required: type needs the text to enter")
	}
	beforeURL, _ := cdp.evaluateString(ctx, sessionID, `location.href`)
	result.BeforeURL = beforeURL
	target, matchedBy, _, _, err := resolveActionTarget(ctx, cdp, sessionID, *request)
	if err != nil {
		return nil, err
	}
	result.Kind = target.element.Kind
	result.Name = target.element.Name
	result.MatchedBy = matchedBy
	if request.Kind != "" && target.element.Kind != request.Kind {
		return nil, fmt.Errorf("action_target_changed: %s is now %s, not %s", result.Ref, target.element.Kind, request.Kind)
	}
	if target.element.Kind == visualKindOff {
		return nil, fmt.Errorf("action_target_disabled: %s is disabled", result.Ref)
	}
	if kind == ActionType && target.element.Tag == "select" {
		return nil, fmt.Errorf("action_target_not_editable: %s is a select, not a text field", result.Ref)
	}
	metrics, err := measureVisualPage(ctx, cdp, sessionID)
	if err != nil {
		return nil, err
	}
	if err := scrollActionTarget(ctx, cdp, sessionID, target.element, metrics); err != nil {
		return nil, err
	}
	target, _, _, _, err = resolveActionTarget(ctx, cdp, sessionID, *request)
	if err != nil {
		return nil, err
	}
	if err := clickActionPoint(ctx, cdp, sessionID, target); err != nil {
		return nil, err
	}
	if kind == ActionType {
		focused, _, editable := actionFocusState(ctx, cdp, sessionID)
		if !editable {
			return nil, fmt.Errorf("action_target_not_editable: %s focused %s, which does not accept text", result.Ref, focused)
		}
		if err := typeActionText(ctx, cdp, sessionID, request.Text); err != nil {
			return nil, err
		}
		result.Focused, result.TextLength, _ = actionFocusState(ctx, cdp, sessionID)
		if request.Submit {
			if err := submitActionForm(ctx, cdp, sessionID); err != nil {
				return nil, err
			}
		}
	}
	collector.markActivity()
	if settleErr := waitForApplicationSettled(ctx, cdp, sessionID, collector, interceptor, req.NetworkIdle, renderSettleBudget(req.Timeout)); settleErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		result.Error = "settle_incomplete: " + settleErr.Error()
	}
	afterURL, urlErr := cdp.evaluateString(ctx, sessionID, `location.href`)
	if urlErr != nil {
		// A navigation in flight can destroy the execution context briefly.
		time.Sleep(150 * time.Millisecond)
		afterURL, _ = cdp.evaluateString(ctx, sessionID, `location.href`)
	}
	result.AfterURL = afterURL
	result.Navigated = afterURL != "" && afterURL != beforeURL
	return result, nil
}

// actionCandidate keeps the DOM selector the collector already computed beside
// the public map entry. It is used to hit-test the click point; it is never
// exposed to the caller or stored in the session.
type actionCandidate struct {
	element  VisualElement
	selector string
}

// resolveActionTarget collects the page-wide map and matches the stored target
// by stable key first, then by kind and name if the DOM path changed.
func resolveActionTarget(ctx context.Context, cdp *cdpClient, sessionID string, request ActionRequest) (actionCandidate, string, float64, float64, error) {
	elements, scrollX, scrollY, err := collectActionCandidates(ctx, cdp, sessionID)
	if err != nil {
		return actionCandidate{}, "", 0, 0, err
	}
	if request.Key != "" {
		for _, element := range elements {
			if element.element.Key == request.Key {
				return element, "key", scrollX, scrollY, nil
			}
		}
	}
	wantKind := request.Kind
	wantName := strings.ToLower(strings.TrimSpace(request.Name))
	if wantName == "" {
		return actionCandidate{}, "", 0, 0, fmt.Errorf("action_ref_stale: %s is no longer in the map and has no name to match", request.Ref)
	}
	var matches []actionCandidate
	for _, element := range elements {
		if wantKind != "" && element.element.Kind != wantKind {
			continue
		}
		if strings.ToLower(element.element.Name) == wantName {
			matches = append(matches, element)
		}
	}
	switch len(matches) {
	case 0:
		return actionCandidate{}, "", 0, 0, fmt.Errorf("action_ref_stale: %s (%s %q) is no longer on the page", request.Ref, wantKind, request.Name)
	case 1:
		return matches[0], "name", scrollX, scrollY, nil
	default:
		return actionCandidate{}, "", 0, 0, fmt.Errorf("action_ref_ambiguous: %s matches %d controls named %q", request.Ref, len(matches), request.Name)
	}
}

// collectActionCandidates is the page-wide map an action resolves against.
// The capture map may be windowed; the action still needs to find a control
// that sits below the fold of that capture.
func collectActionCandidates(ctx context.Context, cdp *cdpClient, sessionID string) ([]actionCandidate, float64, float64, error) {
	metrics, err := measureVisualPage(ctx, cdp, sessionID)
	if err != nil {
		return nil, 0, 0, err
	}
	clip := VisualRect{X: 0, Y: 0, Width: metrics.PageWidth, Height: metrics.PageHeight}
	result, err := collectVisualElements(ctx, cdp, sessionID, visualCollectionLimit, &clip)
	if err != nil {
		return nil, 0, 0, err
	}
	elements := make([]actionCandidate, 0, len(result.Elements))
	for _, item := range result.Elements {
		rect := VisualRect{X: item.X, Y: item.Y, Width: item.Width, Height: item.Height}
		if rect.Width < 4 || rect.Height < 4 {
			continue
		}
		kind := normalizeVisualKind(item.Kind)
		if item.Disabled {
			kind = visualKindOff
		}
		elements = append(elements, actionCandidate{
			element: VisualElement{
				Key:  visualElementKey(item.Key),
				Kind: kind,
				Tag:  item.Tag,
				Type: item.Type,
				Name: strings.TrimSpace(item.Name),
				Rect: rect,
			},
			selector: item.Key,
		})
	}
	return elements, result.ScrollX, result.ScrollY, nil
}

// scrollActionTarget centers the control in the viewport. Fixed controls keep
// their viewport position, so the caller re-collects geometry after the scroll
// instead of applying the pre-scroll offsets.
func scrollActionTarget(ctx context.Context, cdp *cdpClient, sessionID string, target VisualElement, metrics visualMetrics) error {
	left := target.Rect.X + target.Rect.Width/2 - metrics.ViewportWidth/2
	top := target.Rect.Y + target.Rect.Height/2 - metrics.ViewportHeight/2
	expression := fmt.Sprintf(`(() => { window.scrollTo(%f, %f); return [window.scrollX, window.scrollY]; })()`,
		math.Max(0, left), math.Max(0, top))
	raw, err := cdp.evaluate(ctx, sessionID, expression, false)
	if err != nil {
		return fmt.Errorf("scroll to action target: %w", err)
	}
	var position []float64
	if err := json.Unmarshal(raw, &position); err != nil {
		return fmt.Errorf("decode scroll position: %w", err)
	}
	return nil
}

func clickActionPoint(ctx context.Context, cdp *cdpClient, sessionID string, target actionCandidate) error {
	selectorJSON, err := json.Marshal(target.selector)
	if err != nil {
		return fmt.Errorf("encode action selector: %w", err)
	}
	expression := fmt.Sprintf(`(() => {
  const SEL = %s;
  let el = null;
  try { el = document.querySelector(SEL); } catch (error) { el = null; }
  if (!el) return null;
  const rect = el.getBoundingClientRect();
  if (rect.width < 1 || rect.height < 1) return null;
  const fractions = [0.5, 0.25, 0.75, 0.1, 0.9];
  for (const fy of fractions) {
    for (const fx of fractions) {
      const x = rect.left + rect.width * fx;
      const y = rect.top + rect.height * fy;
      const hit = document.elementFromPoint(x, y);
      if (hit && (hit === el || el.contains(hit))) return { x: x, y: y, obscured: false };
    }
  }
  return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2, obscured: true };
})()`, selectorJSON)
	raw, err := cdp.evaluate(ctx, sessionID, expression, false)
	if err != nil {
		return fmt.Errorf("hit-test action target: %w", err)
	}
	var point struct {
		X        float64 `json:"x"`
		Y        float64 `json:"y"`
		Obscured bool    `json:"obscured"`
	}
	if len(raw) > 0 && string(raw) != "null" && json.Unmarshal(raw, &point) == nil {
		if point.Obscured {
			return fmt.Errorf("action_target_obscured: another element covers %s", target.element.Name)
		}
		return clickAtPoint(ctx, cdp, sessionID, point.X, point.Y)
	}
	// The selector could not be resolved in this document (for example when
	// the control lives in a frame). Fall back to its page geometry.
	scrollRaw, err := cdp.evaluate(ctx, sessionID, `[window.scrollX || 0, window.scrollY || 0]`, false)
	if err != nil {
		return fmt.Errorf("read action scroll offset: %w", err)
	}
	var scroll []float64
	if err := json.Unmarshal(scrollRaw, &scroll); err != nil || len(scroll) != 2 {
		return fmt.Errorf("decode action scroll offset")
	}
	x := target.element.Rect.X - scroll[0] + target.element.Rect.Width/2
	y := target.element.Rect.Y - scroll[1] + target.element.Rect.Height/2
	return clickAtPoint(ctx, cdp, sessionID, x, y)
}

func clickAtPoint(ctx context.Context, cdp *cdpClient, sessionID string, x, y float64) error {
	steps := []map[string]any{
		{"type": "mouseMoved", "x": x, "y": y, "button": "none", "buttons": 0},
		{"type": "mousePressed", "x": x, "y": y, "button": "left", "buttons": 1, "clickCount": 1},
		{"type": "mouseReleased", "x": x, "y": y, "button": "left", "buttons": 0, "clickCount": 1},
	}
	for _, step := range steps {
		if _, err := cdp.command(ctx, sessionID, "Input.dispatchMouseEvent", step); err != nil {
			return fmt.Errorf("dispatch action click: %w", err)
		}
	}
	return nil
}

// typeActionText replaces the editable content of the focused control with
// trusted text input: select all, then insert.
func typeActionText(ctx context.Context, cdp *cdpClient, sessionID, text string) error {
	for _, event := range []map[string]any{
		{"type": "keyDown", "key": "a", "code": "KeyA", "windowsVirtualKeyCode": 65, "nativeVirtualKeyCode": 65, "modifiers": 2},
		{"type": "keyUp", "key": "a", "code": "KeyA", "windowsVirtualKeyCode": 65, "nativeVirtualKeyCode": 65, "modifiers": 2},
	} {
		if _, err := cdp.command(ctx, sessionID, "Input.dispatchKeyEvent", event); err != nil {
			return fmt.Errorf("select action text: %w", err)
		}
	}
	if _, err := cdp.command(ctx, sessionID, "Input.insertText", map[string]any{"text": text}); err != nil {
		return fmt.Errorf("insert action text: %w", err)
	}
	return nil
}

// actionFocusState reports which control kept focus and how much text it holds.
// It never returns the text itself.
func actionFocusState(ctx context.Context, cdp *cdpClient, sessionID string) (string, int, bool) {
	raw, err := cdp.evaluate(ctx, sessionID, `(() => {
		let el = document.activeElement;
		while (el) {
			if (el.shadowRoot && el.shadowRoot.activeElement) { el = el.shadowRoot.activeElement; continue; }
			if (el.tagName === 'IFRAME') {
				try {
					const doc = el.contentDocument;
					if (doc && doc.activeElement) { el = doc.activeElement; continue; }
				} catch (error) { /* cross-origin frame: keep the frame element */ }
			}
			break;
		}
		if (!el) return { tag: '', length: -1, editable: false };
		const length = typeof el.value === 'string' ? el.value.length : (el.isContentEditable ? (el.textContent || '').length : -1);
		const editable = el.isContentEditable === true || el.tagName === 'INPUT' || el.tagName === 'TEXTAREA';
		return { tag: el.tagName ? el.tagName.toLowerCase() : '', length: length, editable: editable };
	})()`, false)
	if err != nil {
		return "", -1, false
	}
	var state struct {
		Tag      string `json:"tag"`
		Length   int    `json:"length"`
		Editable bool   `json:"editable"`
	}
	if json.Unmarshal(raw, &state) != nil {
		return "", -1, false
	}
	return state.Tag, state.Length, state.Editable
}

// submitActionForm presses Enter on the focused control. The page's own form
// handler decides what happens; we only supply the key.
func submitActionForm(ctx context.Context, cdp *cdpClient, sessionID string) error {
	for _, event := range []map[string]any{
		{"type": "keyDown", "key": "Enter", "code": "Enter", "text": "\r", "unmodifiedText": "\r", "windowsVirtualKeyCode": 13, "nativeVirtualKeyCode": 13},
		{"type": "keyUp", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "nativeVirtualKeyCode": 13},
	} {
		if _, err := cdp.command(ctx, sessionID, "Input.dispatchKeyEvent", event); err != nil {
			return fmt.Errorf("submit action form: %w", err)
		}
	}
	return nil
}
