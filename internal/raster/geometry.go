package raster

import (
	"image/color"
	"math"

	"github.com/IvanDec0/go-vips/internal/core"
)

// ExtractArea returns a copy of the rectangle (left, top, width, height).
// Coordinates are clamped to the image bounds; an empty rectangle returns nil.
func ExtractArea(source *Image, left, top, width, height int) *Image {
	if source == nil || width <= 0 || height <= 0 {
		return nil
	}
	if left < 0 {
		width += left
		left = 0
	}
	if top < 0 {
		height += top
		top = 0
	}
	if left+width > source.Width {
		width = source.Width - left
	}
	if top+height > source.Height {
		height = source.Height - top
	}
	if width <= 0 || height <= 0 {
		return nil
	}
	out := New(width, height, source.Bands)
	for y := 0; y < height; y++ {
		copy(out.Pix[y*width*source.Bands:(y+1)*width*source.Bands],
			source.Pix[((top+y)*source.Width+left)*source.Bands:((top+y)*source.Width+left+width)*source.Bands])
	}
	return out
}

// Flip mirrors the image horizontally (left-right) or vertically (top-bottom).
func Flip(source *Image, direction core.Direction) *Image {
	if source == nil {
		return nil
	}
	out := New(source.Width, source.Height, source.Bands)
	for y := 0; y < source.Height; y++ {
		for x := 0; x < source.Width; x++ {
			sourceX, sourceY := x, y
			if direction == core.DirectionVertical {
				sourceY = source.Height - 1 - y
			} else {
				sourceX = source.Width - 1 - x
			}
			copy(out.At(x, y), source.At(sourceX, sourceY))
		}
	}
	return out
}

// Embed places source into a width x height canvas at left, top. Pixels
// outside the source are filled according to extend.
func Embed(source *Image, left, top, width, height int, extend core.Extend, background color.NRGBA) *Image {
	if source == nil || width <= 0 || height <= 0 {
		return nil
	}
	out := New(width, height, source.Bands)
	bg := backgroundPixel(source.Bands, background, extend)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sourceX := x - left
			sourceY := y - top
			if source.InBounds(sourceX, sourceY) {
				copy(out.At(x, y), source.At(sourceX, sourceY))
				continue
			}
			switch extend {
			case core.ExtendCopy:
				copy(out.At(x, y), source.At(clampInt(sourceX, 0, source.Width-1), clampInt(sourceY, 0, source.Height-1)))
			case core.ExtendRepeat:
				mx := ((sourceX % source.Width) + source.Width) % source.Width
				my := ((sourceY % source.Height) + source.Height) % source.Height
				copy(out.At(x, y), source.At(mx, my))
			case core.ExtendMirror:
				copy(out.At(x, y), source.At(mirrorIndex(sourceX, source.Width), mirrorIndex(sourceY, source.Height)))
			default:
				copy(out.At(x, y), bg)
			}
		}
	}
	return out
}

func mirrorIndex(index, size int) int {
	if size <= 1 {
		return 0
	}
	period := size * 2
	value := ((index % period) + period) % period
	if value >= size {
		value = period - 1 - value
	}
	return clampInt(value, 0, size-1)
}

func backgroundPixel(bands int, background color.NRGBA, extend core.Extend) []uint8 {
	pixel := make([]uint8, bands)
	r, g, b, a := background.R, background.G, background.B, background.A
	if a == 0 {
		a = 255
	}
	switch extend {
	case core.ExtendBlack:
		r, g, b, a = 0, 0, 0, 255
	case core.ExtendWhite:
		r, g, b, a = 255, 255, 255, 255
	}
	switch bands {
	case 1:
		pixel[0] = uint8((uint16(r) + uint16(g) + uint16(b)) / 3)
	case 2:
		pixel[0] = uint8((uint16(r) + uint16(g) + uint16(b)) / 3)
		pixel[1] = a
	case 3:
		pixel[0], pixel[1], pixel[2] = r, g, b
	case 4:
		pixel[0], pixel[1], pixel[2], pixel[3] = r, g, b, a
	}
	return pixel
}

