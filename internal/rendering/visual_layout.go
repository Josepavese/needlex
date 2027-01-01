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
	layoutHeadingLimit   = 12
	layoutTextLimit      = 120
	layoutURLLimit       = 512
	defaultLayoutSamples = 24
	layoutSampleBudget   = 5 * time.Second
)

// VisualLayout is the optional layout projection of the captured frame: the
// heading geometry and computed typography a visual comparison needs, the
// header/navigation box, the media state, the rendered section outline and the
// selected image/media URLs. It is collected by one bounded runtime evaluation
// at capture time — never supplied JavaScript, never an interaction — and it
// stays independent of the raster and the control map. Absent sections are
// explicit in Missing; bounded lists report truncation and their effective
// limits.
type VisualLayout struct {
	PrimaryHeading       *VisualHeading      `json:"primary_heading,omitempty"`
	Headings             []VisualHeading     `json:"headings,omitempty"`
	HeadingsTotal        int                 `json:"headings_total"`
	HeadingsTruncated    bool                `json:"headings_truncated,omitempty"`
	HeaderNav            *VisualHeader       `json:"header_nav,omitempty"`
	Media                *VisualMedia        `json:"media,omitempty"`
	MediaItems           []VisualMedia       `json:"media_items,omitempty"`
	MediaTotal           int                 `json:"media_total"`
	MediaTruncated       bool                `json:"media_truncated,omitempty"`
	Sections             []VisualSection     `json:"sections,omitempty"`
	SectionsTotal        int                 `json:"sections_total"`
	SectionsTruncated    bool                `json:"sections_truncated,omitempty"`
	Assets               []VisualAsset       `json:"assets,omitempty"`
	AssetsTotal          int                 `json:"assets_total"`
	AssetPlacementsTotal int                 `json:"asset_placements_total"`
	AssetsTruncated      bool                `json:"assets_truncated,omitempty"`
	Limits               *VisualLayoutLimits `json:"limits,omitempty"`
	Missing              []string            `json:"missing,omitempty"`
	Truncated            bool                `json:"truncated,omitempty"`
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
	State          string           `json:"state"`
	Tag            string           `json:"tag,omitempty"`
	Rect           *VisualRect      `json:"rect,omitempty"`
	ReadyState     string           `json:"ready_state,omitempty"`
	Playback       string           `json:"playback,omitempty"`
	Muted          bool             `json:"muted,omitempty"`
	Occluded       bool             `json:"occluded,omitempty"`
	Intrinsic      *VisualIntrinsic `json:"intrinsic,omitempty"`
	ObjectFit      string           `json:"object_fit,omitempty"`
	ObjectPosition string           `json:"object_position,omitempty"`
	// Clipping is clipped/unclipped/unknown; VisibleBounds is present only
	// when the clipping intersection could be measured.
	Clipping      string      `json:"clipping,omitempty"`
	VisibleBounds *VisualRect `json:"visible_bounds,omitempty"`
}

// VisualIntrinsic is the natural media size when metadata exposes it.
type VisualIntrinsic struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// VisualSection is one primary rendered section in document order. The ordinal
// is stable for this frame and the rect carries the vertical bounds a
// responsive comparison needs.
type VisualSection struct {
	Ordinal int         `json:"ordinal"`
	Label   string      `json:"label,omitempty"`
	Rect    *VisualRect `json:"rect,omitempty"`
}

// VisualAsset groups repeated placements of the URL the browser selected at
// this viewport, so a responsive picture/srcset is reported as one asset per
// chosen URL instead of every source candidate.
type VisualAsset struct {
	URL          string                 `json:"url"`
	Kind         string                 `json:"kind"`
	URLTruncated bool                   `json:"url_truncated,omitempty"`
	Placements   []VisualAssetPlacement `json:"placements"`
}

