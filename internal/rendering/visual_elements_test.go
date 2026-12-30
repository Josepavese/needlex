package rendering

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/josepavese/needlex/internal/platform"
)

func testVisualPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.Set(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatalf("encode fixture png: %v", err)
	}
	return buffer.Bytes()
}

func testInteractiveResult() visualCollectorResult {
	return visualCollectorResult{
		ScrollX:   0,
		ScrollY:   0,
		ViewportW: 800,
		ViewportH: 600,
		Total:     4,
		Elements: []visualCollectorElement{
			{Key: "body>a#second", Kind: visualKindLink, Tag: "a", Name: "Second", Href: "/second", X: 20, Y: 200, Width: 100, Height: 20},
			{Key: "body>button#first", Kind: visualKindButton, Tag: "button", Name: "First", X: 20, Y: 40, Width: 80, Height: 24},
			{Key: "body>div#scripted", Kind: visualKindJS, Tag: "div", Name: "Menu", X: 200, Y: 40, Width: 60, Height: 24, Scripted: true},
			{Key: "body>input#off", Kind: visualKindInput, Tag: "input", Type: "text", Name: "Email", X: 400, Y: 40, Width: 160, Height: 24, Disabled: true},
		},
	}
}

func TestPrepareInteractiveNumbersInReadingOrder(t *testing.T) {
	interactive := prepareInteractive(testInteractiveResult(), nil, 10)
	if len(interactive.Elements) != 4 {
		t.Fatalf("expected 4 elements, got %d", len(interactive.Elements))
	}
	order := []string{"e1", "e2", "e3", "e4"}
	for index, ref := range order {
		if interactive.Elements[index].Ref != ref {
			t.Fatalf("element %d has ref %q, want %q", index, interactive.Elements[index].Ref, ref)
		}
	}
	if got := interactive.Elements[0].Kind; got != visualKindButton {
		t.Fatalf("first element should be the top button, got %q", got)
	}
	if got := interactive.Elements[3].Kind; got != visualKindLink {
		t.Fatalf("last element should be the lower link, got %q", got)
	}
	if interactive.Counts[visualKindLink] != 1 || interactive.Counts[visualKindButton] != 1 || interactive.Counts[visualKindJS] != 1 {
		t.Fatalf("unexpected counts: %#v", interactive.Counts)
	}
	if interactive.Counts[visualKindOff] != 1 || interactive.Counts[visualKindInput] != 0 {
		t.Fatalf("disabled control must be counted as disabled only: %#v", interactive.Counts)
	}
	var disabled VisualElement
	for _, element := range interactive.Elements {
		if element.Disabled {
			disabled = element
		}
	}
	if disabled.Kind != visualKindOff || disabled.Type != "text" {
		t.Fatalf("disabled control must carry kind disabled and its type, got %#v", disabled)
	}
}

func TestPrepareInteractiveDropsElementsOutsideTheCapture(t *testing.T) {
	clip := VisualRect{X: 0, Y: 0, Width: 600, Height: 100}
	interactive := prepareInteractive(testInteractiveResult(), &clip, 10)
	if len(interactive.Elements) != 3 {
		t.Fatalf("expected 3 elements inside the clip, got %d", len(interactive.Elements))
	}
	for _, element := range interactive.Elements {
		if element.Rect.Y >= clip.Height {
			t.Fatalf("element %s sits outside the captured region", element.Ref)
		}
	}
	if interactive.Total != 4 {
		t.Fatalf("total must keep reporting the page-wide count, got %d", interactive.Total)
	}
	if interactive.Origin != (VisualRect{X: 0, Y: 0}) {
		t.Fatalf("origin must follow the clip: %#v", interactive.Origin)
	}
}

func TestPrepareInteractiveUsesScrollAsViewportOrigin(t *testing.T) {
	result := testInteractiveResult()
	result.ScrollX = 120
	result.ScrollY = 300
	result.Elements = []visualCollectorElement{
		{Key: "body>a", Kind: visualKindLink, Tag: "a", X: 130, Y: 310, Width: 50, Height: 20},
	}
	interactive := prepareInteractive(result, nil, 10)
	if len(interactive.Elements) != 1 {
		t.Fatalf("expected the scrolled element to survive, got %d", len(interactive.Elements))
	}
	if interactive.Origin.X != 120 || interactive.Origin.Y != 300 {
		t.Fatalf("origin must be the scroll offset, got %#v", interactive.Origin)
	}
}

