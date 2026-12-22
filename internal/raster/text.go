package raster

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/IvanDec0/go-vips/internal/core"
)

// font5x7 is a compact built-in uppercase bitmap font. Lowercase input is
// folded to uppercase; unknown runes render as '?'.
var font5x7 = map[rune][7]string{
	' ': {".....", ".....", ".....", ".....", ".....", ".....", "....."},
	'A': {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'B': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'C': {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'F': {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
	'G': {".###.", "#...#", "#....", "#.###", "#...#", "#...#", ".###."},
	'H': {"#...#", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'I': {".###.", "..#..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'J': {"..###", "...#.", "...#.", "...#.", "...#.", "#..#.", ".##.."},
	'K': {"#...#", "#..#.", "#.#..", "##...", "#.#..", "#..#.", "#...#"},
	'L': {"#....", "#....", "#....", "#....", "#....", "#....", "#####"},
	'M': {"#...#", "##.##", "#.#.#", "#.#.#", "#...#", "#...#", "#...#"},
	'N': {"#...#", "##..#", "#.#.#", "#..##", "#...#", "#...#", "#...#"},
	'O': {".###.", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'P': {"####.", "#...#", "#...#", "####.", "#....", "#....", "#...."},
	'Q': {".###.", "#...#", "#...#", "#...#", "#.#.#", "#..#.", ".##.#"},
	'R': {"####.", "#...#", "#...#", "####.", "#.#..", "#..#.", "#...#"},
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	'T': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."},
	'U': {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'V': {"#...#", "#...#", "#...#", "#...#", "#...#", ".#.#.", "..#.."},
	'W': {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "##.##", "#...#"},
	'X': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
	'Y': {"#...#", "#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
	'Z': {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
	'0': {".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."},
	'1': {"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'2': {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	'3': {"####.", "....#", "....#", ".###.", "....#", "....#", "####."},
	'4': {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	'5': {"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
	'6': {"..##.", ".#...", "#....", "####.", "#...#", "#...#", ".###."},
	'7': {"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
	'8': {".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
	'9': {".###.", "#...#", "#...#", ".####", "....#", "...#.", ".##.."},
	'-': {".....", ".....", ".....", "#####", ".....", ".....", "....."},
	'.': {".....", ".....", ".....", ".....", ".....", "..#..", "..#.."},
	',': {".....", ".....", ".....", ".....", "..#..", "..#..", ".#..."},
	'!': {"..#..", "..#..", "..#..", "..#..", "..#..", ".....", "..#.."},
	'?': {".###.", "#...#", "....#", "...#.", "..#..", ".....", "..#.."},
	':': {".....", "..#..", ".....", ".....", ".....", "..#..", "....."},
	'/': {"....#", "....#", "...#.", "..#..", ".#...", "#....", "#...."},
	'_': {".....", ".....", ".....", ".....", ".....", ".....", "#####"},
	'+': {".....", "..#..", "..#..", "#####", "..#..", "..#..", "....."},
	'=': {".....", ".....", "#####", ".....", "#####", ".....", "....."},
	'(': {"...#.", "..#..", ".#...", ".#...", ".#...", "..#..", "...#."},
	')': {".#...", "..#..", "...#.", "...#.", "...#.", "..#..", ".#..."},
}

func fontScale(options core.TextOptions) int {
	size := 16.0
	fields := strings.Fields(options.Font)
	if len(fields) > 0 {
		if parsed, err := strconv.ParseFloat(fields[len(fields)-1], 64); err == nil && parsed > 0 {
			size = parsed
		}
	}
	dpi := options.DPI
	if dpi <= 0 {
		dpi = 72
	}
	pixels := size * float64(dpi) / 72
	scale := int(pixels/7 + 0.5)
	if scale < 1 {
		scale = 1
	}
	return scale
}

func normalizeText(text string) string {
	var builder strings.Builder
	for _, r := range text {
		r = unicode.ToUpper(r)
		if _, ok := font5x7[r]; !ok {
			r = '?'
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func wrapText(text string, maxColumns int, mode core.TextWrap) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if maxColumns <= 0 || mode == core.TextWrapNone {
		return lines
	}
	var result []string
	for _, line := range lines {
		if line == "" {
			result = append(result, "")
			continue
		}
		for len(line) > maxColumns {
			cut := maxColumns
			if mode == core.TextWrapWord || mode == core.TextWrapWordChar {
				if index := strings.LastIndexAny(line[:maxColumns+1], " "); index > 0 {
					cut = index
				}
			}
			result = append(result, strings.TrimRight(line[:cut], " "))
			line = strings.TrimLeft(line[cut:], " ")
		}
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

// TextImage renders text with the built-in 5x7 bitmap font into a transparent
// RGBA image. Font size is read from the last numeric token in options.Font
// (default 16); lowercase is folded to uppercase.
func TextImage(text string, options core.TextOptions) *Image {
	scale := fontScale(options)
	normalized := normalizeText(text)
	maxColumns := 0
	if options.Width > 0 {
		maxColumns = options.Width / (6 * scale)
		if maxColumns < 1 {
			maxColumns = 1
		}
	}
	lines := wrapText(normalized, maxColumns, options.Wrap)
	lineHeight := 7 * scale
	lineSpacing := options.Spacing
	glyphWidth := 5 * scale
	advance := 6 * scale
	maxLineWidth := 0
	for _, line := range lines {
		width := 0
		if len(line) > 0 {
			width = len(line)*advance - scale
		}
		if width > maxLineWidth {
			maxLineWidth = width
		}
	}
	width := maxLineWidth
	if options.Width > width {
		width = options.Width
	}
	if width <= 0 {
		width = glyphWidth
	}
	height := len(lines)*lineHeight + (len(lines)-1)*lineSpacing
	if height <= 0 {
		height = lineHeight
	}
	if options.Height > 0 && options.Height < height {
		height = options.Height
	}
	out := New(width, height, 4)
	color := options.Color
	for lineIndex, line := range lines {
		lineWidth := 0
		if len(line) > 0 {
			lineWidth = len(line)*advance - scale
		}
		startX := 0
		switch options.Align {
		case core.AlignCentre:
			startX = (width - lineWidth) / 2
		case core.AlignHigh:
			startX = width - lineWidth
		}
		if startX < 0 {
			startX = 0
		}
		baseY := lineIndex * (lineHeight + lineSpacing)
		for charIndex, char := range line {
			glyph, ok := font5x7[char]
			if !ok {
				glyph = font5x7['?']
			}
			glyphX := startX + charIndex*advance
			for row := 0; row < 7; row++ {
				pattern := glyph[row]
				for col := 0; col < 5; col++ {
					if col >= len(pattern) || pattern[col] != '#' {
						continue
					}
					for dy := 0; dy < scale; dy++ {
						y := baseY + row*scale + dy
						if y < 0 || y >= height {
							continue
						}
						for dx := 0; dx < scale; dx++ {
							x := glyphX + col*scale + dx
							if x < 0 || x >= width {
								continue
							}
							target := out.At(x, y)
							target[0] = color.R
							target[1] = color.G
							target[2] = color.B
							target[3] = 255
						}
					}
				}
			}
		}
	}
	return out
}
