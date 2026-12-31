package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josepavese/needlex/internal/config"
	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/rendering"
)

func TestVisualOptionCrossesBothPublicTransports(t *testing.T) {
	cases := []struct {
		name           string
		cli            []string
		mcp            map[string]any
		mode           rendering.VisualMode
		selector       string
		rect           *rendering.VisualRect
		tiles          bool
		ready          string
		readyTimeoutMS int64
		viewportWidth  int
		viewportHeight int
		layout         bool
		layoutHeadings int
	}{
		{
			name:  "full page",
			cli:   []string{"--visual", "full"},
			mcp:   map[string]any{"visual": "full"},
			mode:  rendering.VisualFull,
			tiles: true,
		},
		{
			name:  "viewport",
			cli:   []string{"--visual", "viewport"},
			mcp:   map[string]any{"visual": "viewport"},
			mode:  rendering.VisualViewport,
			tiles: false,
		},
		{
			name:     "selector region",
			cli:      []string{"--visual-selector", "#pricing"},
			mcp:      map[string]any{"visual_selector": "#pricing"},
			mode:     rendering.VisualRegion,
			selector: "#pricing",
			tiles:    true,
		},
		{
			name:  "rectangle region",
			cli:   []string{"--visual-region", "10,20,300,400"},
			mcp:   map[string]any{"visual_region": "10,20,300,400"},
			mode:  rendering.VisualRegion,
			rect:  &rendering.VisualRect{X: 10, Y: 20, Width: 300, Height: 400},
			tiles: true,
		},
		{
			name:           "paint readiness gate",
			cli:            []string{"--visual", "viewport", "--visual-ready", "#hero-content", "--visual-ready-timeout", "1500"},
			mcp:            map[string]any{"visual": "viewport", "visual_ready": "#hero-content", "visual_ready_timeout_ms": 1500},
			mode:           rendering.VisualViewport,
			tiles:          false,
			ready:          "#hero-content",
			readyTimeoutMS: 1500,
		},
		{
			name:           "pinned responsive viewport",
			cli:            []string{"--visual", "viewport", "--viewport-width", "390", "--viewport-height", "844"},
			mcp:            map[string]any{"visual": "viewport", "viewport_width": 390, "viewport_height": 844},
			mode:           rendering.VisualViewport,
			tiles:          false,
			viewportWidth:  390,
			viewportHeight: 844,
		},
		{
			name:   "layout projection",
			cli:    []string{"--visual", "viewport", "--visual-layout"},
			mcp:    map[string]any{"visual": "viewport", "visual_layout": true},
			mode:   rendering.VisualViewport,
			tiles:  false,
			layout: true,
		},
		{
			name:           "layout heading limit",
			cli:            []string{"--visual", "viewport", "--visual-layout", "--visual-layout-headings", "24"},
			mcp:            map[string]any{"visual": "viewport", "visual_layout": true, "visual_layout_headings": 24},
			mode:           rendering.VisualViewport,
			tiles:          false,
			layout:         true,
			layoutHeadings: 24,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			var seen coreservice.ReadRequest
			runner := Runner{
				storeRoot:  root,
				loadConfig: func(string) (config.Config, error) { return config.Defaults(), nil },
				read: func(_ context.Context, _ config.Config, req coreservice.ReadRequest) (coreservice.ReadResponse, error) {
					seen = req
					return fakeResponse(), nil
				},
			}
			args := append([]string{"https://example.com", "--json"}, testCase.cli...)
			var out, errOut bytes.Buffer
			if code := runner.runRead(args, &out, &errOut); code != 0 {
				t.Fatalf("CLI read failed: %s", errOut.String())
			}
			if seen.Visual.Mode != testCase.mode || seen.Visual.Selector != testCase.selector || seen.Visual.Tiles != testCase.tiles {
				t.Fatalf("CLI visual = %+v, want mode %q selector %q tiles %t", seen.Visual, testCase.mode, testCase.selector, testCase.tiles)
			}
			if testCase.rect != nil && (seen.Visual.Rect == nil || *seen.Visual.Rect != *testCase.rect) {
				t.Fatalf("CLI visual rect = %+v, want %+v", seen.Visual.Rect, testCase.rect)
			}
			if seen.Visual.ReadyCondition != testCase.ready {
				t.Fatalf("CLI visual ready = %q, want %q", seen.Visual.ReadyCondition, testCase.ready)
			}
			if seen.Visual.ReadyTimeout.Milliseconds() != testCase.readyTimeoutMS {
				t.Fatalf("CLI visual ready timeout = %v, want %dms", seen.Visual.ReadyTimeout, testCase.readyTimeoutMS)
			}
			if seen.Visual.ViewportWidth != testCase.viewportWidth || seen.Visual.ViewportHeight != testCase.viewportHeight {
				t.Fatalf("CLI visual viewport = %dx%d, want %dx%d", seen.Visual.ViewportWidth, seen.Visual.ViewportHeight, testCase.viewportWidth, testCase.viewportHeight)
			}
			if seen.Visual.Layout != testCase.layout {
				t.Fatalf("CLI visual layout = %t, want %t", seen.Visual.Layout, testCase.layout)
			}
			if seen.Visual.LayoutHeadings != testCase.layoutHeadings {
				t.Fatalf("CLI visual layout headings = %d, want %d", seen.Visual.LayoutHeadings, testCase.layoutHeadings)
			}
			if !strings.HasPrefix(seen.Visual.Dir, filepath.Join(root, "visual")) {
				t.Fatalf("CLI visual dir = %q, want a directory under the state root", seen.Visual.Dir)
			}

			seen = coreservice.ReadRequest{}
			params := map[string]any{"url": "https://example.com"}
			for key, value := range testCase.mcp {
				params[key] = value
			}
			if _, err := runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: params}); err != nil {
				t.Fatalf("MCP read failed: %v", err)
			}
			if seen.Visual.Mode != testCase.mode || seen.Visual.Selector != testCase.selector || seen.Visual.Tiles != testCase.tiles {
				t.Fatalf("MCP visual = %+v, want mode %q selector %q tiles %t", seen.Visual, testCase.mode, testCase.selector, testCase.tiles)
			}
			if seen.Visual.ReadyCondition != testCase.ready || seen.Visual.ReadyTimeout.Milliseconds() != testCase.readyTimeoutMS {
				t.Fatalf("MCP visual readiness = %q/%v, want %q/%dms", seen.Visual.ReadyCondition, seen.Visual.ReadyTimeout, testCase.ready, testCase.readyTimeoutMS)
			}
			if seen.Visual.ViewportWidth != testCase.viewportWidth || seen.Visual.ViewportHeight != testCase.viewportHeight {
				t.Fatalf("MCP visual viewport = %dx%d, want %dx%d", seen.Visual.ViewportWidth, seen.Visual.ViewportHeight, testCase.viewportWidth, testCase.viewportHeight)
			}
			if seen.Visual.Layout != testCase.layout {
				t.Fatalf("MCP visual layout = %t, want %t", seen.Visual.Layout, testCase.layout)
			}
			if seen.Visual.LayoutHeadings != testCase.layoutHeadings {
				t.Fatalf("MCP visual layout headings = %d, want %d", seen.Visual.LayoutHeadings, testCase.layoutHeadings)
			}
		})
	}
}

