package rendering

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strconv"
	"strings"
)

const (
	visualBoxMinSide  = 14
	visualBadgeScale  = 2
	visualLegendScale = 2
)

// annotateVisualPNG draws the actionable map on the captured pixels: one box
// per control in its kind color, its ref, and a legend band that names every
// color. The page area keeps its size; the legend is appended below it and
// returned separately so coverage math stays honest.
func annotateVisualPNG(data []byte, elements []VisualElement, origin VisualRect, legend []VisualLegend, counts map[string]int) ([]byte, int, error) {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	bounds := decoded.Bounds()
	body := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(body, body.Bounds(), decoded, bounds.Min, draw.Src)
	for _, element := range elements {
		drawVisualElement(body, element, origin)
	}
	band := drawVisualLegend(body.Bounds().Dx(), legend, counts)
	total := image.NewRGBA(image.Rect(0, 0, body.Bounds().Dx(), body.Bounds().Dy()+band.Bounds().Dy()))
	draw.Draw(total, body.Bounds(), body, image.Point{}, draw.Src)
	draw.Draw(total, band.Bounds().Add(image.Pt(0, body.Bounds().Dy())), band, image.Point{}, draw.Src)
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, total); err != nil {
		return nil, 0, fmt.Errorf("encode annotated capture: %w", err)
	}
	return buffer.Bytes(), body.Bounds().Dy(), nil
}

func drawVisualElement(target *image.RGBA, element VisualElement, origin VisualRect) {
	left := element.Rect.X - origin.X
	top := element.Rect.Y - origin.Y
	box := image.Rect(
		int(math.Round(left)),
		int(math.Round(top)),
		int(math.Round(left+element.Rect.Width)),
		int(math.Round(top+element.Rect.Height)),
	).Intersect(target.Bounds())
	if box.Empty() {
		return
	}
	ink := visualKindColor(element.Kind)
	if element.Disabled {
		ink = visualKindColor(visualKindOff)
	}
	thickness := 1
	if box.Dx() >= visualBoxMinSide && box.Dy() >= visualBoxMinSide {
		thickness = 2
	}
	if element.Kind == visualKindInput {
		// Inputs are the fields an agent can fill: tint the area so they stand
		// out from buttons, and darken it when the field already holds a value.
		tintVisualRect(target, box, inputTint(element.Filled))
	}
	strokeVisualRect(target, box, ink, thickness)
	drawVisualBadge(target, box, strings.TrimPrefix(element.Ref, "e"), ink)
	if element.Kind == visualKindInput && element.Type != "" && box.Dx() >= 48 {
		drawInputTypeChip(target, box, element.Type, element.Required, ink)
	}
}

// inputTint keeps filled fields visibly different without hiding the page text
// underneath: the image is still evidence of what was painted.
func inputTint(filled bool) color.RGBA {
	alpha := uint8(26)
	if filled {
		alpha = 58
	}
	return color.RGBA{R: 224, G: 147, B: 11, A: alpha}
}

func tintVisualRect(target *image.RGBA, box image.Rectangle, tint color.RGBA) {
	box = box.Intersect(target.Bounds())
	alpha := float64(tint.A) / 255
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			dst := target.RGBAAt(x, y)
			target.SetRGBA(x, y, color.RGBA{
				R: uint8(float64(tint.R)*alpha + float64(dst.R)*(1-alpha)),
				G: uint8(float64(tint.G)*alpha + float64(dst.G)*(1-alpha)),
				B: uint8(float64(tint.B)*alpha + float64(dst.B)*(1-alpha)),
				A: 255,
			})
		}
	}
}

// drawInputTypeChip names the input type on the right edge, so a reader of the
// image knows a search box from a checkbox without opening the manifest.
func drawInputTypeChip(target *image.RGBA, box image.Rectangle, inputType string, required bool, ink color.RGBA) {
	label := strings.ToUpper(inputType)
	if required {
		label += "*"
	}
	scale := 1
	textWidth := visualTextWidth(label, scale)
	padding := 2
	width := textWidth + padding*2
	height := visualGlyphHeight*scale + padding*2
	badgeWidth := visualTextWidth("88", visualBadgeScale) + 8
	if width+badgeWidth+6 > box.Dx() {
		return
	}
	x := box.Max.X - width
	y := box.Min.Y
	if height > box.Dy() {
		y = box.Min.Y - height
	}
	y = max(y, target.Bounds().Min.Y)
	fillVisualRect(target, image.Rect(x, y, x+width, y+height), ink)
	drawVisualText(target, x+padding, y+padding, label, color.RGBA{R: 255, G: 255, B: 255, A: 255}, scale)
}

