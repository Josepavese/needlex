package rendering

import (
	"image"
	"image/color"
)

// visualGlyphs is a 5x7 bitmap font. The annotated capture must explain its
// own colors, and drawing a label locally avoids a font or rendering
// dependency in the capture path.
var visualGlyphs = map[rune]string{
	'A': "01110/10001/10001/11111/10001/10001/10001",
	'B': "11110/10001/10001/11110/10001/10001/11110",
	'C': "01110/10001/10000/10000/10000/10001/01110",
	'D': "11110/10001/10001/10001/10001/10001/11110",
	'E': "11111/10000/10000/11110/10000/10000/11111",
	'F': "11111/10000/10000/11110/10000/10000/10000",
	'G': "01110/10001/10000/10111/10001/10001/01111",
	'H': "10001/10001/10001/11111/10001/10001/10001",
	'I': "01110/00100/00100/00100/00100/00100/01110",
	'J': "00111/00010/00010/00010/00010/10010/01100",
	'K': "10001/10010/10100/11000/10100/10010/10001",
	'L': "10000/10000/10000/10000/10000/10000/11111",
	'M': "10001/11011/10101/10101/10001/10001/10001",
	'N': "10001/11001/10101/10011/10001/10001/10001",
	'O': "01110/10001/10001/10001/10001/10001/01110",
	'P': "11110/10001/10001/11110/10000/10000/10000",
	'Q': "01110/10001/10001/10001/10101/10010/01101",
	'R': "11110/10001/10001/11110/10100/10010/10001",
	'S': "01111/10000/10000/01110/00001/00001/11110",
	'T': "11111/00100/00100/00100/00100/00100/00100",
	'U': "10001/10001/10001/10001/10001/10001/01110",
	'V': "10001/10001/10001/10001/10001/01010/00100",
	'W': "10001/10001/10001/10101/10101/11011/10001",
	'X': "10001/10001/01010/00100/01010/10001/10001",
	'Y': "10001/10001/01010/00100/00100/00100/00100",
	'Z': "11111/00001/00010/00100/01000/10000/11111",
	'0': "01110/10001/10011/10101/11001/10001/01110",
	'1': "00100/01100/00100/00100/00100/00100/01110",
	'2': "01110/10001/00001/00010/00100/01000/11111",
	'3': "11111/00010/00100/00010/00001/10001/01110",
	'4': "00010/00110/01010/10010/11111/00010/00010",
	'5': "11111/10000/11110/00001/00001/10001/01110",
	'6': "00110/01000/10000/11110/10001/10001/01110",
	'7': "11111/00001/00010/00100/01000/01000/01000",
	'8': "01110/10001/10001/01110/10001/10001/01110",
	'9': "01110/10001/10001/01111/00001/00010/01100",
	' ': "00000/00000/00000/00000/00000/00000/00000",
	'-': "00000/00000/00000/11111/00000/00000/00000",
	'/': "00001/00010/00010/00100/01000/01000/10000",
	':': "00000/01100/01100/00000/01100/01100/00000",
	'.': "00000/00000/00000/00000/00000/01100/01100",
	'*': "00000/10101/01110/11111/01110/10101/00000",
	'?': "01110/10001/00001/00010/00100/00000/00100",
}

const (
	visualGlyphWidth  = 5
	visualGlyphHeight = 7
	visualGlyphSpace  = 1
)

// visualTextWidth is the pixel width of a label at the given scale.
func visualTextWidth(text string, scale int) int {
	if len(text) == 0 {
		return 0
	}
	return (len(text)*(visualGlyphWidth+visualGlyphSpace) - visualGlyphSpace) * scale
}

// drawVisualText paints an uppercase label and returns the pixel width used.
func drawVisualText(target *image.RGBA, x, y int, text string, ink color.RGBA, scale int) int {
	if scale < 1 {
		scale = 1
	}
	cursor := x
	for _, char := range text {
		rows, ok := visualGlyphs[char]
		if !ok {
			rows = visualGlyphs['?']
		}
		for rowIndex, row := range splitVisualGlyphRows(rows) {
			for column, bit := range row {
				if bit != '1' {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						target.Set(cursor+column*scale+dx, y+rowIndex*scale+dy, ink)
					}
				}
			}
		}
		cursor += (visualGlyphWidth + visualGlyphSpace) * scale
	}
	return cursor - x
}

func splitVisualGlyphRows(rows string) []string {
	result := make([]string, 0, visualGlyphHeight)
	start := 0
	for index := 0; index <= len(rows); index++ {
		if index == len(rows) || rows[index] == '/' {
			result = append(result, rows[start:index])
			start = index + 1
		}
	}
	return result
}