func TestVisualOptionRejectsAmbiguousCaptureScope(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"region without geometry", []string{"--visual", "region"}, "visual=region requires"},
		{"selector and rectangle", []string{"--visual-region", "0,0,10,10", "--visual-selector", "#main"}, "not both"},
		{"geometry with wrong mode", []string{"--visual", "full", "--visual-selector", "#main"}, "imply visual=region"},
		{"unknown mode", []string{"--visual", "screenshot"}, "visual mode must be one of"},
		{"bad geometry", []string{"--visual-region", "0,0,zero,10"}, "not a number"},
		{"empty geometry", []string{"--visual-region", "0,0,0,10"}, "must be positive"},
		{"render off", []string{"--visual", "full", "--render", "off"}, "render=off has no browser surface"},
		{"ready without capture", []string{"--visual-ready", "#hero"}, "visual_ready requires visual="},
		{"timeout without condition", []string{"--visual", "full", "--visual-ready-timeout", "2000"}, "visual_ready_timeout_ms requires visual_ready"},
		{"negative timeout", []string{"--visual", "full", "--visual-ready", "#hero", "--visual-ready-timeout", "-5"}, "must be positive"},
		{"viewport without capture", []string{"--viewport-width", "390", "--viewport-height", "844"}, "viewport_width and viewport_height require visual="},
		{"half viewport", []string{"--visual", "viewport", "--viewport-width", "390"}, "must be set together"},
		{"viewport out of bounds", []string{"--visual", "viewport", "--viewport-width", "5000", "--viewport-height", "900"}, "between 1 and 4096"},
		{"layout without capture", []string{"--visual-layout"}, "visual_layout requires visual="},
		{"layout limit without layout", []string{"--visual", "viewport", "--visual-layout-limit", "2"}, "visual_layout_limit requires visual_layout=true"},
		{"layout limit out of range", []string{"--visual", "viewport", "--visual-layout", "--visual-layout-limit", "500"}, "between 1 and"},
		{"layout headings without layout", []string{"--visual", "viewport", "--visual-layout-headings", "24"}, "visual_layout_headings requires visual_layout=true"},
		{"layout headings out of range", []string{"--visual", "viewport", "--visual-layout", "--visual-layout-headings", "600"}, "between 1 and"},
		{"output dir without capture", []string{"--visual-output-dir", "out"}, "visual_output_dir requires visual="},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			runner := Runner{
				storeRoot:  t.TempDir(),
				loadConfig: func(string) (config.Config, error) { return config.Defaults(), nil },
				read: func(_ context.Context, _ config.Config, _ coreservice.ReadRequest) (coreservice.ReadResponse, error) {
					t.Fatal("an invalid visual request reached the read service")
					return coreservice.ReadResponse{}, nil
				},
			}
			args := append([]string{"https://example.com", "--json"}, testCase.args...)
			var out, errOut bytes.Buffer
			if code := runner.runRead(args, &out, &errOut); code != 2 {
				t.Fatalf("exit code = %d, want 2; stderr=%s", code, errOut.String())
			}
			if !strings.Contains(runtimeLogText(t, errOut.String()), testCase.want) {
				t.Fatalf("diagnostic log for %q is missing %q", errOut.String(), testCase.want)
			}
		})
	}
}

