package raster

import (
	"fmt"
	"image"
	"math"

	"github.com/IvanDec0/go-vips/internal/core"
)

const (
	// SSIM uses an 11x11 Gaussian window with sigma 1.5 and border replication.
	ssimRadius   = 5
	ssimSize     = ssimRadius*2 + 1
	ssimChannels = 5
	ssimSigma    = 1.5
	ssimC1       = (0.01 * 255.0) * (0.01 * 255.0)
	ssimC2       = (0.03 * 255.0) * (0.03 * 255.0)
)

var ssimWindow = func() [ssimSize]float64 {
	var window [ssimSize]float64
	sum := 0.0
	for offset := -ssimRadius; offset <= ssimRadius; offset++ {
		weight := math.Exp(-float64(offset*offset) / (2 * ssimSigma * ssimSigma))
		window[offset+ssimRadius] = weight
		sum += weight
	}
	for index := range window {
		window[index] /= sum
	}
	return window
}()

// CompareResult holds the metrics and optional diff image produced by Compare.
type CompareResult struct {
	Width      int
	Height     int
	MAE        float64
	RMSE       float64
	PSNR       float64
	SSIM       float64
	DiffPixels int
	DiffRatio  float64
	DiffBounds image.Rectangle
	Diff       *Image
}

// Compare computes pixel comparison metrics for two same-sized images.
//
// Both images are interpreted in 8-bit sRGB RGB: grayscale is expanded to
// R=G=B and alpha is composited over opts.AlphaBackground (white when nil)
// using round((channel*alpha + background*(255-alpha))/255). The alpha channel
// itself is not compared separately. MAE, RMSE and PSNR are computed over the
// three canonical RGB channel samples per pixel; SSIM is computed on luma
// 0.299R + 0.587G + 0.114B with 11x11 Gaussian windows (sigma 1.5, border
// replication). The source buffers are never mutated.
func Compare(a, b *Image, opts core.CompareOptions) (*CompareResult, error) {
	if a == nil || b == nil {
		return nil, core.NewError("compare", "", core.ErrClosed)
	}
	if opts.Threshold < 0 || opts.Threshold > 255 {
		return nil, core.NewError("compare", "threshold must be between 0 and 255", core.ErrInvalidOption)
	}
	if a.Width <= 0 || a.Height <= 0 || b.Width <= 0 || b.Height <= 0 {
		return nil, core.NewError("compare", "image dimensions must be positive", core.ErrInvalidOption)
	}
	if a.Width != b.Width || a.Height != b.Height {
		return nil, core.NewError("compare",
			fmt.Sprintf("image dimensions differ: %dx%d vs %dx%d", a.Width, a.Height, b.Width, b.Height),
			core.ErrCompareSizeMismatch)
	}
	if !validCompareBuffer(a) || !validCompareBuffer(b) {
		return nil, core.NewError("compare", "image pixel buffer is invalid", core.ErrInvalidOption)
	}

	width, height := a.Width, a.Height
	background := [3]uint8{255, 255, 255}
	if opts.AlphaBackground != nil {
		background = [3]uint8{opts.AlphaBackground.R, opts.AlphaBackground.G, opts.AlphaBackground.B}
	}
	diffColor := [3]uint8{255, 0, 0}
	if opts.DiffColor != nil {
		diffColor = [3]uint8{opts.DiffColor.R, opts.DiffColor.G, opts.DiffColor.B}
	}

	var diff *Image
	if opts.ComputeDiff {
		diff = New(width, height, 4)
		if opts.DiffBackground != nil {
			fillOpaqueRGB(diff, opts.DiffBackground.R, opts.DiffBackground.G, opts.DiffBackground.B)
		}
	}

	rawA := make([]uint8, width*3)
	rawB := make([]uint8, width*3)
	lumaA := make([]float64, width)
	lumaB := make([]float64, width)
	ssimRing := make([]float64, ssimSize*width*ssimChannels)

	var sumAbs uint64
	var sumSq uint64
	diffPixels := 0
	minX, minY := width, height
	maxX, maxY := -1, -1
	ssimSum := 0.0

	for y := 0; y < height; y++ {
		fillCompareRow(rawA, a, y, background)
		fillCompareRow(rawB, b, y, background)
		for x := 0; x < width; x++ {
			offset := x * 3
			ar, ag, ab := rawA[offset], rawA[offset+1], rawA[offset+2]
			br, bg, bb := rawB[offset], rawB[offset+1], rawB[offset+2]
			dr := absDiffInt(ar, br)
			dg := absDiffInt(ag, bg)
			db := absDiffInt(ab, bb)
			sumAbs += uint64(dr + dg + db)
			sumSq += uint64(dr*dr + dg*dg + db*db)

			maxDiff := dr
			if dg > maxDiff {
				maxDiff = dg
			}
			if db > maxDiff {
				maxDiff = db
			}
			if maxDiff > opts.Threshold {
				diffPixels++
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
				if diff != nil {
					target := (y*width + x) * 4
					diff.Pix[target] = diffColor[0]
					diff.Pix[target+1] = diffColor[1]
					diff.Pix[target+2] = diffColor[2]
					diff.Pix[target+3] = 255
				}
			}

			lumaA[x] = 0.299*float64(ar) + 0.587*float64(ag) + 0.114*float64(ab)
			lumaB[x] = 0.299*float64(br) + 0.587*float64(bg) + 0.114*float64(bb)
		}
		horizontalSSIM(ssimRing, lumaA, lumaB, y%ssimSize, width)
		if y >= ssimRadius {
			ssimSum += verticalSSIM(ssimRing, width, height, y-ssimRadius)
		}
	}
	firstTail := height - ssimRadius
	if firstTail < 0 {
		firstTail = 0
	}
	for outY := firstTail; outY < height; outY++ {
		ssimSum += verticalSSIM(ssimRing, width, height, outY)
	}

	samples := float64(width) * float64(height) * 3
	mae := float64(sumAbs) / samples
	mse := float64(sumSq) / samples
	rmse := math.Sqrt(mse)
	psnr := math.Inf(1)
	if sumSq > 0 {
		psnr = 10 * math.Log10((255.0*255.0)/mse)
	}
	ssim := ssimSum / float64(width*height)

	result := &CompareResult{
		Width:      width,
		Height:     height,
		MAE:        mae,
		RMSE:       rmse,
		PSNR:       psnr,
		SSIM:       ssim,
		DiffPixels: diffPixels,
		DiffRatio:  float64(diffPixels) / float64(width*height),
		Diff:       diff,
	}
	if diffPixels > 0 {
		result.DiffBounds = image.Rect(minX, minY, maxX+1, maxY+1)
	}
	return result, nil
}