// VisualAssetPlacement is one rendered occurrence of a selected asset. Loaded
// and State distinguish an observed item from one the frame never loaded;
// Visible and Clipped relate the box to the viewport and to clipping rails.
type VisualAssetPlacement struct {
	Rect           *VisualRect `json:"rect,omitempty"`
	Section        string      `json:"section,omitempty"`
	SectionOrdinal int         `json:"section_ordinal,omitempty"`
	Loaded         bool        `json:"loaded"`
	State          string      `json:"state"`
	Visible        bool        `json:"visible"`
	Clipped        bool        `json:"clipped,omitempty"`
}

// VisualLayoutLimits reports the effective sampling bounds behind the lists.
type VisualLayoutLimits struct {
	Headings        int `json:"headings"`
	Text            int `json:"text"`
	Sections        int `json:"sections"`
	Assets          int `json:"assets"`
	AssetPlacements int `json:"asset_placements"`
	Media           int `json:"media"`
}

// collectVisualLayout samples the rendered frame with one awaited evaluation.
// Everything is read from the DOM and computed style: the sampler never
// navigates, never fetches, and never mutates the page beyond nothing at all.
func collectVisualLayout(ctx context.Context, cdp *cdpClient, sessionID string, samples, headingSamples int) (*VisualLayout, error) {
	if samples <= 0 {
		samples = defaultLayoutSamples
	}
	if headingSamples <= 0 {
		headingSamples = layoutHeadingLimit
	}
	sampleCtx, cancel := context.WithTimeout(ctx, layoutSampleBudget)
	defer cancel()
	value, err := evaluateJSONText(sampleCtx, cdp, sessionID, layoutSampleExpression(samples, headingSamples))
	if err != nil {
		return nil, fmt.Errorf("sample visual layout: %w", err)
	}
	var raw struct {
		PrimaryHeading       *VisualHeading  `json:"primary_heading"`
		Headings             []VisualHeading `json:"headings"`
		HeadingsTotal        int             `json:"headings_total"`
		HeadingsTruncated    bool            `json:"headings_truncated"`
		HeaderNav            *VisualHeader   `json:"header_nav"`
		Media                *VisualMedia    `json:"media"`
		MediaItems           []VisualMedia   `json:"media_items"`
		MediaTotal           int             `json:"media_total"`
		MediaTruncated       bool            `json:"media_truncated"`
		Sections             []VisualSection `json:"sections"`
		SectionsTotal        int             `json:"sections_total"`
		SectionsTruncated    bool            `json:"sections_truncated"`
		Assets               []VisualAsset   `json:"assets"`
		AssetsTotal          int             `json:"assets_total"`
		AssetPlacementsTotal int             `json:"asset_placements_total"`
		AssetsTruncated      bool            `json:"assets_truncated"`
		Missing              []string        `json:"missing"`
		Truncated            bool            `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(value), &raw); err != nil {
		return nil, fmt.Errorf("parse visual layout: %w", err)
	}
	return &VisualLayout{
		PrimaryHeading:       raw.PrimaryHeading,
		Headings:             raw.Headings,
		HeadingsTotal:        raw.HeadingsTotal,
		HeadingsTruncated:    raw.HeadingsTruncated,
		HeaderNav:            raw.HeaderNav,
		Media:                raw.Media,
		MediaItems:           raw.MediaItems,
		MediaTotal:           raw.MediaTotal,
		MediaTruncated:       raw.MediaTruncated,
		Sections:             raw.Sections,
		SectionsTotal:        raw.SectionsTotal,
		SectionsTruncated:    raw.SectionsTruncated,
		Assets:               raw.Assets,
		AssetsTotal:          raw.AssetsTotal,
		AssetPlacementsTotal: raw.AssetPlacementsTotal,
		AssetsTruncated:      raw.AssetsTruncated,
		Limits: &VisualLayoutLimits{
			Headings: headingSamples, Text: layoutTextLimit,
			Sections: samples, Assets: samples, AssetPlacements: samples, Media: samples,
		},
		Missing:   raw.Missing,
		Truncated: raw.Truncated || raw.SectionsTruncated || raw.AssetsTruncated,
	}, nil
}
