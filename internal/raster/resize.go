package raster

import (
	"math"

	"github.com/IvanDec0/go-vips/internal/core"
)

type filterKind int

const (
	filterNearest filterKind = iota
	filterBilinear
	filterBicubic
	filterLanczos2
	filterLanczos3
)

type filterFunc struct {
	kind   filterKind
	radius float64
}

func filterFor(interpolator core.Interpolator) filterFunc {
	switch interpolator {
	case core.InterpolatorNearest:
		return filterFunc{kind: filterNearest, radius: 0.5}
	case core.InterpolatorBilinear:
		return filterFunc{kind: filterBilinear, radius: 1}
	case core.InterpolatorLanczos2:
		return filterFunc{kind: filterLanczos2, radius: 2}
	case core.InterpolatorLanczos3, core.InterpolatorNohalo, core.InterpolatorLBB:
		return filterFunc{kind: filterLanczos3, radius: 3}
	default:
		return filterFunc{kind: filterBicubic, radius: 2}
	}
}

func sinc(value float64) float64 {
	if value == 0 {
		return 1
	}
	pi := math.Pi * value
	return math.Sin(pi) / pi
}

func (f filterFunc) weight(distance float64) float64 {
	x := math.Abs(distance)
	switch f.kind {
	case filterBilinear:
		if x < 1 {
			return 1 - x
		}
		return 0
	case filterBicubic:
		if x < 1 {
			return (1.5*x-2.5)*x*x + 1
		}
		if x < 2 {
			return ((-0.5*x+2.5)*x-4)*x + 2
		}
		return 0
	case filterLanczos2:
		if x >= 2 {
			return 0
		}
		return sinc(x) * sinc(x/2)
	case filterLanczos3:
		if x >= 3 {
			return 0
		}
		return sinc(x) * sinc(x/3)
	default:
		if x < 0.5 {
			return 1
		}
		return 0
	}
}

type contribution struct {
	start   int
	weights []float64
}

func buildContributions(inSize, outSize int, filter filterFunc) []contribution {
	out := make([]contribution, outSize)
	if inSize <= 0 || outSize <= 0 {
		return out
	}
	scale := float64(outSize) / float64(inSize)
	filterScale := 1.0
	if scale < 1 {
		filterScale = 1 / scale
	}
	support := filter.radius * filterScale
	if filter.kind == filterNearest {
		for index := 0; index < outSize; index++ {
			source := int((float64(index)+0.5)/scale - 0.5)
			if source < 0 {
				source = 0
			}
			if source >= inSize {
				source = inSize - 1
			}
			out[index] = contribution{start: source, weights: []float64{1}}
		}
		return out
	}
	for index := 0; index < outSize; index++ {
		center := (float64(index)+0.5)/scale - 0.5
		start := int(math.Floor(center - support))
		end := int(math.Ceil(center + support))
		if start < 0 {
			start = 0
		}
		if end >= inSize {
			end = inSize - 1
		}
		if end < start {
			end = start
		}
		weights := make([]float64, end-start+1)
		sum := 0.0
		for source := start; source <= end; source++ {
			weight := filter.weight((float64(source) - center) / filterScale)
			weights[source-start] = weight
			sum += weight
		}
		if sum == 0 {
			weights[0] = 1
			sum = 1
		}
		for i := range weights {
			weights[i] /= sum
		}
		out[index] = contribution{start: start, weights: weights}
	}
	return out
}

func resampleHorizontal(source *Image, width int, filter filterFunc) *Image {
	contribs := buildContributions(source.Width, width, filter)
	out := New(width, source.Height, source.Bands)
	bands := source.Bands
	for y := 0; y < source.Height; y++ {
		sourceRow := y * source.Width * bands
		targetRow := y * width * bands
		for x := 0; x < width; x++ {
			contrib := contribs[x]
			target := out.Pix[targetRow+x*bands : targetRow+x*bands+bands]
			for band := 0; band < bands; band++ {
				sum := 0.0
				for index, weight := range contrib.weights {
					sourceX := contrib.start + index
					sum += float64(source.Pix[sourceRow+sourceX*bands+band]) * weight
				}
				target[band] = clampByte(sum)
			}
		}
	}
	return out
}

