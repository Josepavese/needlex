package transport

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/josepavese/needlex/internal/config"
	"github.com/josepavese/needlex/internal/platform"
	"github.com/josepavese/needlex/internal/rendering"
)

// visualFlags owns the CLI flag surface for capture.
type visualFlags struct {
	mode           string
	region         string
	selector       string
	annotate       string
	tiles          bool
	ready          string
	readyTimeout   int64
	viewportWidth  int
	viewportHeight int
	layout         bool
	layoutSamples  int
	layoutHeadings int
	outputDir      string
}

// visualViewportMax bounds a caller-pinned CSS viewport. It is a layout
// dimension, so the capture pixel budget still applies on top of it.
const visualViewportMax = 4096

func registerVisualFlags(fs *flag.FlagSet) *visualFlags {
	flags := &visualFlags{}
	fs.StringVar(&flags.mode, "visual", "", "capture visual evidence from the same render: viewport, full, or region")
	fs.StringVar(&flags.region, "visual-region", "", "region rectangle x,y,width,height in CSS pixels (implies --visual region)")
	fs.StringVar(&flags.selector, "visual-selector", "", "CSS selector whose box is captured (implies --visual region)")
	fs.StringVar(&flags.annotate, "visual-annotate", "", "annotate the capture with an interactive map: elements or off (default from render.visual.annotate)")
	fs.BoolVar(&flags.tiles, "visual-tiles", true, "split a tall full-page capture into readable tiles")
	fs.StringVar(&flags.ready, "visual-ready", "", "opt-in paint-readiness: capture only after this CSS selector matches a painted element; on deadline expiry the capture is returned explicitly unready (requires --visual)")
	fs.Int64Var(&flags.readyTimeout, "visual-ready-timeout", 0, "readiness wait deadline in milliseconds (default render.visual.ready_timeout_ms; the render deadline always caps it)")
	fs.IntVar(&flags.viewportWidth, "viewport-width", 0, "pin the render's CSS viewport width in pixels (1-4096, requires --visual and --viewport-height); applied before layout so responsive breakpoints are exercised")
	fs.IntVar(&flags.viewportHeight, "viewport-height", 0, "pin the render's CSS viewport height in pixels (1-4096, requires --visual and --viewport-width)")
	fs.BoolVar(&flags.layout, "visual-layout", false, "add the bounded layout projection to the receipt: visible heading geometry and computed font, header/nav box, media state (requires --visual)")
	fs.IntVar(&flags.layoutSamples, "visual-layout-limit", 0, "bound each layout projection list (sections, distinct selected assets and placements per asset); defaults to render.visual.max_layout_samples")
	fs.IntVar(&flags.layoutHeadings, "visual-layout-headings", 0, "bound the layout projection heading list (1-500); defaults to render.visual.max_layout_headings (12). Raise it to cover headings below the first 12")
	fs.StringVar(&flags.outputDir, "visual-output-dir", "", "caller-owned directory for visual artifacts instead of the persistent state tree; report output.caller_owned and output.persistent_copies")
	return flags
}

func (f *visualFlags) options(renderMode string) visualOptions {
	return visualOptions{Mode: f.mode, Region: f.region, Selector: f.selector, Annotate: f.annotate, Render: renderMode, Tiles: &f.tiles, Ready: f.ready, ReadyTimeoutMS: f.readyTimeout, ViewportWidth: f.viewportWidth, ViewportHeight: f.viewportHeight, Layout: f.layout, LayoutSamples: f.layoutSamples, LayoutHeadings: f.layoutHeadings, OutputDir: f.outputDir}
}

// visualOptions is the raw caller input shared by the CLI and MCP surfaces.
type visualOptions struct {
	Mode           string
	Region         string
	Selector       string
	Annotate       string
	Render         string
	Tiles          *bool
	Ready          string
	ReadyTimeoutMS int64
	ViewportWidth  int
	ViewportHeight int
	Layout         bool
	LayoutSamples  int
	LayoutHeadings int
	OutputDir      string
}

const (
	visualLayoutSamplesMax  = 200
	visualLayoutHeadingsMax = config.MaxVisualLayoutHeadings
)

