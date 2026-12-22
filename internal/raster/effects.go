package raster

import (
	"math"
	"sort"

	"github.com/IvanDec0/go-vips/internal/core"
)

// Linear applies out = in*a + b per band. A single coefficient applies to all
// bands; otherwise the slice must match the image band count.
func Linear(source *Image, a, b []float64) *Image {
	if source == nil || len(a) == 0 || len(b) == 0 {
		return nil
	}
	if len(a) != len(b) {
		return nil
	}
	if len(a) != 1 && len(a) != source.Bands {
		return nil
	}
	out := New(source.Width, source.Height, source.Bands)
	for offset := 0; offset < len(source.Pix); offset += source.Bands {
		for band := 0; band < source.Bands; band++ {
			index := band
			if len(a) == 1 {
				index = 0
			}
			out.Pix[offset+band] = clampByte(float64(source.Pix[offset+band])*a[index] + b[index])
		}
	}
	return out
}

// Gamma applies gamma correction with the user-facing exponent: a value of
// 2.0 brightens midtones.
func Gamma(source *Image, exponent float64) *Image {
	if source == nil || exponent <= 0 {
		return source.Clone()
	}
	inv := 1.0 / exponent
	lookup := make([]uint8, 256)
	for i := 0; i < 256; i++ {
		lookup[i] = clampByte(math.Pow(float64(i)/255, inv) * 255)
	}
	out := source.Clone()
	colorBands := source.ColorBands()
	for offset := 0; offset < len(out.Pix); offset += out.Bands {
		for band := 0; band < colorBands; band++ {
			out.Pix[offset+band] = lookup[out.Pix[offset+band]]
		}
	}
	return out
}

// Invert inverts colour bands, preserving alpha.
func Invert(source *Image) *Image {
	if source == nil {
		return nil
	}
	out := source.Clone()
	colorBands := source.ColorBands()
	for offset := 0; offset < len(out.Pix); offset += out.Bands {
		for band := 0; band < colorBands; band++ {
			out.Pix[offset+band] = 255 - out.Pix[offset+band]
		}
	}
	return out
}

// Normalize stretches each colour band's histogram to the full 0..255 range.
func Normalize(source *Image) *Image {
	if source == nil {
		return nil
	}
	out := source.Clone()
	colorBands := source.ColorBands()
	for band := 0; band < colorBands; band++ {
		minimum, maximum := 255, 0
		for offset := band; offset < len(source.Pix); offset += source.Bands {
			value := int(source.Pix[offset])
			if value < minimum {
				minimum = value
			}
			if value > maximum {
				maximum = value
			}
		}
		if maximum <= minimum {
			continue
		}
		scale := 255.0 / float64(maximum-minimum)
		for offset := band; offset < len(out.Pix); offset += out.Bands {
			out.Pix[offset] = clampByte(float64(int(source.Pix[offset])-minimum) * scale)
		}
	}
	return out
}

// Equalize applies histogram equalisation to each colour band.
func Equalize(source *Image) *Image {
	if source == nil {
		return nil
	}
	out := source.Clone()
	colorBands := source.ColorBands()
	total := source.Width * source.Height
	for band := 0; band < colorBands; band++ {
		var histogram [256]int
		for offset := band; offset < len(source.Pix); offset += source.Bands {
			histogram[source.Pix[offset]]++
		}
		cdf := 0
		lookup := make([]uint8, 256)
		firstNonZero := 0
		for firstNonZero < 256 && histogram[firstNonZero] == 0 {
			firstNonZero++
		}
		for i := 0; i < 256; i++ {
			cdf += histogram[i]
			if total == 0 || cdf <= histogram[firstNonZero] {
				lookup[i] = 0
				continue
			}
			lookup[i] = clampByte(float64(cdf-histogram[firstNonZero]) / float64(total-histogram[firstNonZero]) * 255)
		}
		for offset := band; offset < len(out.Pix); offset += out.Bands {
			out.Pix[offset] = lookup[source.Pix[offset]]
		}
	}
	return out
}