func resampleVertical(source *Image, height int, filter filterFunc) *Image {
	contribs := buildContributions(source.Height, height, filter)
	out := New(source.Width, height, source.Bands)
	bands := source.Bands
	for y := 0; y < height; y++ {
		contrib := contribs[y]
		targetRow := y * source.Width * bands
		for x := 0; x < source.Width; x++ {
			target := out.Pix[targetRow+x*bands : targetRow+x*bands+bands]
			for band := 0; band < bands; band++ {
				sum := 0.0
				for index, weight := range contrib.weights {
					sourceY := contrib.start + index
					sum += float64(source.Pix[(sourceY*source.Width+x)*bands+band]) * weight
				}
				target[band] = clampByte(sum)
			}
		}
	}
	return out
}

// Resize scales the image to width x height with the requested interpolator.
func Resize(source *Image, width, height int, interpolator core.Interpolator) *Image {
	if source == nil || width <= 0 || height <= 0 {
		return nil
	}
	if width == source.Width && height == source.Height {
		return source.Clone()
	}
	filter := filterFor(interpolator)
	if filter.kind == filterNearest {
		out := New(width, height, source.Bands)
		bands := source.Bands
		for y := 0; y < height; y++ {
			sourceY := int((float64(y)+0.5)*float64(source.Height)/float64(height) - 0.5)
			sourceY = clampInt(sourceY, 0, source.Height-1)
			for x := 0; x < width; x++ {
				sourceX := int((float64(x)+0.5)*float64(source.Width)/float64(width) - 0.5)
				sourceX = clampInt(sourceX, 0, source.Width-1)
				copy(out.Pix[(y*width+x)*bands:(y*width+x)*bands+bands], source.At(sourceX, sourceY))
			}
		}
		return out
	}
	horizontal := source
	if width != source.Width {
		horizontal = resampleHorizontal(source, width, filter)
	}
	if height != horizontal.Height {
		return resampleVertical(horizontal, height, filter)
	}
	if horizontal == source {
		return source.Clone()
	}
	return horizontal
}

// Shrink performs an integral box shrink by hshrink x vshrink. Factors below
// one are clamped to one.
func Shrink(source *Image, hshrink, vshrink float64) *Image {
	if source == nil {
		return nil
	}
	if hshrink < 1 {
		hshrink = 1
	}
	if vshrink < 1 {
		vshrink = 1
	}
	width := int(math.Floor(float64(source.Width) / hshrink))
	height := int(math.Floor(float64(source.Height) / vshrink))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if width == source.Width && height == source.Height {
		return source.Clone()
	}
	out := New(width, height, source.Bands)
	bands := source.Bands
	for y := 0; y < height; y++ {
		y0 := int(math.Floor(float64(y) * vshrink))
		y1 := int(math.Floor(float64(y+1) * vshrink))
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > source.Height {
			y1 = source.Height
		}
		for x := 0; x < width; x++ {
			x0 := int(math.Floor(float64(x) * hshrink))
			x1 := int(math.Floor(float64(x+1) * hshrink))
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > source.Width {
				x1 = source.Width
			}
			count := float64((x1 - x0) * (y1 - y0))
			target := out.At(x, y)
			for band := 0; band < bands; band++ {
				sum := 0.0
				for sy := y0; sy < y1; sy++ {
					for sx := x0; sx < x1; sx++ {
						sum += float64(source.At(sx, sy)[band])
					}
				}
				target[band] = clampByte(sum / count)
			}
		}
	}
	return out
}

// Reduce performs a high-quality reduction by the given horizontal and
// vertical factors.
func Reduce(source *Image, hshrink, vshrink float64) *Image {
	if source == nil {
		return nil
	}
	if hshrink < 1 {
		hshrink = 1
	}
	if vshrink < 1 {
		vshrink = 1
	}
	width := int(math.Round(float64(source.Width) / hshrink))
	height := int(math.Round(float64(source.Height) / vshrink))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return Resize(source, width, height, core.InterpolatorLanczos3)
}

// Zoom replicates pixels by an integral factor.
func Zoom(source *Image, factor int) *Image {
	if source == nil || factor <= 0 {
		return nil
	}
	if factor == 1 {
		return source.Clone()
	}
	out := New(source.Width*factor, source.Height*factor, source.Bands)
	for y := 0; y < source.Height; y++ {
		for x := 0; x < source.Width; x++ {
			pixel := source.At(x, y)
			for dy := 0; dy < factor; dy++ {
				for dx := 0; dx < factor; dx++ {
					copy(out.At(x*factor+dx, y*factor+dy), pixel)
				}
			}
		}
	}
	return out
}