func strokeVisualRect(target *image.RGBA, box image.Rectangle, ink color.RGBA, thickness int) {
	fillVisualRect(target, image.Rect(box.Min.X, box.Min.Y, box.Max.X, box.Min.Y+thickness), ink)
	fillVisualRect(target, image.Rect(box.Min.X, box.Max.Y-thickness, box.Max.X, box.Max.Y), ink)
	fillVisualRect(target, image.Rect(box.Min.X, box.Min.Y, box.Min.X+thickness, box.Max.Y), ink)
	fillVisualRect(target, image.Rect(box.Max.X-thickness, box.Min.Y, box.Max.X, box.Max.Y), ink)
}

func drawVisualBadge(target *image.RGBA, box image.Rectangle, label string, ink color.RGBA) {
	scale := visualBadgeScale
	textWidth := visualTextWidth(label, scale)
	padding := 2 * scale
	width := textWidth + padding*2
	height := visualGlyphHeight*scale + padding*2
	if width > target.Bounds().Dx() {
		scale = 1
		textWidth = visualTextWidth(label, scale)
		padding = 2
		width = textWidth + padding*2
		height = visualGlyphHeight*scale + padding*2
	}
	x := box.Min.X
	y := box.Min.Y
	if height > box.Dy() || width > box.Dx() {
		y = box.Min.Y - height
	}
	x = min(x, target.Bounds().Max.X-width)
	y = max(y, target.Bounds().Min.Y)
	x = max(x, target.Bounds().Min.X)
	fillVisualRect(target, image.Rect(x, y, x+width, y+height), ink)
	drawVisualText(target, x+padding, y+padding, label, color.RGBA{R: 255, G: 255, B: 255, A: 255}, scale)
}

// drawVisualLegend builds the color key appended under the page pixels.
func drawVisualLegend(width int, legend []VisualLegend, counts map[string]int) *image.RGBA {
	scale := visualLegendScale
	if visualTextWidth("DISABLED 888", scale) > width-40 {
		scale = 1
	}
	textHeight := visualGlyphHeight * scale
	swatch := 10 * scale
	padding := 8 * scale
	gap := 12 * scale
	rowHeight := max(textHeight, swatch) + 6*scale
	type entry struct {
		label string
		ink   color.RGBA
		width int
	}
	entries := make([]entry, 0, len(legend))
	for _, item := range legend {
		label := fmt.Sprintf("%s %d", item.Label, counts[item.Kind])
		entries = append(entries, entry{
			label: label,
			ink:   parseVisualHex(item.Color),
			width: swatch + 6*scale + visualTextWidth(label, scale),
		})
	}
	cursor := padding
	rows := 1
	for _, item := range entries {
		if cursor > padding && cursor+item.width > width-padding {
			rows += 1
			cursor = padding
		}
		cursor += item.width + gap
	}
	band := image.NewRGBA(image.Rect(0, 0, width, padding*2+rows*rowHeight))
	fillVisualRect(band, band.Bounds(), color.RGBA{R: 17, G: 24, B: 39, A: 255})
	cursor = padding
	row := 0
	for _, item := range entries {
		if cursor > padding && cursor+item.width > width-padding {
			row += 1
			cursor = padding
		}
		top := padding + row*rowHeight
		swatchTop := top + (rowHeight-swatch)/2
		fillVisualRect(band, image.Rect(cursor, swatchTop, cursor+swatch, swatchTop+swatch), item.ink)
		drawVisualText(band, cursor+swatch+6*scale, top+(rowHeight-textHeight)/2, item.label, color.RGBA{R: 255, G: 255, B: 255, A: 255}, scale)
		cursor += item.width + gap
	}
	return band
}

func fillVisualRect(target *image.RGBA, box image.Rectangle, ink color.RGBA) {
	draw.Draw(target, box.Intersect(target.Bounds()), &image.Uniform{C: ink}, image.Point{}, draw.Src)
}

func visualKindColor(kind string) color.RGBA {
	switch kind {
	case visualKindButton:
		return parseVisualHex(visualColorButton)
	case visualKindInput:
		return parseVisualHex(visualColorInput)
	case visualKindJS:
		return parseVisualHex(visualColorJS)
	case visualKindOff:
		return parseVisualHex(visualColorDisabled)
	default:
		return parseVisualHex(visualColorLink)
	}
}

func parseVisualHex(value string) color.RGBA {
	trimmed := strings.TrimPrefix(value, "#")
	number, err := strconv.ParseUint(trimmed, 16, 32)
	if err != nil || len(trimmed) != 6 {
		return color.RGBA{R: 30, G: 111, B: 255, A: 255}
	}
	return color.RGBA{
		R: uint8(number >> 16),
		G: uint8(number >> 8 & 0xFF),
		B: uint8(number & 0xFF),
		A: 255,
	}
}