// visualRequest validates caller input and fixes the artifact destination. One
// owner for this decision keeps `read` and `web_read` on the same contract.
func visualRequest(options visualOptions, cfg config.Config, stateRoot, targetURL string) (rendering.VisualRequest, error) {
	mode, err := rendering.ParseVisualMode(options.Mode)
	if err != nil {
		return rendering.VisualRequest{}, err
	}
	annotate, err := rendering.ParseVisualAnnotate(options.Annotate)
	if err != nil {
		return rendering.VisualRequest{}, err
	}
	selector := strings.TrimSpace(options.Selector)
	region := strings.TrimSpace(options.Region)
	if selector != "" && region != "" {
		return rendering.VisualRequest{}, fmt.Errorf("visual capture accepts either a region rectangle or a selector, not both")
	}
	if mode == rendering.VisualOff && (selector != "" || region != "") {
		mode = rendering.VisualRegion
	}
	if mode == rendering.VisualRegion && selector == "" && region == "" {
		return rendering.VisualRequest{}, fmt.Errorf("visual=region requires visual_region=x,y,width,height or visual_selector=css-selector")
	}
	if mode != rendering.VisualRegion && (selector != "" || region != "") {
		return rendering.VisualRequest{}, fmt.Errorf("visual_region and visual_selector imply visual=region")
	}
	ready := strings.TrimSpace(options.Ready)
	if ready != "" && mode == rendering.VisualOff {
		return rendering.VisualRequest{}, fmt.Errorf("visual_ready requires visual=viewport, full, or region; the readiness condition gates a capture")
	}
	if ready == "" && options.ReadyTimeoutMS != 0 {
		return rendering.VisualRequest{}, fmt.Errorf("visual_ready_timeout_ms requires visual_ready")
	}
	if options.ReadyTimeoutMS < 0 {
		return rendering.VisualRequest{}, fmt.Errorf("visual_ready_timeout_ms must be positive")
	}
	viewportWidth := options.ViewportWidth
	viewportHeight := options.ViewportHeight
	if (viewportWidth == 0) != (viewportHeight == 0) {
		return rendering.VisualRequest{}, fmt.Errorf("viewport_width and viewport_height must be set together")
	}
	if viewportWidth < 0 || viewportHeight < 0 || viewportWidth > visualViewportMax || viewportHeight > visualViewportMax {
		return rendering.VisualRequest{}, fmt.Errorf("viewport_width and viewport_height must be between 1 and %d CSS pixels", visualViewportMax)
	}
	if viewportWidth > 0 && mode == rendering.VisualOff {
		return rendering.VisualRequest{}, fmt.Errorf("viewport_width and viewport_height require visual=viewport, full, or region; the capture receipt reports the effective viewport")
	}
	if options.Layout && mode == rendering.VisualOff {
		return rendering.VisualRequest{}, fmt.Errorf("visual_layout requires visual=viewport, full, or region; the projection describes one captured frame")
	}
	if options.LayoutSamples != 0 {
		if !options.Layout {
			return rendering.VisualRequest{}, fmt.Errorf("visual_layout_limit requires visual_layout=true")
		}
		if options.LayoutSamples < 1 || options.LayoutSamples > visualLayoutSamplesMax {
			return rendering.VisualRequest{}, fmt.Errorf("visual_layout_limit must be between 1 and %d", visualLayoutSamplesMax)
		}
	}
	if options.LayoutHeadings != 0 {
		if !options.Layout {
			return rendering.VisualRequest{}, fmt.Errorf("visual_layout_headings requires visual_layout=true")
		}
		if options.LayoutHeadings < 1 || options.LayoutHeadings > visualLayoutHeadingsMax {
			return rendering.VisualRequest{}, fmt.Errorf("visual_layout_headings must be between 1 and %d", visualLayoutHeadingsMax)
		}
	}
	if strings.TrimSpace(options.OutputDir) != "" && mode == rendering.VisualOff {
		return rendering.VisualRequest{}, fmt.Errorf("visual_output_dir requires visual=viewport, full, or region")
	}
	if mode == rendering.VisualOff {
		return rendering.VisualRequest{}, nil
	}
	if strings.EqualFold(strings.TrimSpace(options.Render), "off") {
		return rendering.VisualRequest{}, fmt.Errorf("visual capture requires render=auto or render=required; render=off has no browser surface to capture")
	}
	if !cfg.Render.Visual.Enabled {
		return rendering.VisualRequest{}, fmt.Errorf("visual capture is disabled by render.visual.enabled")
	}
	request := rendering.VisualRequest{
		Mode:           mode,
		Selector:       selector,
		Annotate:       annotate,
		Tiles:          mode != rendering.VisualViewport,
		ReadyCondition: ready,
		ViewportWidth:  viewportWidth,
		ViewportHeight: viewportHeight,
		Layout:         options.Layout,
		LayoutSamples:  options.LayoutSamples,
		LayoutHeadings: options.LayoutHeadings,
	}
	if options.ReadyTimeoutMS > 0 {
		request.ReadyTimeout = time.Duration(options.ReadyTimeoutMS) * time.Millisecond
	}
	if options.Tiles != nil {
		request.Tiles = *options.Tiles && mode != rendering.VisualViewport
	}
	if region != "" {
		rect, rectErr := parseVisualRegion(region)
		if rectErr != nil {
			return rendering.VisualRequest{}, rectErr
		}
		request.Rect = &rect
	}
	visualRoot := platform.NewStateLayout(stateRoot).VisualDir
	request.Root = visualRoot
	request.Dir = visualCaptureDir(stateRoot, targetURL)
	if outputDir := strings.TrimSpace(options.OutputDir); outputDir != "" {
		callerRoot, rootErr := platform.PrepareCallerCaptureRoot(outputDir)
		if rootErr != nil {
			return rendering.VisualRequest{}, rootErr
		}
		request.Root = callerRoot
		request.Dir = visualCaptureDirUnder(callerRoot, targetURL)
		request.CallerOwned = true
	}
	return request, nil
}

