package rendering

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Bounded sampling limits for the layout projection. The projection is
// evidence about one frame, not a DOM export: caps keep it compact and the
// manifest reports what they cut.
const (
	layoutHeadingLimit = 12
	layoutTextLimit    = 120
	layoutSampleBudget = 5 * time.Second
)

// VisualLayout is the optional layout projection of the captured frame: the
// heading geometry and computed typography a visual comparison needs, the
// header/navigation box, and the media state. It is collected by one bounded
// runtime evaluation at capture time — never supplied JavaScript, never an
// interaction — and it stays independent of the raster and the control map.
// Absent sections are explicit in Missing; bounded lists report truncation.
type VisualLayout struct {
	PrimaryHeading    *VisualHeading  `json:"primary_heading,omitempty"`
	Headings          []VisualHeading `json:"headings,omitempty"`
	HeadingsTotal     int             `json:"headings_total"`
	HeadingsTruncated bool            `json:"headings_truncated,omitempty"`
	HeaderNav         *VisualHeader   `json:"header_nav,omitempty"`
	Media             *VisualMedia    `json:"media,omitempty"`
	Missing           []string        `json:"missing,omitempty"`
	Truncated         bool            `json:"truncated,omitempty"`
}

// VisualHeading is one visible heading landmark in page coordinates, with the
// computed typography the pixels were produced from.
type VisualHeading struct {
	Text     string      `json:"text"`
	Level    int         `json:"level"`
	Rect     *VisualRect `json:"rect,omitempty"`
	Font     *VisualFont `json:"font,omitempty"`
	TextCut  bool        `json:"text_truncated,omitempty"`
	Occluded bool        `json:"occluded,omitempty"`
}

// VisualFont is the computed typography of one element.
type VisualFont struct {
	Family     string `json:"family,omitempty"`
	Size       string `json:"size,omitempty"`
	Weight     string `json:"weight,omitempty"`
	LineHeight string `json:"line_height,omitempty"`
}

// VisualHeader describes the header or navigation region of the frame.
type VisualHeader struct {
	Rect     *VisualRect `json:"rect,omitempty"`
	Position string      `json:"position,omitempty"`
	Visible  bool        `json:"visible"`
}

// VisualMedia describes the visible media element, or states explicitly why
// there is none. Occluded reports a hit-test at the box center, which is how a
// fixed consent panel over the hero becomes visible in the receipt.
type VisualMedia struct {
	State      string      `json:"state"`
	Tag        string      `json:"tag,omitempty"`
	Rect       *VisualRect `json:"rect,omitempty"`
	ReadyState string      `json:"ready_state,omitempty"`
	Playback   string      `json:"playback,omitempty"`
	Muted      bool        `json:"muted,omitempty"`
	Occluded   bool        `json:"occluded,omitempty"`
}