// Median applies a square median filter with the given window size.
func Median(source *Image, size int) *Image {
	if source == nil || size <= 0 {
		return nil
	}
	if size == 1 {
		return source.Clone()
	}
	radius := size / 2
	out := New(source.Width, source.Height, source.Bands)
	colorBands := source.ColorBands()
	window := make([]uint8, 0, size*size)
	for y := 0; y < source.Height; y++ {
		for x := 0; x < source.Width; x++ {
			target := out.At(x, y)
			for band := 0; band < source.Bands; band++ {
				if band >= colorBands {
					target[band] = source.At(x, y)[band]
					continue
				}
				window = window[:0]
				for dy := -radius; dy <= radius; dy++ {
					sy := clampInt(y+dy, 0, source.Height-1)
					for dx := -radius; dx <= radius; dx++ {
						sx := clampInt(x+dx, 0, source.Width-1)
						window = append(window, source.At(sx, sy)[band])
					}
				}
				sort.Slice(window, func(i, j int) bool { return window[i] < window[j] })
				target[band] = window[len(window)/2]
			}
		}
	}
	return out
}

// GaussBlur applies a separable Gaussian blur. Sigma <= 0 is a no-op.
func GaussBlur(source *Image, sigma, minAmpl float64) *Image {
	if source == nil || sigma <= 0 {
		return source.Clone()
	}
	radius := int(math.Ceil(sigma * 3))
	if radius < 1 {
		radius = 1
	}
	kernel := make([]float64, radius*2+1)
	sum := 0.0
	for i := -radius; i <= radius; i++ {
		weight := math.Exp(-float64(i*i) / (2 * sigma * sigma))
		kernel[i+radius] = weight
		sum += weight
	}
	for i := range kernel {
		kernel[i] /= sum
	}
	bands := source.Bands
	horizontal := New(source.Width, source.Height, bands)
	for y := 0; y < source.Height; y++ {
		for x := 0; x < source.Width; x++ {
			target := horizontal.At(x, y)
			for band := 0; band < bands; band++ {
				value := 0.0
				for k := -radius; k <= radius; k++ {
					sx := clampInt(x+k, 0, source.Width-1)
					value += float64(source.At(sx, y)[band]) * kernel[k+radius]
				}
				target[band] = clampByte(value)
			}
		}
	}
	out := New(source.Width, source.Height, bands)
	for y := 0; y < source.Height; y++ {
		for x := 0; x < source.Width; x++ {
			target := out.At(x, y)
			for band := 0; band < bands; band++ {
				value := 0.0
				for k := -radius; k <= radius; k++ {
					sy := clampInt(y+k, 0, source.Height-1)
					value += float64(horizontal.At(x, sy)[band]) * kernel[k+radius]
				}
				target[band] = clampByte(value)
			}
		}
	}
	return out
}

// Sharpen applies an unsharp-mask sharpening approximation using the libvips
// radius and strength fields.
func Sharpen(source *Image, options core.Sharpen) *Image {
	if source == nil {
		return nil
	}
	if options.Radius <= 0 && options.Y2 <= 0 && options.Y3 <= 0 {
		return source.Clone()
	}
	radius := options.Radius
	if radius < 1 {
		radius = 1
	}
	sigma := float64(radius) / 2
	if sigma < 0.5 {
		sigma = 0.5
	}
	amount := 1.0
	if options.Y2 > 0 {
		amount = options.Y2
	} else if options.Y3 > 0 {
		amount = options.Y3
	}
	blurred := GaussBlur(source, sigma, 0.2)
	out := source.Clone()
	colorBands := source.ColorBands()
	for offset := 0; offset < len(out.Pix); offset += out.Bands {
		for band := 0; band < colorBands; band++ {
			original := float64(source.Pix[offset+band])
			soft := float64(blurred.Pix[offset+band])
			out.Pix[offset+band] = clampByte(original + amount*(original-soft))
		}
	}
	return out
}