// parseVisualRegion accepts "x,y,width,height" in CSS pixels.
func parseVisualRegion(value string) (rendering.VisualRect, error) {
	parts := strings.Split(value, ",")
	if len(parts) != 4 {
		return rendering.VisualRect{}, fmt.Errorf("visual_region must be x,y,width,height in CSS pixels")
	}
	numbers := make([]float64, 0, 4)
	for _, part := range parts {
		number, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil {
			return rendering.VisualRect{}, fmt.Errorf("visual_region value %q is not a number", strings.TrimSpace(part))
		}
		numbers = append(numbers, number)
	}
	if numbers[2] <= 0 || numbers[3] <= 0 {
		return rendering.VisualRect{}, fmt.Errorf("visual_region width and height must be positive")
	}
	return rendering.VisualRect{X: numbers[0], Y: numbers[1], Width: numbers[2], Height: numbers[3]}, nil
}

// visualCaptureDir is the owned artifact location for one capture. The date
// directory keeps operator inspection obvious; the stamp keeps captures apart.
func visualCaptureDir(stateRoot, targetURL string) string {
	return visualCaptureDirUnder(platform.NewStateLayout(stateRoot).VisualDir, targetURL)
}

func visualCaptureDirUnder(base, targetURL string) string {
	now := time.Now().UTC()
	stamp := strings.ReplaceAll(now.Format("20060102T150405.000000"), ".", "")
	return filepath.Join(
		base,
		now.Format("20060102"),
		fmt.Sprintf("%s-%s", stamp, visualURLHash(targetURL)),
	)
}

func visualURLHash(targetURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(targetURL)))
	return hex.EncodeToString(sum[:4])
}

// visualDirectoryForMCP exists because MCP handlers receive the same raw
// arguments under snake_case names.
func visualRequestFromMCP(args map[string]any, cfg config.Config, stateRoot, targetURL string) (rendering.VisualRequest, error) {
	options := visualOptions{
		Mode:     stringArg(args, "visual"),
		Region:   stringArg(args, "visual_region"),
		Selector: stringArg(args, "visual_selector"),
		Annotate: stringArg(args, "visual_annotate"),
		Render:   stringArg(args, "render"),
		Ready:    stringArg(args, "visual_ready"),
	}
	if _, ok := args["visual_tiles"]; ok {
		tiles := boolArg(args, "visual_tiles")
		options.Tiles = &tiles
	}
	if readyTimeout, ok := intArg(args, "visual_ready_timeout_ms"); ok {
		options.ReadyTimeoutMS = int64(readyTimeout)
	}
	if viewportWidth, ok := intArg(args, "viewport_width"); ok {
		options.ViewportWidth = viewportWidth
	}
	if viewportHeight, ok := intArg(args, "viewport_height"); ok {
		options.ViewportHeight = viewportHeight
	}
	if _, ok := args["visual_layout"]; ok {
		options.Layout = boolArg(args, "visual_layout")
	}
	if limit, ok := intArg(args, "visual_layout_limit"); ok {
		options.LayoutSamples = limit
	}
	if headings, ok := intArg(args, "visual_layout_headings"); ok {
		options.LayoutHeadings = headings
	}
	options.OutputDir = stringArg(args, "visual_output_dir")
	return visualRequest(options, cfg, stateRoot, targetURL)
}