// collectVisualLayout samples the rendered frame with one awaited evaluation.
// Everything is read from the DOM and computed style: the sampler never
// navigates, never fetches, and never mutates the page beyond nothing at all.
func collectVisualLayout(ctx context.Context, cdp *cdpClient, sessionID string) (*VisualLayout, error) {
	sampleCtx, cancel := context.WithTimeout(ctx, layoutSampleBudget)
	defer cancel()
	value, err := evaluateJSONText(sampleCtx, cdp, sessionID, layoutSampleExpression())
	if err != nil {
		return nil, fmt.Errorf("sample visual layout: %w", err)
	}
	var raw struct {
		PrimaryHeading    *VisualHeading  `json:"primary_heading"`
		Headings          []VisualHeading `json:"headings"`
		HeadingsTotal     int             `json:"headings_total"`
		HeadingsTruncated bool            `json:"headings_truncated"`
		HeaderNav         *VisualHeader   `json:"header_nav"`
		Media             *VisualMedia    `json:"media"`
		Missing           []string        `json:"missing"`
		Truncated         bool            `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(value), &raw); err != nil {
		return nil, fmt.Errorf("parse visual layout: %w", err)
	}
	layout := &VisualLayout{
		PrimaryHeading:    raw.PrimaryHeading,
		Headings:          raw.Headings,
		HeadingsTotal:     raw.HeadingsTotal,
		HeadingsTruncated: raw.HeadingsTruncated,
		HeaderNav:         raw.HeaderNav,
		Media:             raw.Media,
		Missing:           raw.Missing,
		Truncated:         raw.Truncated,
	}
	return layout, nil
}

// layoutSampleExpression builds the bounded collector. Visible means a
// non-empty box with a visible computed style; occluded is a hit-test at the
// box center, omitted when the center is outside the viewport. Primary is the
// first visible h1, else the first visible heading; a duplicated responsive
// section that is display:none contributes nothing, so the list is what the
// frame shows rather than what the source contains.
func layoutSampleExpression() string {
	return fmt.Sprintf(`(() => {
	const headingLimit = %d;
	const textLimit = %d;
	const box = r => r.width > 0 && r.height > 0;
	const visible = el => {
		const r = el.getBoundingClientRect();
		if (!box(r)) return null;
		const cs = getComputedStyle(el);
		if (cs.display === 'none' || cs.visibility === 'hidden' || cs.visibility === 'collapse') return null;
		if (parseFloat(cs.opacity || '1') <= 0) return null;
		return r;
	};
	const rectOf = r => ({x: r.left + window.scrollX, y: r.top + window.scrollY, width: r.width, height: r.height});
	const occludedOf = (el, r) => {
		const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
		if (cx < 0 || cy < 0 || cx > window.innerWidth || cy > window.innerHeight) return undefined;
		const hit = document.elementFromPoint(cx, cy);
		return !(hit && (hit === el || el.contains(hit)));
	};
	const textOf = el => {
		const full = (el.textContent || '').replace(/\s+/g, ' ').trim();
		return {text: full.slice(0, textLimit), cut: full.length > textLimit};
	};
	const fontOf = el => {
		const cs = getComputedStyle(el);
		return {family: cs.fontFamily, size: cs.fontSize, weight: cs.fontWeight, line_height: cs.lineHeight};
	};
	const headingOf = el => {
		const r = visible(el);
		if (!r) return null;
		const t = textOf(el);
		const level = parseInt((el.getAttribute('aria-level') || el.tagName.substring(1) || '0'), 10) || 0;
		return {text: t.text, level: level, rect: rectOf(r), font: fontOf(el), text_truncated: t.cut || undefined, occluded: occludedOf(el, r)};
	};
	const headings = Array.from(document.querySelectorAll('h1,h2,h3,h4,h5,h6,[role="heading"]'));
	const visibleHeadings = [];
	let total = 0, cut = false;
	for (const el of headings) {
		const h = headingOf(el);
		if (!h) continue;
		total++;
		if (visibleHeadings.length < headingLimit) visibleHeadings.push(h);
		else cut = true;
	}
	let primary = null;
	for (const el of headings) {
		if (el.tagName !== 'H1' && el.getAttribute('role') !== 'heading') continue;
		const h = headingOf(el);
		if (h) { primary = h; break; }
	}
	if (!primary && visibleHeadings.length > 0) primary = visibleHeadings[0];
	let header = null;
	for (const el of document.querySelectorAll('header, nav, [role="navigation"], [role="banner"]')) {
		const r = visible(el);
		if (!r) continue;
		header = {rect: rectOf(r), position: getComputedStyle(el).position, visible: true};
		break;
	}
	let media = null;
	const mediaEls = Array.from(document.querySelectorAll('video, audio'));
	for (const el of mediaEls) {
		const r = visible(el);
		if (!r) continue;
		const states = ['nothing', 'metadata', 'current', 'future', 'enough'];
		const playback = el.ended ? 'ended' : (el.paused ? 'paused' : 'playing');
		media = {
			state: 'visible', tag: el.tagName.toLowerCase(), rect: rectOf(r),
			ready_state: states[el.readyState] || String(el.readyState),
			playback: playback, muted: el.muted, occluded: occludedOf(el, r)
		};
		break;
	}
	if (!media) media = {state: mediaEls.length > 0 ? 'hidden' : 'absent'};
	const missing = [];
	if (!primary) missing.push('primary_heading');
	if (total === 0) missing.push('headings');
	if (!header) missing.push('header_nav');
	if (media.state === 'absent') missing.push('media');
	return JSON.stringify({
		primary_heading: primary, headings: visibleHeadings, headings_total: total,
		headings_truncated: cut || undefined, header_nav: header, media: media,
		missing: missing.length ? missing : undefined,
		truncated: cut || undefined
	});
})()`, layoutHeadingLimit, layoutTextLimit)
}