func validCompareBuffer(im *Image) bool {
	if im.Bands < 1 || im.Bands > 4 {
		return false
	}
	return len(im.Pix) >= im.Width*im.Height*im.Bands
}

func fillOpaqueRGB(target *Image, r, g, b uint8) {
	for offset := 0; offset < len(target.Pix); offset += target.Bands {
		target.Pix[offset] = r
		target.Pix[offset+1] = g
		target.Pix[offset+2] = b
		if target.Bands == 4 {
			target.Pix[offset+3] = 255
		}
	}
}

func blendChannel(value, background, alpha uint8) uint8 {
	switch alpha {
	case 255:
		return value
	case 0:
		return background
	default:
		return uint8((int(value)*int(alpha) + int(background)*(255-int(alpha)) + 127) / 255)
	}
}

func fillCompareRow(dst []uint8, im *Image, y int, background [3]uint8) {
	width := im.Width
	switch im.Bands {
	case 1:
		row := im.Pix[y*width : (y+1)*width]
		for x, value := range row {
			offset := x * 3
			dst[offset] = value
			dst[offset+1] = value
			dst[offset+2] = value
		}
	case 2:
		row := im.Pix[y*width*2 : (y+1)*width*2]
		for x := 0; x < width; x++ {
			value := row[x*2]
			alpha := row[x*2+1]
			offset := x * 3
			dst[offset] = blendChannel(value, background[0], alpha)
			dst[offset+1] = blendChannel(value, background[1], alpha)
			dst[offset+2] = blendChannel(value, background[2], alpha)
		}
	case 3:
		copy(dst, im.Pix[y*width*3:(y+1)*width*3])
	case 4:
		row := im.Pix[y*width*4 : (y+1)*width*4]
		for x := 0; x < width; x++ {
			source := x * 4
			target := x * 3
			alpha := row[source+3]
			dst[target] = blendChannel(row[source], background[0], alpha)
			dst[target+1] = blendChannel(row[source+1], background[1], alpha)
			dst[target+2] = blendChannel(row[source+2], background[2], alpha)
		}
	}
}

func absDiffInt(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func horizontalSSIM(ring []float64, lumaA, lumaB []float64, slot, width int) {
	row := ring[slot*width*ssimChannels:]
	for x := 0; x < width; x++ {
		var sa, sb, saa, sbb, sab float64
		for k := 0; k < ssimSize; k++ {
			sx := x + k - ssimRadius
			if sx < 0 {
				sx = 0
			} else if sx >= width {
				sx = width - 1
			}
			weight := ssimWindow[k]
			a := lumaA[sx]
			b := lumaB[sx]
			sa += weight * a
			sb += weight * b
			saa += weight * a * a
			sbb += weight * b * b
			sab += weight * a * b
		}
		offset := x * ssimChannels
		row[offset] = sa
		row[offset+1] = sb
		row[offset+2] = saa
		row[offset+3] = sbb
		row[offset+4] = sab
	}
}

func verticalSSIM(ring []float64, width, height, outY int) float64 {
	total := 0.0
	for x := 0; x < width; x++ {
		var ma, mb, maa, mbb, mab float64
		for k := 0; k < ssimSize; k++ {
			sy := outY + k - ssimRadius
			if sy < 0 {
				sy = 0
			} else if sy >= height {
				sy = height - 1
			}
			row := ring[(sy%ssimSize)*width*ssimChannels:]
			offset := x * ssimChannels
			weight := ssimWindow[k]
			ma += weight * row[offset]
			mb += weight * row[offset+1]
			maa += weight * row[offset+2]
			mbb += weight * row[offset+3]
			mab += weight * row[offset+4]
		}
		varianceA := maa - ma*ma
		if varianceA < 0 {
			varianceA = 0
		}
		varianceB := mbb - mb*mb
		if varianceB < 0 {
			varianceB = 0
		}
		covariance := mab - ma*mb
		if varianceA == 0 || varianceB == 0 {
			// A constant window has zero covariance; clearing it also removes
			// floating-point residue so identical images score exactly 1.
			covariance = 0
		}
		numerator := (2*ma*mb + ssimC1) * (2*covariance + ssimC2)
		denominator := (ma*ma + mb*mb + ssimC1) * (varianceA + varianceB + ssimC2)
		total += numerator / denominator
	}
	return total
}