// Modulate adjusts brightness, saturation and hue in LCh colour space.
func Modulate(source *Image, brightness, saturation, hue float64) *Image {
	if source == nil {
		return nil
	}
	if brightness == 1 && saturation == 1 && hue == 0 {
		return source.Clone()
	}
	color := source.ToColorBands()
	bands := color.Bands
	for offset := 0; offset < len(color.Pix); offset += bands {
		r := srgbToLinear(float64(color.Pix[offset]) / 255)
		g := srgbToLinear(float64(color.Pix[offset+1]) / 255)
		b := srgbToLinear(float64(color.Pix[offset+2]) / 255)
		L, a, bb := linearRGBToLab(r, g, b)
		chroma := math.Hypot(a, bb)
		h := math.Atan2(bb, a) * 180 / math.Pi
		L *= brightness
		chroma *= saturation
		h += hue
		hRad := h * math.Pi / 180
		a = chroma * math.Cos(hRad)
		bb = chroma * math.Sin(hRad)
		r, g, b = labToLinearRGB(L, a, bb)
		color.Pix[offset] = clampByte(linearToSRGB(r) * 255)
		color.Pix[offset+1] = clampByte(linearToSRGB(g) * 255)
		color.Pix[offset+2] = clampByte(linearToSRGB(b) * 255)
	}
	return color
}

func srgbToLinear(value float64) float64 {
	if value <= 0.04045 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}

func linearToSRGB(value float64) float64 {
	if value <= 0.0031308 {
		return 12.92 * value
	}
	return 1.055*math.Pow(value, 1/2.4) - 0.055
}

func linearRGBToLab(r, g, b float64) (L, a, bb float64) {
	x := 0.4124564*r + 0.3575761*g + 0.1804375*b
	y := 0.2126729*r + 0.7151522*g + 0.0721750*b
	z := 0.0193339*r + 0.1191920*g + 0.9503041*b
	xn, yn, zn := 0.95047, 1.0, 1.08883
	fx := labF(x / xn)
	fy := labF(y / yn)
	fz := labF(z / zn)
	L = 116*fy - 16
	a = 500 * (fx - fy)
	bb = 200 * (fy - fz)
	return L, a, bb
}

func labF(t float64) float64 {
	if t > 0.008856 {
		return math.Cbrt(t)
	}
	return 7.787*t + 16.0/116.0
}

func labToLinearRGB(L, a, bb float64) (r, g, b float64) {
	fy := (L + 16) / 116
	fx := a/500 + fy
	fz := fy - bb/200
	inv := func(t float64) float64 {
		if t*t*t > 0.008856 {
			return t * t * t
		}
		return (t - 16.0/116.0) / 7.787
	}
	x := inv(fx) * 0.95047
	y := inv(fy) * 1.0
	z := inv(fz) * 1.08883
	r = 3.2404542*x - 1.5371385*y - 0.4985314*z
	g = -0.9692660*x + 1.8760108*y + 0.0415560*z
	b = 0.0556434*x - 0.2040259*y + 1.0572252*z
	return clampFloat(r, 0, 1), clampFloat(g, 0, 1), clampFloat(b, 0, 1)
}

// Colourspace converts between gray and sRGB interpretations. Other
// interpretations return nil because the pure-Go engine works in sRGB.
func Colourspace(source *Image, interpretation core.Interpretation) *Image {
	if source == nil {
		return nil
	}
	switch interpretation {
	case core.InterpretationUnspecified, core.InterpretationSRGB, core.InterpretationRGB:
		return source.ToColorBands()
	case core.InterpretationBW:
		if source.IsGray() {
			return source.Clone()
		}
		outBands := 1
		if source.HasAlpha() {
			outBands = 2
		}
		out := New(source.Width, source.Height, outBands)
		for y := 0; y < source.Height; y++ {
			for x := 0; x < source.Width; x++ {
				pixel := source.At(x, y)
				gray := clampByte(0.299*float64(pixel[0]) + 0.587*float64(pixel[1]) + 0.114*float64(pixel[2]))
				target := out.At(x, y)
				target[0] = gray
				if out.Bands == 2 {
					target[1] = pixel[3]
				}
			}
		}
		return out
	default:
		return nil
	}
}
