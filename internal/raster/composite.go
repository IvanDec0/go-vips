package raster

import (
	"math"

	"github.com/IvanDec0/go-vips/internal/core"
)

const maxBands = 4

func unpremultiply(out, in []float64, alpha float64, bands int) {
	for band := 0; band < bands; band++ {
		if alpha > 0 {
			out[band] = in[band] / alpha
		} else {
			out[band] = 0
		}
	}
}

func blendLum(c []float64) float64 {
	return 0.3*c[0] + 0.59*c[1] + 0.11*c[2]
}

func blendMin3(a, b, c float64) float64 {
	return math.Min(math.Min(a, b), c)
}

func blendMax3(a, b, c float64) float64 {
	return math.Max(math.Max(a, b), c)
}

func blendSat(c []float64) float64 {
	return blendMax3(c[0], c[1], c[2]) - blendMin3(c[0], c[1], c[2])
}

func blendClipColor(c []float64) {
	l := blendLum(c)
	n := blendMin3(c[0], c[1], c[2])
	x := blendMax3(c[0], c[1], c[2])
	if n < 0 {
		t := l - n
		for i := 0; i < 3; i++ {
			if t > 0 {
				c[i] = l + (c[i]-l)*l/t
			} else {
				c[i] = 0
			}
		}
	}
	if x > 1 {
		t := x - l
		for i := 0; i < 3; i++ {
			if t > 0 {
				c[i] = l + (c[i]-l)*(1-l)/t
			} else {
				c[i] = 1
			}
		}
	}
}

func blendSetLum(c []float64, l float64) {
	d := l - blendLum(c)
	for i := 0; i < 3; i++ {
		c[i] += d
	}
	blendClipColor(c)
}

func blendSetSat(c []float64, s float64) {
	n := blendMin3(c[0], c[1], c[2])
	x := blendMax3(c[0], c[1], c[2])
	if x > n {
		for i := 0; i < 3; i++ {
			switch c[i] {
			case x:
				c[i] = s
			case n:
				c[i] = 0
			default:
				c[i] = (c[i] - n) * s / (x - n)
			}
		}
	} else {
		c[0], c[1], c[2] = 0, 0, 0
	}
}

// blendPixel applies libvips' composite formula. A is the source (overlay)
// pixel, B is the accumulated destination in premultiplied form. bands is the
// colour band count (1 or 3); alpha is at index bands.
func blendPixel(mode core.BlendMode, A, B []float64, bands int, aA float64) {
	aB := B[bands]
	var aR float64
	f := make([]float64, bands)
	switch mode {
	case core.BlendClear:
		aR = 0
		for b := 0; b < bands; b++ {
			B[b] = 0
		}
	case core.BlendSource:
		aR = aA
		for b := 0; b < bands; b++ {
			B[b] = A[b]
		}
	case core.BlendOver:
		aR = aA + aB*(1-aA)
		t1 := 1 - aA
		for b := 0; b < bands; b++ {
			B[b] = A[b] + t1*B[b]
		}
	case core.BlendIn:
		aR = aA * aB
		if aA != 0 {
			for b := 0; b < bands; b++ {
				B[b] = A[b] * aR / aA
			}
		}
	case core.BlendOut:
		aR = aA * (1 - aB)
		if aA != 0 {
			for b := 0; b < bands; b++ {
				B[b] = A[b] * aR / aA
			}
		}
	case core.BlendAtop:
		aR = aB
		t1 := 1 - aA
		for b := 0; b < bands; b++ {
			B[b] = A[b] + t1*B[b]
		}
	case core.BlendDest:
		aR = aB
	case core.BlendDestOver:
		aR = aB + aA*(1-aB)
		t1 := 1 - aB
		for b := 0; b < bands; b++ {
			B[b] = B[b] + t1*A[b]
		}
	case core.BlendDestIn:
		aR = aA * aB
		if aB != 0 {
			for b := 0; b < bands; b++ {
				B[b] *= aR / aB
			}
		}
	case core.BlendDestOut:
		aR = (1 - aA) * aB
		if aB != 0 {
			for b := 0; b < bands; b++ {
				B[b] *= aR / aB
			}
		}
	case core.BlendDestAtop:
		aR = aA
		t1 := 1 - aB
		for b := 0; b < bands; b++ {
			B[b] = t1*A[b] + B[b]
		}
	case core.BlendXor:
		aR = aA + aB - 2*aA*aB
		t1, t2 := 1-aB, 1-aA
		for b := 0; b < bands; b++ {
			B[b] = t1*A[b] + t2*B[b]
		}
	case core.BlendAdd:
		aR = math.Min(1, aA+aB)
		for b := 0; b < bands; b++ {
			B[b] = A[b] + B[b]
		}
	case core.BlendSaturate:
		aR = math.Min(1, aA+aB)
		t1 := math.Min(aA, 1-aB)
		for b := 0; b < bands; b++ {
			B[b] = t1*A[b] + B[b]
		}
	default:
		aR = aA + aB*(1-aA)
		As := make([]float64, bands)
		Bb := make([]float64, bands)
		unpremultiply(As, A, aA, bands)
		unpremultiply(Bb, B, aB, bands)
		switch mode {
		case core.BlendMultiply:
			for b := 0; b < bands; b++ {
				f[b] = As[b] * Bb[b]
			}
		case core.BlendScreen:
			for b := 0; b < bands; b++ {
				f[b] = As[b] + Bb[b] - As[b]*Bb[b]
			}
		case core.BlendOverlay:
			for b := 0; b < bands; b++ {
				if Bb[b] <= 0.5 {
					f[b] = 2 * As[b] * Bb[b]
				} else {
					f[b] = 1 - 2*(1-As[b])*(1-Bb[b])
				}
			}
		case core.BlendDarken:
			for b := 0; b < bands; b++ {
				f[b] = math.Min(As[b], Bb[b])
			}
		case core.BlendLighten:
			for b := 0; b < bands; b++ {
				f[b] = math.Max(As[b], Bb[b])
			}
		case core.BlendColourDodge:
			for b := 0; b < bands; b++ {
				switch {
				case Bb[b] <= 0:
					f[b] = 0
				case As[b] < 1:
					f[b] = math.Min(1, Bb[b]/(1-As[b]))
				default:
					f[b] = 1
				}
			}
		case core.BlendColourBurn:
			for b := 0; b < bands; b++ {
				switch {
				case Bb[b] >= 1:
					f[b] = 1
				case As[b] > 0:
					f[b] = 1 - math.Min(1, (1-Bb[b])/As[b])
				default:
					f[b] = 0
				}
			}
		case core.BlendHardLight:
			for b := 0; b < bands; b++ {
				if As[b] <= 0.5 {
					f[b] = 2 * As[b] * Bb[b]
				} else {
					f[b] = 1 - 2*(1-As[b])*(1-Bb[b])
				}
			}
		case core.BlendSoftLight:
			for b := 0; b < bands; b++ {
				var g float64
				if Bb[b] <= 0.25 {
					g = ((16*Bb[b]-12)*Bb[b] + 4) * Bb[b]
				} else {
					g = math.Sqrt(Bb[b])
				}
				if As[b] <= 0.5 {
					f[b] = Bb[b] - (1-2*As[b])*Bb[b]*(1-Bb[b])
				} else {
					f[b] = Bb[b] + (2*As[b]-1)*(g-Bb[b])
				}
			}
		case core.BlendDifference:
			for b := 0; b < bands; b++ {
				f[b] = math.Abs(Bb[b] - As[b])
			}
		case core.BlendExclusion:
			for b := 0; b < bands; b++ {
				f[b] = As[b] + Bb[b] - 2*As[b]*Bb[b]
			}
		case core.BlendHue, core.BlendSaturation, core.BlendColour, core.BlendLuminosity:
			colorBands := minInt(bands, 3)
			switch mode {
			case core.BlendHue:
				copy(f[:colorBands], As[:colorBands])
				if colorBands == 3 {
					blendSetSat(f, blendSat(Bb))
					blendSetLum(f, blendLum(Bb))
				}
			case core.BlendSaturation:
				copy(f[:colorBands], Bb[:colorBands])
				if colorBands == 3 {
					blendSetSat(f, blendSat(As))
					blendSetLum(f, blendLum(Bb))
				}
			case core.BlendColour:
				copy(f[:colorBands], As[:colorBands])
				if colorBands == 3 {
					blendSetLum(f, blendLum(Bb))
				}
			case core.BlendLuminosity:
				copy(f[:colorBands], Bb[:colorBands])
				if colorBands == 3 {
					blendSetLum(f, blendLum(As))
				}
			}
			for b := colorBands; b < bands; b++ {
				f[b] = As[b]
			}
		default:
			for b := 0; b < bands; b++ {
				f[b] = 0
			}
		}
		t1, t2, t3 := 1-aB, 1-aA, aA*aB
		for b := 0; b < bands; b++ {
			B[b] = t1*A[b] + t2*B[b] + t3*f[b]
		}
	}
	B[bands] = aR
}