func TestVisualOutputDirAndLayoutLimitCrossBothTransports(t *testing.T) {
	outDir := t.TempDir()
	cases := []struct {
		name string
		cli  []string
		mcp  map[string]any
	}{
		{
			name: "cli",
			cli:  []string{"--visual", "viewport", "--visual-layout", "--visual-layout-limit", "3", "--visual-output-dir", outDir},
			mcp:  map[string]any{"visual": "viewport", "visual_layout": true, "visual_layout_limit": 3, "visual_output_dir": outDir},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			var seen coreservice.ReadRequest
			runner := Runner{
				storeRoot:  root,
				loadConfig: func(string) (config.Config, error) { return config.Defaults(), nil },
				read: func(_ context.Context, _ config.Config, req coreservice.ReadRequest) (coreservice.ReadResponse, error) {
					seen = req
					return fakeResponse(), nil
				},
			}
			var out, errOut bytes.Buffer
			if code := runner.runRead(append([]string{"https://example.com", "--json"}, testCase.cli...), &out, &errOut); code != 0 {
				t.Fatalf("CLI read failed: %s", errOut.String())
			}
			if seen.Visual.LayoutSamples != 3 || !seen.Visual.CallerOwned || seen.Visual.Root == "" || seen.Visual.Root == filepath.Join(root, "visual") {
				t.Fatalf("CLI visual output = %+v, want caller-owned root with layout limit", seen.Visual)
			}
			if !strings.HasPrefix(seen.Visual.Dir, seen.Visual.Root+string(filepath.Separator)) {
				t.Fatalf("CLI capture dir %q is outside caller root %q", seen.Visual.Dir, seen.Visual.Root)
			}
			seen = coreservice.ReadRequest{}
			params := map[string]any{"url": "https://example.com"}
			for key, value := range testCase.mcp {
				params[key] = value
			}
			if _, err := runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: params}); err != nil {
				t.Fatalf("MCP read failed: %v", err)
			}
			if seen.Visual.LayoutSamples != 3 || !seen.Visual.CallerOwned || seen.Visual.Root == "" {
				t.Fatalf("MCP visual output = %+v, want caller-owned root with layout limit", seen.Visual)
			}
		})
	}
}