func TestPrepareInteractiveReportsTruncation(t *testing.T) {
	interactive := prepareInteractive(testInteractiveResult(), nil, 2)
	if len(interactive.Elements) != 2 || !interactive.Truncated {
		t.Fatalf("expected two boxed elements and truncation, got %d truncated=%v", len(interactive.Elements), interactive.Truncated)
	}
	if interactive.MaxElements != 2 {
		t.Fatalf("max elements must be reported, got %d", interactive.MaxElements)
	}
	if interactive.Captured != 4 || len(interactive.Window) != 4 {
		t.Fatalf("the complete capture must stay available: captured=%d window=%d", interactive.Captured, len(interactive.Window))
	}
	if len(interactive.Window) > 0 && interactive.Window[3].Ref != "e4" {
		t.Fatalf("every captured control keeps its ref, got %q", interactive.Window[3].Ref)
	}
	boxed := 0
	for _, count := range interactive.Counts {
		boxed += count
	}
	if boxed != interactive.Captured {
		t.Fatalf("counts must describe the capture, not the head: %v captured=%d", interactive.Counts, interactive.Captured)
	}
}

func TestInteractiveManifestReportsCollectionTruncation(t *testing.T) {
	result := testInteractiveResult()
	result.Truncated = true
	interactive := prepareInteractive(result, nil, 2)
	dir := t.TempDir()
	store, err := platform.OpenCaptureStore(dir, "")
	if err != nil {
		t.Fatalf("open capture store: %v", err)
	}
	defer store.Close()
	path, err := writeInteractiveManifest(store, interactive)
	if err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest struct {
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if !manifest.Truncated {
		t.Fatal("a collection bound hit must mark the sidecar truncated")
	}
}

func TestInteractiveManifestCarriesTheWholeCapture(t *testing.T) {
	interactive := prepareInteractive(testInteractiveResult(), nil, 2)
	dir := t.TempDir()
	store, err := platform.OpenCaptureStore(dir, "")
	if err != nil {
		t.Fatalf("open capture store: %v", err)
	}
	defer store.Close()
	path, err := writeInteractiveManifest(store, interactive)
	if err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest struct {
		Captured  int             `json:"captured"`
		Truncated bool            `json:"truncated"`
		Elements  []VisualElement `json:"elements"`
		Legend    []VisualLegend  `json:"legend"`
		Counts    map[string]int  `json:"counts"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Captured != 4 || len(manifest.Elements) != 4 || manifest.Truncated {
		t.Fatalf("sidecar = captured %d elements %d truncated %v, want 4/4/false: the packet cap must not mark the sidecar truncated", manifest.Captured, len(manifest.Elements), manifest.Truncated)
	}
	if len(manifest.Legend) != 5 || manifest.Counts["link"] == 0 {
		t.Fatalf("sidecar must carry the color contract: legend %d counts %v", len(manifest.Legend), manifest.Counts)
	}
}

func TestVisualElementKeyIsStableAndShort(t *testing.T) {
	first := visualElementKey("body>div>button")
	second := visualElementKey("body>div>button")
	if first != second {
		t.Fatalf("same path must yield the same key: %q != %q", first, second)
	}
	if len(first) != 8 {
		t.Fatalf("key should be 8 hex characters, got %q", first)
	}
	if visualElementKey("body>div>a") == first {
		t.Fatalf("different paths must yield different keys")
	}
	if visualElementKey("") != "" {
		t.Fatalf("empty path must yield an empty key")
	}
}

func TestParseVisualAnnotate(t *testing.T) {
	for _, value := range []string{"", "off", "elements", " Elements "} {
		if _, err := ParseVisualAnnotate(value); err != nil {
			t.Fatalf("mode %q should parse: %v", value, err)
		}
	}
	if _, err := ParseVisualAnnotate("boxes"); err == nil {
		t.Fatalf("unknown annotate mode must be rejected")
	}
}

func TestAnnotateVisualPNGDrawsBoxesAndLegend(t *testing.T) {
	data := testVisualPNG(t, 320, 160)
	elements := []VisualElement{{
		Ref:  "e1",
		Kind: visualKindButton,
		Rect: VisualRect{X: 10, Y: 20, Width: 100, Height: 30},
	}}
	annotated, bodyHeight, err := annotateVisualPNG(data, elements, VisualRect{}, interactiveLegend(), map[string]int{visualKindButton: 1})
	if err != nil {
		t.Fatalf("annotate: %v", err)
	}
	if bodyHeight != 160 {
		t.Fatalf("body height must stay the page height, got %d", bodyHeight)
	}
	decoded, err := png.Decode(bytes.NewReader(annotated))
	if err != nil {
		t.Fatalf("decode annotated: %v", err)
	}
	bounds := decoded.Bounds()
	if bounds.Dy() <= 160 {
		t.Fatalf("legend band must extend the image, got height %d", bounds.Dy())
	}
	edge := color.RGBAModel.Convert(decoded.At(10, 20)).(color.RGBA)
	if edge != visualKindColor(visualKindButton) {
		t.Fatalf("box border must use the button color, got %#v", edge)
	}
	band := color.RGBAModel.Convert(decoded.At(2, 162)).(color.RGBA)
	if band != (color.RGBA{R: 17, G: 24, B: 39, A: 255}) {
		t.Fatalf("legend band must use the dark background, got %#v", band)
	}
}

func TestAnnotateVisualPNGIgnoresExportOnlyElements(t *testing.T) {
	data := testVisualPNG(t, 80, 60)
	elements := []VisualElement{{
		Ref:  "e1",
		Kind: visualKindLink,
		Rect: VisualRect{X: 400, Y: 400, Width: 10, Height: 10},
	}}
	annotated, bodyHeight, err := annotateVisualPNG(data, elements, VisualRect{}, interactiveLegend(), nil)
	if err != nil {
		t.Fatalf("annotate: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(annotated))
	if err != nil {
		t.Fatalf("decode annotated: %v", err)
	}
	if decoded.Bounds().Dx() != 80 || bodyHeight != 60 {
		t.Fatalf("annotation must not resize the page area: %dx%d", decoded.Bounds().Dx(), bodyHeight)
	}
}

func TestPrepareInteractiveCarriesInputMetadata(t *testing.T) {
	result := testInteractiveResult()
	result.Elements = append(result.Elements, visualCollectorElement{
		Key: "body>input#search", Kind: visualKindInput, Tag: "input", Type: "search",
		Name: "Query", Label: "Search the site", Placeholder: "Type here",
		Required: true, Filled: true, X: 10, Y: 300, Width: 200, Height: 24,
	})
	interactive := prepareInteractive(result, nil, 10)
	var found *VisualElement
	for index := range interactive.Elements {
		if interactive.Elements[index].Type == "search" {
			found = &interactive.Elements[index]
		}
	}
	if found == nil {
		t.Fatal("search input missing from the map")
	}
	if found.Label != "Search the site" || found.Placeholder != "Type here" {
		t.Fatalf("metadata = %+v", found)
	}
	if !found.Required || !found.Filled {
		t.Fatalf("required/filled = %t/%t", found.Required, found.Filled)
	}
}

func TestPrepareInteractiveDowngradesDestinationlessLinks(t *testing.T) {
	result := visualCollectorResult{
		ViewportW: 800, ViewportH: 600,
		Elements: []visualCollectorElement{
			{Key: "body>div#role-link", Kind: visualKindLink, Tag: "div", Role: "link", Name: "Tab", X: 10, Y: 10, Width: 60, Height: 20},
			{Key: "body>a#hash", Kind: visualKindLink, Tag: "a", Href: "#", Name: "Jump", X: 10, Y: 40, Width: 60, Height: 20},
			{Key: "body>a#real", Kind: visualKindLink, Tag: "a", Href: "/docs", Name: "Docs", X: 10, Y: 70, Width: 60, Height: 20},
		},
	}
	interactive := prepareInteractive(result, nil, 10)
	kinds := map[string]string{}
	for _, element := range interactive.Elements {
		kinds[element.Name] = element.Kind
	}
	if kinds["Tab"] != visualKindJS || kinds["Jump"] != visualKindJS {
		t.Fatalf("destinationless links stayed links: %+v", kinds)
	}
	if kinds["Docs"] != visualKindLink {
		t.Fatalf("real link kind = %q", kinds["Docs"])
	}
}

func TestInputTypeChipsRenderSupportedLetters(t *testing.T) {
	for _, inputType := range []string{"text", "password", "search", "select"} {
		t.Run(inputType, func(t *testing.T) {
			box := image.Rect(0, 0, 240, 40)
			actual := image.NewRGBA(box)
			expected := image.NewRGBA(box)
			ink := color.RGBA{R: 224, G: 147, B: 11, A: 255}
			drawInputTypeChip(actual, box, inputType, true, ink)
			drawInputTypeChip(expected, box, strings.ToUpper(inputType), true, ink)
			if !bytes.Equal(actual.Pix, expected.Pix) {
				t.Fatal("lowercase HTML input type rendered with missing glyphs")
			}
		})
	}
}

func TestVisualRequiredMarkerIsDistinctFromUnknownGlyph(t *testing.T) {
	required := image.NewRGBA(image.Rect(0, 0, 5, 7))
	unknown := image.NewRGBA(required.Bounds())
	ink := color.RGBA{A: 255}
	drawVisualText(required, 0, 0, "*", ink, 1)
	drawVisualText(unknown, 0, 0, "?", ink, 1)
	if bytes.Equal(required.Pix, unknown.Pix) {
		t.Fatal("required input marker rendered as an unknown glyph")
	}
}