// Composite composites overlay over base at x, y using mode and opacity
// (0..1; zero selects 1). The output size is the base size. When either
// image has alpha, or opacity is less than one, the output has four bands;
// otherwise it has three.
func Composite(base, overlay *Image, x, y int, mode core.BlendMode, opacity float64) *Image {
	if base == nil || overlay == nil {
		return nil
	}
	if opacity == 0 {
		opacity = 1
	}
	outputAlpha := base.HasAlpha() || overlay.HasAlpha() || opacity < 1
	bands := 3
	if outputAlpha {
		bands = 4
	}
	baseImage := base
	if outputAlpha {
		baseImage = base.ToRGBA()
	} else {
		baseImage = base.ToRGB()
	}
	overlayImage := overlay
	if outputAlpha {
		overlayImage = overlay.ToRGBA()
	} else {
		overlayImage = overlay.ToRGB()
	}
	out := New(baseImage.Width, baseImage.Height, bands)
	copy(out.Pix, baseImage.Pix)
	for oy := 0; oy < overlayImage.Height; oy++ {
		ty := y + oy
		if ty < 0 || ty >= out.Height {
			continue
		}
		for ox := 0; ox < overlayImage.Width; ox++ {
			tx := x + ox
			if tx < 0 || tx >= out.Width {
				continue
			}
			overPixel := overlayImage.At(ox, oy)
			basePixel := out.At(tx, ty)
			var A [maxBands + 1]float64
			var B [maxBands + 1]float64
			for b := 0; b < 3; b++ {
				A[b] = float64(overPixel[b]) / 255
				B[b] = float64(basePixel[b]) / 255
			}
			aA := opacity
			if outputAlpha {
				aA *= float64(overPixel[3]) / 255
			}
			aB := 1.0
			if outputAlpha {
				aB = float64(basePixel[3]) / 255
			}
			for b := 0; b < 3; b++ {
				A[b] *= aA
				B[b] *= aB
			}
			A[3] = aA
			B[3] = aB
			blendPixel(mode, A[:], B[:], 3, aA)
			aR := B[3]
			for b := 0; b < 3; b++ {
				if aR > 0 {
					basePixel[b] = clampByte(B[b] / aR * 255)
				} else {
					basePixel[b] = 0
				}
			}
			if outputAlpha {
				basePixel[3] = clampByte(aR * 255)
			}
		}
	}
	return out
}