func TestMCPVisualRejectsAmbiguousScope(t *testing.T) {
	runner := Runner{
		storeRoot:  t.TempDir(),
		loadConfig: func(string) (config.Config, error) { return config.Defaults(), nil },
		read: func(_ context.Context, _ config.Config, _ coreservice.ReadRequest) (coreservice.ReadResponse, error) {
			t.Fatal("an invalid visual request reached the read service")
			return coreservice.ReadResponse{}, nil
		},
	}
	_, err := runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: map[string]any{"url": "https://example.com", "visual": "region"}})
	if err == nil || !strings.Contains(err.Error(), "visual=region requires") {
		t.Fatalf("MCP error = %v, want the region guidance", err)
	}
	_, err = runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: map[string]any{"url": "https://example.com", "visual": "full", "visual_selector": "#main"}})
	if err == nil || !strings.Contains(err.Error(), "imply visual=region") {
		t.Fatalf("MCP error = %v, want the mode conflict guidance", err)
	}
	_, err = runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: map[string]any{"url": "https://example.com", "visual_ready": "#hero"}})
	if err == nil || !strings.Contains(err.Error(), "visual_ready requires visual=") {
		t.Fatalf("MCP error = %v, want the readiness guidance", err)
	}
	_, err = runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: map[string]any{"url": "https://example.com", "visual": "full", "visual_ready_timeout_ms": 2000}})
	if err == nil || !strings.Contains(err.Error(), "requires visual_ready") {
		t.Fatalf("MCP error = %v, want the readiness timeout guidance", err)
	}
	_, err = runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: map[string]any{"url": "https://example.com", "viewport_width": 390, "viewport_height": 844}})
	if err == nil || !strings.Contains(err.Error(), "require visual=") {
		t.Fatalf("MCP error = %v, want the viewport guidance", err)
	}
	_, err = runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: map[string]any{"url": "https://example.com", "visual": "viewport", "viewport_width": 390}})
	if err == nil || !strings.Contains(err.Error(), "must be set together") {
		t.Fatalf("MCP error = %v, want the paired-viewport guidance", err)
	}
}

// runtimeLogText returns the diagnostic log the CLI pointed the operator at.
func runtimeLogText(t *testing.T, stderr string) string {
	t.Helper()
	index := strings.Index(stderr, "log=")
	if index < 0 {
		t.Fatalf("stderr carries no diagnostic log pointer: %q", stderr)
	}
	path := strings.TrimSpace(strings.SplitN(stderr[index+len("log="):], "\n", 2)[0])
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read diagnostic log %q: %v", path, err)
	}
	return string(raw)
}

func TestCompactReadCarriesVisualManifest(t *testing.T) {
	response := fakeResponse()
	response.Visual = &rendering.VisualCapture{
		Mode:     "full",
		Capture:  "beyond_viewport",
		Path:     "/state/visual/full.png",
		Format:   "png",
		Bytes:    4096,
		Width:    1440,
		Height:   18000,
		Complete: true,
		Tiles:    []rendering.VisualTile{{Path: "/state/visual/tile-001.png", Y: 0, Height: 1600}},
	}
	raw, err := json.Marshal(compactReadResponse(response))
	if err != nil {
		t.Fatalf("marshal compact packet: %v", err)
	}
	var packet struct {
		Visual *rendering.VisualCapture `json:"visual_capture"`
	}
	if err := json.Unmarshal(raw, &packet); err != nil {
		t.Fatalf("unmarshal compact packet: %v", err)
	}
	if packet.Visual == nil {
		t.Fatalf("compact packet lost the visual manifest: %s", raw)
	}
	if packet.Visual.Path != response.Visual.Path || packet.Visual.Height != 18000 || len(packet.Visual.Tiles) != 1 {
		t.Fatalf("compact visual = %+v", packet.Visual)
	}
	without, err := json.Marshal(compactReadResponse(fakeResponse()))
	if err != nil {
		t.Fatalf("marshal visual-free packet: %v", err)
	}
	if strings.Contains(string(without), "visual_capture") {
		t.Fatalf("a read without capture advertised one: %s", without)
	}
}