// Rotate rotates by a multiple of 90 degrees exactly; other multiples of 45
// use arbitrary rotation with canvas expansion.
func Rotate(source *Image, angle int) *Image {
	if source == nil {
		return nil
	}
	normalized := ((angle % 360) + 360) % 360
	switch normalized {
	case 0:
		return source.Clone()
	case 90:
		out := New(source.Height, source.Width, source.Bands)
		for y := 0; y < source.Height; y++ {
			for x := 0; x < source.Width; x++ {
				copy(out.At(source.Height-1-y, x), source.At(x, y))
			}
		}
		return out
	case 180:
		out := New(source.Width, source.Height, source.Bands)
		for y := 0; y < source.Height; y++ {
			for x := 0; x < source.Width; x++ {
				copy(out.At(source.Width-1-x, source.Height-1-y), source.At(x, y))
			}
		}
		return out
	case 270:
		out := New(source.Height, source.Width, source.Bands)
		for y := 0; y < source.Height; y++ {
			for x := 0; x < source.Width; x++ {
				copy(out.At(y, source.Width-1-x), source.At(x, y))
			}
		}
		return out
	default:
		return RotateDegrees(source, float64(normalized))
	}
}

// RotateDegrees rotates by an arbitrary angle, expanding the canvas to fit the
// rotated image. Sampling is bilinear with transparent/black fill.
func RotateDegrees(source *Image, degrees float64) *Image {
	if source == nil {
		return nil
	}
	if degrees == 0 {
		return source.Clone()
	}
	radians := degrees * math.Pi / 180
	sin, cos := math.Sin(radians), math.Cos(radians)
	absSin, absCos := math.Abs(sin), math.Abs(cos)
	width := int(math.Ceil(float64(source.Width)*absCos + float64(source.Height)*absSin))
	height := int(math.Ceil(float64(source.Width)*absSin + float64(source.Height)*absCos))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	out := New(width, height, source.Bands)
	sourceCenterX := float64(source.Width-1) / 2
	sourceCenterY := float64(source.Height-1) / 2
	targetCenterX := float64(width-1) / 2
	targetCenterY := float64(height-1) / 2
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dx := float64(x) - targetCenterX
			dy := float64(y) - targetCenterY
			sourceX := cos*dx + sin*dy + sourceCenterX
			sourceY := -sin*dx + cos*dy + sourceCenterY
			sampleBilinear(source, sourceX, sourceY, out.At(x, y))
		}
	}
	return out
}

func sampleBilinear(source *Image, x, y float64, target []uint8) {
	if x < -1 || y < -1 || x > float64(source.Width) || y > float64(source.Height) {
		for i := range target {
			target[i] = 0
		}
		return
	}
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	bands := source.Bands
	for band := 0; band < bands; band++ {
		p00 := sampleClamped(source, x0, y0, band)
		p10 := sampleClamped(source, x0+1, y0, band)
		p01 := sampleClamped(source, x0, y0+1, band)
		p11 := sampleClamped(source, x0+1, y0+1, band)
		top := p00*(1-fx) + p10*fx
		bottom := p01*(1-fx) + p11*fx
		target[band] = clampByte(top*(1-fy) + bottom*fy)
	}
}

func sampleClamped(source *Image, x, y, band int) float64 {
	x = clampInt(x, 0, source.Width-1)
	y = clampInt(y, 0, source.Height-1)
	return float64(source.Pix[(y*source.Width+x)*source.Bands+band])
}

