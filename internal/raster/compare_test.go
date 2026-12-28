package raster

import (
	"errors"
	"math"
	"testing"

	"github.com/IvanDec0/go-vips/internal/core"
)

func TestCompareValidation(t *testing.T) {
	base := New(2, 2, 3)
	other := New(2, 2, 3)

	result, err := Compare(nil, other, core.CompareOptions{})
	if !errors.Is(err, core.ErrClosed) || result != nil {
		t.Fatalf("nil first = (%v, %v), want (nil, ErrClosed)", result, err)
	}
	result, err = Compare(base, nil, core.CompareOptions{})
	if !errors.Is(err, core.ErrClosed) || result != nil {
		t.Fatalf("nil second = (%v, %v), want (nil, ErrClosed)", result, err)
	}

	empty := New(0, 2, 3)
	result, err = Compare(empty, empty, core.CompareOptions{})
	if !errors.Is(err, core.ErrInvalidOption) || result != nil {
		t.Fatalf("empty image = (%v, %v), want (nil, ErrInvalidOption)", result, err)
	}

	mismatch := New(2, 3, 3)
	result, err = Compare(base, mismatch, core.CompareOptions{})
	if !errors.Is(err, core.ErrCompareSizeMismatch) || result != nil {
		t.Fatalf("mismatch = (%v, %v), want (nil, ErrCompareSizeMismatch)", result, err)
	}

	result, err = Compare(base, other, core.CompareOptions{Threshold: -1})
	if !errors.Is(err, core.ErrInvalidOption) || result != nil {
		t.Fatalf("negative threshold = (%v, %v), want (nil, ErrInvalidOption)", result, err)
	}
	result, err = Compare(base, other, core.CompareOptions{Threshold: 256})
	if !errors.Is(err, core.ErrInvalidOption) || result != nil {
		t.Fatalf("high threshold = (%v, %v), want (nil, ErrInvalidOption)", result, err)
	}

	truncated := New(2, 2, 3)
	truncated.Pix = truncated.Pix[:len(truncated.Pix)-1]
	result, err = Compare(truncated, other, core.CompareOptions{})
	if !errors.Is(err, core.ErrInvalidOption) || result != nil {
		t.Fatalf("truncated buffer = (%v, %v), want (nil, ErrInvalidOption)", result, err)
	}
}

func TestCompareGrayAlphaCompositing(t *testing.T) {
	grayAlpha := New(1, 1, 2)
	grayAlpha.Pix[0] = 100
	grayAlpha.Pix[1] = 128

	whiteBackground := New(1, 1, 3)
	whiteBackground.Pix[0], whiteBackground.Pix[1], whiteBackground.Pix[2] = 177, 177, 177
	result, err := Compare(grayAlpha, whiteBackground, core.CompareOptions{})
	if err != nil {
		t.Fatalf("compare white background: %v", err)
	}
	if result.MAE != 0 || result.RMSE != 0 || !math.IsInf(result.PSNR, 1) || result.SSIM != 1 || result.DiffPixels != 0 {
		t.Fatalf("white background result = %+v, want identical", result)
	}

	blackBackground := New(1, 1, 3)
	blackBackground.Pix[0], blackBackground.Pix[1], blackBackground.Pix[2] = 50, 50, 50
	black := core.ColorBlack
	result, err = Compare(grayAlpha, blackBackground, core.CompareOptions{AlphaBackground: &black})
	if err != nil {
		t.Fatalf("compare black background: %v", err)
	}
	if result.MAE != 0 || result.RMSE != 0 || !math.IsInf(result.PSNR, 1) || result.SSIM != 1 || result.DiffPixels != 0 {
		t.Fatalf("black background result = %+v, want identical", result)
	}
}