func TestRenderVisualTextStatesCoverageAndDegradation(t *testing.T) {
	var buffer bytes.Buffer
	renderVisualText(&buffer, nil)
	if buffer.Len() != 0 {
		t.Fatalf("nil manifest wrote %q", buffer.String())
	}
	renderVisualText(&buffer, &rendering.VisualCapture{Mode: "full", Width: 1440, Height: 18000, Bytes: 4 * 1024 * 1024, Complete: true, Path: "/state/full.png", Tiles: []rendering.VisualTile{{Path: "/a"}, {Path: "/b"}}})
	line := buffer.String()
	for _, want := range []string{"Visual: full 1440x18000", "complete", "tiles=2", "/state/full.png"} {
		if !strings.Contains(line, want) {
			t.Fatalf("visual line %q missing %q", line, want)
		}
	}
	buffer.Reset()
	renderVisualText(&buffer, &rendering.VisualCapture{Mode: "full", Width: 1440, Height: 5000, CappedBy: "max_pixels", Complete: false, Path: "/state/full.png"})
	if line := buffer.String(); !strings.Contains(line, "capped=max_pixels") {
		t.Fatalf("capped line = %q", line)
	}
	buffer.Reset()
	renderVisualText(&buffer, &rendering.VisualCapture{Mode: "region", Error: "visual selector matched no element"})
	if line := buffer.String(); !strings.Contains(line, "unavailable (visual selector matched no element)") {
		t.Fatalf("unavailable line = %q", line)
	}
	buffer.Reset()
	renderVisualText(&buffer, &rendering.VisualCapture{Mode: "viewport", Width: 780, Height: 493, Bytes: 2137, Complete: true, Path: "/state/v.png", Readiness: &rendering.VisualReadiness{Condition: "#hero-content", Satisfied: true, Reason: rendering.VisualReadySatisfied, WaitedMS: 2400}})
	if line := buffer.String(); !strings.Contains(line, " ready") || strings.Contains(line, "unready") {
		t.Fatalf("satisfied readiness line = %q", line)
	}
	buffer.Reset()
	renderVisualText(&buffer, &rendering.VisualCapture{Mode: "viewport", Width: 780, Height: 493, Bytes: 2137, Complete: true, Path: "/state/v.png", Degraded: true, DegradeReason: "readiness: deadline_expired", Readiness: &rendering.VisualReadiness{Condition: "#hero-content", Reason: rendering.VisualReadyDeadlineExpired, DeadlineMS: 500, WaitedMS: 502}})
	line = buffer.String()
	if !strings.Contains(line, "unready=deadline_expired") || !strings.Contains(line, "degraded=readiness: deadline_expired") {
		t.Fatalf("expired readiness line = %q", line)
	}
}

func TestParseVisualRegion(t *testing.T) {
	rect, err := parseVisualRegion(" 10, 20 ,300,400 ")
	if err != nil {
		t.Fatalf("parse region: %v", err)
	}
	if rect.X != 10 || rect.Y != 20 || rect.Width != 300 || rect.Height != 400 {
		t.Fatalf("rect = %+v", rect)
	}
	for _, value := range []string{"1,2,3", "a,2,3,4", "1,2,-3,4"} {
		if _, err := parseVisualRegion(value); err == nil {
			t.Fatalf("parseVisualRegion(%q) accepted invalid geometry", value)
		}
	}
}

func TestVisualCaptureDirIsUniquePerCapture(t *testing.T) {
	root := t.TempDir()
	first := visualCaptureDir(root, "https://example.com/docs")
	second := visualCaptureDir(root, "https://example.com/docs")
	if first == second {
		t.Fatalf("two captures of the same URL shared the directory %q", first)
	}
	for _, dir := range []string{first, second} {
		if !strings.HasPrefix(dir, filepath.Join(root, "visual")) {
			t.Fatalf("capture dir %q is outside the state root", dir)
		}
	}
}