// TrimBounds returns the bounding box of pixels that differ from background
// by more than threshold.
func TrimBounds(source *Image, background color.NRGBA, threshold float64) (left, top, width, height int) {
	if source == nil {
		return 0, 0, 0, 0
	}
	bg := backgroundPixel(source.Bands, background, core.ExtendBackground)
	minX, minY := source.Width, source.Height
	maxX, maxY := -1, -1
	for y := 0; y < source.Height; y++ {
		for x := 0; x < source.Width; x++ {
			pixel := source.At(x, y)
			different := false
			for band := 0; band < source.Bands; band++ {
				if math.Abs(float64(pixel[band])-float64(bg[band])) > threshold {
					different = true
					break
				}
			}
			if different {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return 0, 0, 0, 0
	}
	return minX, minY, maxX - minX + 1, maxY - minY + 1
}

// SmartCrop crops to width x height using a gradient-energy saliency map.
func SmartCrop(source *Image, width, height int) *Image {
	if source == nil || width <= 0 || height <= 0 {
		return nil
	}
	if width > source.Width || height > source.Height {
		scale := math.Min(float64(width)/float64(source.Width), float64(height)/float64(source.Height))
		if scale <= 0 {
			return nil
		}
		resized := Resize(source, int(math.Round(float64(source.Width)*scale)), int(math.Round(float64(source.Height)*scale)), core.InterpolatorLanczos3)
		if resized == nil {
			return nil
		}
		return SmartCrop(resized, width, height)
	}
	if width == source.Width && height == source.Height {
		return source.Clone()
	}
	energy := make([]float64, source.Width*source.Height)
	for y := 0; y < source.Height; y++ {
		for x := 0; x < source.Width; x++ {
			current := luminance(source, x, y)
			var dx, dy float64
			if x+1 < source.Width {
				dx = math.Abs(luminance(source, x+1, y) - current)
			}
			if y+1 < source.Height {
				dy = math.Abs(luminance(source, x, y+1) - current)
			}
			energy[y*source.Width+x] = dx + dy
		}
	}
	integral := make([]float64, (source.Width+1)*(source.Height+1))
	for y := 1; y <= source.Height; y++ {
		rowSum := 0.0
		for x := 1; x <= source.Width; x++ {
			rowSum += energy[(y-1)*source.Width+(x-1)]
			integral[y*(source.Width+1)+x] = integral[(y-1)*(source.Width+1)+x] + rowSum
		}
	}
	bestX, bestY := 0, 0
	bestScore := -1.0
	for y := 0; y+height <= source.Height; y++ {
		for x := 0; x+width <= source.Width; x++ {
			score := integral[(y+height)*(source.Width+1)+x+width] -
				integral[y*(source.Width+1)+x+width] -
				integral[(y+height)*(source.Width+1)+x] +
				integral[y*(source.Width+1)+x]
			if score > bestScore {
				bestScore = score
				bestX, bestY = x, y
			}
		}
	}
	return ExtractArea(source, bestX, bestY, width, height)
}

func luminance(source *Image, x, y int) float64 {
	pixel := source.At(x, y)
	if source.IsGray() {
		return float64(pixel[0])
	}
	return 0.299*float64(pixel[0]) + 0.587*float64(pixel[1]) + 0.114*float64(pixel[2])
}

// Join joins first and second horizontally or vertically. Both images must
// have the same band count; callers normalize bands before calling.
func Join(first, second *Image, options core.JoinOptions) *Image {
	if first == nil || second == nil || first.Bands != second.Bands || options.Shim < 0 {
		return nil
	}
	horizontal := options.Direction == core.DirectionHorizontal
	x, y := 0, 0
	if horizontal {
		x = first.Width + options.Shim
		switch options.Align {
		case core.AlignCentre:
			y = first.Height/2 - second.Height/2
		case core.AlignHigh:
			y = first.Height - second.Height
		}
	} else {
		y = first.Height + options.Shim
		switch options.Align {
		case core.AlignCentre:
			x = first.Width/2 - second.Width/2
		case core.AlignHigh:
			x = first.Width - second.Width
		}
	}
	minX, minY := minInt(0, x), minInt(0, y)
	maxX, maxY := maxInt(first.Width, x+second.Width), maxInt(first.Height, y+second.Height)
	width, height := maxX-minX, maxY-minY
	expanded := New(width, height, first.Bands)
	bg := backgroundPixel(first.Bands, backgroundColor(options.Background), core.ExtendBackground)
	fillAll(expanded, bg)
	copyInto(expanded, first, -minX, -minY)
	copyInto(expanded, second, x-minX, y-minY)
	if !options.Expand {
		if horizontal {
			left := 0
			top := maxInt(0, y) - y
			height := minInt(first.Height, second.Height)
			return ExtractArea(expanded, left, top, expanded.Width, height)
		}
		left := maxInt(0, x) - x
		top := 0
		width := minInt(first.Width, second.Width)
		return ExtractArea(expanded, left, top, width, expanded.Height)
	}
	return expanded
}

func backgroundColor(background *core.Color) color.NRGBA {
	if background == nil {
		return color.NRGBA{A: 255}
	}
	return color.NRGBA{R: background.R, G: background.G, B: background.B, A: 255}
}

func fillAll(image *Image, pixel []uint8) {
	for offset := 0; offset < len(image.Pix); offset += image.Bands {
		copy(image.Pix[offset:offset+image.Bands], pixel)
	}
}

func copyInto(target, source *Image, left, top int) {
	for y := 0; y < source.Height; y++ {
		ty := top + y
		if ty < 0 || ty >= target.Height {
			continue
		}
		for x := 0; x < source.Width; x++ {
			tx := left + x
			if tx < 0 || tx >= target.Width {
				continue
			}
			copy(target.At(tx, ty), source.At(x, y))
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