func TestCompareSymmetricAndBounded(t *testing.T) {
	first := New(12, 10, 3)
	second := New(12, 10, 3)
	state := uint32(0xABCDEF01)
	next := func() uint8 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return uint8(state)
	}
	for index := range first.Pix {
		first.Pix[index] = next()
		second.Pix[index] = next()
	}
	forward, err := Compare(first, second, core.CompareOptions{ComputeDiff: true})
	if err != nil {
		t.Fatalf("forward: %v", err)
	}
	reverse, err := Compare(second, first, core.CompareOptions{ComputeDiff: true})
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	if math.Abs(forward.MAE-reverse.MAE) > 1e-12 ||
		math.Abs(forward.RMSE-reverse.RMSE) > 1e-12 ||
		math.Abs(forward.PSNR-reverse.PSNR) > 1e-12 ||
		math.Abs(forward.SSIM-reverse.SSIM) > 1e-12 {
		t.Fatalf("asymmetric metrics: forward %+v reverse %+v", forward, reverse)
	}
	if forward.SSIM < -1 || forward.SSIM > 1 {
		t.Fatalf("SSIM = %v, want in [-1,1]", forward.SSIM)
	}
	if forward.DiffPixels != reverse.DiffPixels || forward.DiffBounds != reverse.DiffBounds {
		t.Fatalf("asymmetric diff summary")
	}
	for index := range forward.Diff.Pix {
		if forward.Diff.Pix[index] != reverse.Diff.Pix[index] {
			t.Fatalf("asymmetric diff pixels at %d", index)
		}
	}
}

func referenceSSIM(first, second *Image) float64 {
	const radius = 5
	const sigma = 1.5
	var window [2*radius + 1]float64
	sum := 0.0
	for offset := -radius; offset <= radius; offset++ {
		weight := math.Exp(-float64(offset*offset) / (2 * sigma * sigma))
		window[offset+radius] = weight
		sum += weight
	}
	for index := range window {
		window[index] /= sum
	}
	lumaA := make([]float64, first.Width*first.Height)
	lumaB := make([]float64, second.Width*second.Height)
	for index := 0; index < first.Width*first.Height; index++ {
		base := index * 3
		lumaA[index] = 0.299*float64(first.Pix[base]) +
			0.587*float64(first.Pix[base+1]) +
			0.114*float64(first.Pix[base+2])
		lumaB[index] = 0.299*float64(second.Pix[base]) +
			0.587*float64(second.Pix[base+1]) +
			0.114*float64(second.Pix[base+2])
	}
	const c1 = (0.01 * 255.0) * (0.01 * 255.0)
	const c2 = (0.03 * 255.0) * (0.03 * 255.0)
	clamp := func(value, limit int) int {
		if value < 0 {
			return 0
		}
		if value >= limit {
			return limit - 1
		}
		return value
	}
	total := 0.0
	for y := 0; y < first.Height; y++ {
		for x := 0; x < first.Width; x++ {
			var ma, mb, maa, mbb, mab float64
			for dy := -radius; dy <= radius; dy++ {
				sy := clamp(y+dy, first.Height)
				wy := window[dy+radius]
				for dx := -radius; dx <= radius; dx++ {
					sx := clamp(x+dx, first.Width)
					weight := wy * window[dx+radius]
					a := lumaA[sy*first.Width+sx]
					b := lumaB[sy*first.Width+sx]
					ma += weight * a
					mb += weight * b
					maa += weight * a * a
					mbb += weight * b * b
					mab += weight * a * b
				}
			}
			va := maa - ma*ma
			if va < 0 {
				va = 0
			}
			vb := mbb - mb*mb
			if vb < 0 {
				vb = 0
			}
			cov := mab - ma*mb
			if va == 0 || vb == 0 {
				cov = 0
			}
			total += ((2*ma*mb + c1) * (2*cov + c2)) /
				((ma*ma + mb*mb + c1) * (va + vb + c2))
		}
	}
	return total / float64(first.Width*first.Height)
}

func TestCompareSSIMMatchesBruteForce(t *testing.T) {
	sizes := [][2]int{{1, 1}, {3, 5}, {7, 14}, {13, 9}, {22, 18}}
	for _, size := range sizes {
		width, height := size[0], size[1]
		first := New(width, height, 3)
		second := New(width, height, 3)
		state := uint32(0x10203040 + width*100 + height)
		next := func() uint8 {
			state ^= state << 13
			state ^= state >> 17
			state ^= state << 5
			return uint8(state)
		}
		for index := range first.Pix {
			first.Pix[index] = next()
			second.Pix[index] = next()
		}
		result, err := Compare(first, second, core.CompareOptions{})
		if err != nil {
			t.Fatalf("%dx%d compare: %v", width, height, err)
		}
		want := referenceSSIM(first, second)
		if math.Abs(result.SSIM-want) > 1e-9 {
			t.Fatalf("%dx%d SSIM = %v, want %v (brute force)", width, height, result.SSIM, want)
		}
	}
}