func TestVisualAnnotateCrossesBothPublicTransports(t *testing.T) {
	cases := []struct {
		name string
		cli  []string
		mcp  map[string]any
		want string
	}{
		{
			name: "default is resolved from config",
			cli:  []string{"--visual", "viewport"},
			mcp:  map[string]any{"visual": "viewport"},
			want: "",
		},
		{
			name: "explicit elements",
			cli:  []string{"--visual", "viewport", "--visual-annotate", "elements"},
			mcp:  map[string]any{"visual": "viewport", "visual_annotate": "elements"},
			want: rendering.VisualAnnotateElements,
		},
		{
			name: "explicit off",
			cli:  []string{"--visual", "viewport", "--visual-annotate", "off"},
			mcp:  map[string]any{"visual": "viewport", "visual_annotate": "off"},
			want: rendering.VisualAnnotateOff,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			var seen coreservice.ReadRequest
			runner := Runner{
				storeRoot:  root,
				loadConfig: func(string) (config.Config, error) { return config.Defaults(), nil },
				read: func(_ context.Context, _ config.Config, req coreservice.ReadRequest) (coreservice.ReadResponse, error) {
					seen = req
					return fakeResponse(), nil
				},
			}
			args := append([]string{"https://example.com", "--json"}, testCase.cli...)
			var out, errOut bytes.Buffer
			if code := runner.runRead(args, &out, &errOut); code != 0 {
				t.Fatalf("CLI read failed: %s", errOut.String())
			}
			if seen.Visual.Annotate != testCase.want {
				t.Fatalf("CLI annotate = %q, want %q", seen.Visual.Annotate, testCase.want)
			}
			seen = coreservice.ReadRequest{}
			params := map[string]any{"url": "https://example.com"}
			for key, value := range testCase.mcp {
				params[key] = value
			}
			if _, err := runner.callMCPTool(mcpToolCall{Name: "web_read", Arguments: params}); err != nil {
				t.Fatalf("MCP read failed: %v", err)
			}
			if seen.Visual.Annotate != testCase.want {
				t.Fatalf("MCP annotate = %q, want %q", seen.Visual.Annotate, testCase.want)
			}
		})
	}
}

func TestVisualAnnotateRejectsUnknownMode(t *testing.T) {
	runner := Runner{
		storeRoot:  t.TempDir(),
		loadConfig: func(string) (config.Config, error) { return config.Defaults(), nil },
		read: func(_ context.Context, _ config.Config, _ coreservice.ReadRequest) (coreservice.ReadResponse, error) {
			t.Fatal("an invalid annotate mode reached the read service")
			return coreservice.ReadResponse{}, nil
		},
	}
	var out, errOut bytes.Buffer
	if code := runner.runRead([]string{"https://example.com", "--json", "--visual", "viewport", "--visual-annotate", "boxes"}, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(runtimeLogText(t, errOut.String()), "visual annotate must be one of off, elements") {
		t.Fatalf("diagnostic missing annotate contract: %s", errOut.String())
	}
}

func TestRenderInteractiveTextStatesLegendAndCounts(t *testing.T) {
	var buffer bytes.Buffer
	renderVisualText(&buffer, &rendering.VisualCapture{
		Mode: "viewport", Width: 780, Height: 557, Path: "/state/viewport.png", Complete: true,
		Interactive: &rendering.VisualInteractive{
			Total:     12,
			Annotated: true,
			Counts:    map[string]int{"link": 2, "button": 1, "disabled": 1},
			Legend:    []rendering.VisualLegend{{Kind: "link"}, {Kind: "button"}, {Kind: "input"}, {Kind: "js"}, {Kind: "disabled"}},
			Elements:  []rendering.VisualElement{{Ref: "e1"}, {Ref: "e2"}, {Ref: "e3"}},
			Path:      "/state/interactive.json",
		},
	})
	line := buffer.String()
	for _, want := range []string{"Interactive: 12 visible", "3 boxed", "link=2", "button=1", "disabled=1", "annotated", "/state/interactive.json"} {
		if !strings.Contains(line, want) {
			t.Fatalf("interactive line %q missing %q", line, want)
		}
	}
	if strings.Contains(line, "input=0") || strings.Contains(line, "js=0") {
		t.Fatalf("zero counts must stay silent: %q", line)
	}
	buffer.Reset()
	renderVisualText(&buffer, &rendering.VisualCapture{
		Mode: "full", Interactive: &rendering.VisualInteractive{Error: "interactive map unavailable: cdp closed"},
	})
	if line := buffer.String(); !strings.Contains(line, "Interactive: unavailable (interactive map unavailable: cdp closed)") {
		t.Fatalf("unavailable interactive line = %q", line)
	}
}
