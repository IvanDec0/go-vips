package vips_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func compareAlmostEqual(a, b float64) bool {
	if math.IsInf(a, 1) && math.IsInf(b, 1) {
		return true
	}
	if math.IsNaN(a) || math.IsNaN(b) {
		return false
	}
	scale := math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
	return math.Abs(a-b) <= 1e-9*scale
}

func compareOpenGoImage(t *testing.T, source image.Image) *vips.Image {
	t.Helper()
	img, err := vips.OpenGoImage(source)
	if err != nil {
		t.Fatalf("open go image: %v", err)
	}
	t.Cleanup(func() { _ = img.Close() })
	return img
}

func compareSolidNRGBA(width, height int, r, g, b, a uint8) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return canvas
}

func compareNextByte(state *uint32) uint8 {
	*state ^= *state << 13
	*state ^= *state >> 17
	*state ^= *state << 5
	return uint8(*state)
}

func comparePatternNRGBA(width, height int, seed uint32) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	state := seed
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{
				R: compareNextByte(&state),
				G: compareNextByte(&state),
				B: compareNextByte(&state),
				A: 255,
			})
		}
	}
	return canvas
}

func compareEncodePNG(t *testing.T, source image.Image) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func compareDiffNRGBA(t *testing.T, img *vips.Image) (*image.NRGBA, []byte) {
	t.Helper()
	source, err := img.ToGoImage()
	if err != nil {
		t.Fatalf("diff to go image: %v", err)
	}
	nrgba, ok := source.(*image.NRGBA)
	if !ok {
		t.Fatalf("diff image type = %T, want *image.NRGBA", source)
	}
	return nrgba, append([]byte(nil), nrgba.Pix...)
}

func comparePixelAt(img *image.NRGBA, x, y int) color.NRGBA {
	offset := y*img.Stride + x*4
	return color.NRGBA{
		R: img.Pix[offset],
		G: img.Pix[offset+1],
		B: img.Pix[offset+2],
		A: img.Pix[offset+3],
	}
}

func compareResultsEqual(want, got *vips.CompareResult) error {
	if want == nil || got == nil {
		return fmt.Errorf("nil result: want=%v got=%v", want, got)
	}
	if want.Width != got.Width || want.Height != got.Height {
		return fmt.Errorf("dimensions = %dx%d, want %dx%d", got.Width, got.Height, want.Width, want.Height)
	}
	if want.MAE != got.MAE || want.RMSE != got.RMSE || want.PSNR != got.PSNR || want.SSIM != got.SSIM {
		return fmt.Errorf("metrics = (%v,%v,%v,%v), want (%v,%v,%v,%v)",
			got.MAE, got.RMSE, got.PSNR, got.SSIM, want.MAE, want.RMSE, want.PSNR, want.SSIM)
	}
	if want.DiffPixels != got.DiffPixels || want.DiffRatio != got.DiffRatio || want.DiffBounds != got.DiffBounds {
		return fmt.Errorf("diff summary = (%d,%v,%v), want (%d,%v,%v)",
			got.DiffPixels, got.DiffRatio, got.DiffBounds,
			want.DiffPixels, want.DiffRatio, want.DiffBounds)
	}
	return nil
}

func TestCompareIdentical(t *testing.T) {
	source := comparePatternNRGBA(32, 24, 0x12345678)
	first := compareOpenGoImage(t, source)
	second := compareOpenGoImage(t, source)

	result, err := first.Compare(second, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if result.Width != 32 || result.Height != 24 {
		t.Fatalf("dimensions = %dx%d, want 32x24", result.Width, result.Height)
	}
	if result.MAE != 0 || result.RMSE != 0 {
		t.Fatalf("MAE/RMSE = %v/%v, want 0/0", result.MAE, result.RMSE)
	}
	if !math.IsInf(result.PSNR, 1) {
		t.Fatalf("PSNR = %v, want +Inf", result.PSNR)
	}
	if result.SSIM != 1 {
		t.Fatalf("SSIM = %v, want 1", result.SSIM)
	}
	if result.DiffPixels != 0 || result.DiffRatio != 0 || !result.DiffBounds.Empty() {
		t.Fatalf("diff summary = pixels %d ratio %v bounds %v, want zero/zero/empty",
			result.DiffPixels, result.DiffRatio, result.DiffBounds)
	}
	if result.Diff != nil {
		t.Fatalf("unexpected diff image when ComputeDiff is false")
	}

	withDiff, err := first.Compare(second, vips.CompareOptions{ComputeDiff: true})
	if err != nil {
		t.Fatalf("compare with diff: %v", err)
	}
	if withDiff.Diff == nil {
		t.Fatal("expected diff image")
	}
	if withDiff.Diff.Width() != 32 || withDiff.Diff.Height() != 24 {
		t.Fatalf("diff dimensions = %dx%d, want 32x24", withDiff.Diff.Width(), withDiff.Diff.Height())
	}
	if withDiff.Diff.Bands() != 4 || !withDiff.Diff.HasAlpha() {
		t.Fatalf("diff bands/alpha = %d/%v, want 4/true", withDiff.Diff.Bands(), withDiff.Diff.HasAlpha())
	}
	diffImage, _ := compareDiffNRGBA(t, withDiff.Diff)
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			if pixel := comparePixelAt(diffImage, x, y); pixel != (color.NRGBA{}) {
				t.Fatalf("diff pixel (%d,%d) = %v, want transparent", x, y, pixel)
			}
		}
	}
	if err := withDiff.Diff.Close(); err != nil {
		t.Fatalf("close diff: %v", err)
	}
	if err := withDiff.Diff.Close(); err != nil {
		t.Fatalf("second close diff: %v", err)
	}
	if !withDiff.Diff.Closed() {
		t.Fatal("diff image should be closed")
	}

	self, err := first.Compare(first, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("self compare: %v", err)
	}
	if self.MAE != 0 || self.RMSE != 0 || !math.IsInf(self.PSNR, 1) || self.SSIM != 1 || self.DiffPixels != 0 {
		t.Fatalf("self compare metrics = %+v, want identical", self)
	}
}

func TestCompareSinglePixelDiff(t *testing.T) {
	base := compareSolidNRGBA(16, 16, 0, 0, 0, 255)
	changedCanvas := compareSolidNRGBA(16, 16, 0, 0, 0, 255)
	changedCanvas.SetNRGBA(3, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	first := compareOpenGoImage(t, base)
	second := compareOpenGoImage(t, changedCanvas)

	result, err := first.Compare(second, vips.CompareOptions{ComputeDiff: true})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if result.Diff != nil {
		defer result.Diff.Close()
	}
	if result.Diff == nil {
		t.Fatal("expected diff image")
	}

	const samples = 16 * 16 * 3
	wantMAE := 255.0 / samples
	wantMSE := 65025.0 / samples
	wantRMSE := math.Sqrt(wantMSE)
	wantPSNR := 10 * math.Log10(65025.0/wantMSE)
	if !compareAlmostEqual(result.MAE, wantMAE) {
		t.Fatalf("MAE = %v, want %v", result.MAE, wantMAE)
	}
	if !compareAlmostEqual(result.RMSE, wantRMSE) {
		t.Fatalf("RMSE = %v, want %v", result.RMSE, wantRMSE)
	}
	if !compareAlmostEqual(result.PSNR, wantPSNR) {
		t.Fatalf("PSNR = %v, want %v", result.PSNR, wantPSNR)
	}
	if result.DiffPixels != 1 {
		t.Fatalf("DiffPixels = %d, want 1", result.DiffPixels)
	}
	if result.DiffRatio != 1.0/256.0 {
		t.Fatalf("DiffRatio = %v, want %v", result.DiffRatio, 1.0/256.0)
	}
	wantBounds := image.Rect(3, 4, 4, 5)
	if result.DiffBounds != wantBounds {
		t.Fatalf("DiffBounds = %v, want %v", result.DiffBounds, wantBounds)
	}

	diffImage, _ := compareDiffNRGBA(t, result.Diff)
	opaque := 0
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			pixel := comparePixelAt(diffImage, x, y)
			if x == 3 && y == 4 {
				if pixel != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
					t.Fatalf("changed diff pixel = %v, want opaque red", pixel)
				}
				opaque++
				continue
			}
			if pixel != (color.NRGBA{}) {
				t.Fatalf("unchanged diff pixel (%d,%d) = %v, want transparent", x, y, pixel)
			}
		}
	}
	if opaque != 1 {
		t.Fatalf("opaque diff pixels = %d, want 1", opaque)
	}
}

func TestCompareThresholdAndDiffColors(t *testing.T) {
	base := compareSolidNRGBA(8, 8, 0, 0, 0, 255)
	changed := compareSolidNRGBA(8, 8, 0, 0, 0, 255)
	changed.SetNRGBA(1, 1, color.NRGBA{R: 5, G: 5, B: 5, A: 255})
	changed.SetNRGBA(2, 2, color.NRGBA{R: 10, G: 10, B: 10, A: 255})
	first := compareOpenGoImage(t, base)
	second := compareOpenGoImage(t, changed)

	cases := []struct {
		name       string
		threshold  int
		wantPixels int
		wantBounds image.Rectangle
	}{
		{name: "zero counts every difference", threshold: 0, wantPixels: 2, wantBounds: image.Rect(1, 1, 3, 3)},
		{name: "below first difference", threshold: 4, wantPixels: 2, wantBounds: image.Rect(1, 1, 3, 3)},
		{name: "equal to first difference excludes it", threshold: 5, wantPixels: 1, wantBounds: image.Rect(2, 2, 3, 3)},
		{name: "between differences", threshold: 6, wantPixels: 1, wantBounds: image.Rect(2, 2, 3, 3)},
		{name: "equal to second difference excludes it", threshold: 10, wantPixels: 0, wantBounds: image.Rectangle{}},
		{name: "max threshold excludes all", threshold: 255, wantPixels: 0, wantBounds: image.Rectangle{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := first.Compare(second, vips.CompareOptions{Threshold: tc.threshold})
			if err != nil {
				t.Fatalf("compare: %v", err)
			}
			if result.Diff != nil {
				t.Fatal("unexpected diff image")
			}
			if result.DiffPixels != tc.wantPixels {
				t.Fatalf("DiffPixels = %d, want %d", result.DiffPixels, tc.wantPixels)
			}
			wantRatio := float64(tc.wantPixels) / 64.0
			if result.DiffRatio != wantRatio {
				t.Fatalf("DiffRatio = %v, want %v", result.DiffRatio, wantRatio)
			}
			if result.DiffBounds != tc.wantBounds {
				t.Fatalf("DiffBounds = %v, want %v", result.DiffBounds, tc.wantBounds)
			}
			if tc.wantPixels == 0 && !result.DiffBounds.Empty() {
				t.Fatalf("DiffBounds should be empty, got %v", result.DiffBounds)
			}
		})
	}

	for _, threshold := range []int{-1, 256} {
		result, err := first.Compare(second, vips.CompareOptions{Threshold: threshold})
		if !errors.Is(err, vips.ErrInvalidOption) {
			t.Fatalf("threshold %d error = %v, want ErrInvalidOption", threshold, err)
		}
		if result != nil {
			t.Fatalf("threshold %d returned non-nil result", threshold)
		}
	}

	green := vips.Color{R: 0, G: 255, B: 0}
	background := vips.Color{R: 10, G: 20, B: 30}
	result, err := first.Compare(second, vips.CompareOptions{
		Threshold:      5,
		ComputeDiff:    true,
		DiffColor:      &green,
		DiffBackground: &background,
	})
	if err != nil {
		t.Fatalf("compare with colors: %v", err)
	}
	if result.Diff == nil {
		t.Fatal("expected diff image")
	}
	defer result.Diff.Close()
	diffImage, _ := compareDiffNRGBA(t, result.Diff)
	if got := comparePixelAt(diffImage, 2, 2); got != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("changed diff pixel = %v, want opaque green", got)
	}
	if got := comparePixelAt(diffImage, 1, 1); got != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("sub-threshold diff pixel = %v, want opaque background", got)
	}
	if got := comparePixelAt(diffImage, 0, 0); got != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("unchanged diff pixel = %v, want opaque background", got)
	}

	patternA := compareOpenGoImage(t, comparePatternNRGBA(12, 12, 7))
	same := compareOpenGoImage(t, comparePatternNRGBA(12, 12, 7))
	allUnchanged, err := patternA.Compare(same, vips.CompareOptions{
		ComputeDiff:    true,
		DiffBackground: &background,
	})
	if err != nil {
		t.Fatalf("compare background diff: %v", err)
	}
	if allUnchanged.Diff == nil {
		t.Fatal("expected diff image")
	}
	defer allUnchanged.Diff.Close()
	backgroundDiff, _ := compareDiffNRGBA(t, allUnchanged.Diff)
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			if got := comparePixelAt(backgroundDiff, x, y); got != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
				t.Fatalf("unchanged diff pixel (%d,%d) = %v, want background", x, y, got)
			}
		}
	}
}

func TestCompareInverted(t *testing.T) {
	black := compareOpenGoImage(t, compareSolidNRGBA(8, 8, 0, 0, 0, 255))
	white := compareOpenGoImage(t, compareSolidNRGBA(8, 8, 255, 255, 255, 255))

	result, err := black.Compare(white, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if result.MAE != 255 {
		t.Fatalf("MAE = %v, want 255", result.MAE)
	}
	if result.RMSE != 255 {
		t.Fatalf("RMSE = %v, want 255", result.RMSE)
	}
	if !compareAlmostEqual(result.PSNR, 0) {
		t.Fatalf("PSNR = %v, want 0", result.PSNR)
	}
	wantSSIM := (0.01 * 255.0 * 0.01 * 255.0) / (255.0*255.0 + 0.01*255.0*0.01*255.0)
	if !compareAlmostEqual(result.SSIM, wantSSIM) {
		t.Fatalf("SSIM = %v, want %v", result.SSIM, wantSSIM)
	}
	if result.DiffPixels != 64 || result.DiffRatio != 1 {
		t.Fatalf("DiffPixels/DiffRatio = %d/%v, want 64/1", result.DiffPixels, result.DiffRatio)
	}
	if result.DiffBounds != image.Rect(0, 0, 8, 8) {
		t.Fatalf("DiffBounds = %v, want full image", result.DiffBounds)
	}

	checker := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	inverted := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			value := uint8(0)
			if (x+y)%2 == 1 {
				value = 255
			}
			checker.SetNRGBA(x, y, color.NRGBA{R: value, G: value, B: value, A: 255})
			inverted.SetNRGBA(x, y, color.NRGBA{R: 255 - value, G: 255 - value, B: 255 - value, A: 255})
		}
	}
	checkerImg := compareOpenGoImage(t, checker)
	invertedImg := compareOpenGoImage(t, inverted)
	patternResult, err := checkerImg.Compare(invertedImg, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("compare checker: %v", err)
	}
	if patternResult.SSIM >= 0 || patternResult.SSIM < -1 {
		t.Fatalf("inverted checkerboard SSIM = %v, want value in [-1, 0)", patternResult.SSIM)
	}
}

func TestCompareNoisyImage(t *testing.T) {
	const width, height = 64, 64
	baseCanvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	noisyCanvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	heavyCanvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	state := uint32(0x12345678)
	noiseState := uint32(0x9E3779B9)
	heavyState := uint32(0x85EBCA6B)
	clamp := func(value int) uint8 {
		if value < 0 {
			return 0
		}
		if value > 255 {
			return 255
		}
		return uint8(value)
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, g, b := compareNextByte(&state), compareNextByte(&state), compareNextByte(&state)
			baseCanvas.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
			nr := int(compareNextByte(&noiseState)%21) - 10
			ng := int(compareNextByte(&noiseState)%21) - 10
			nb := int(compareNextByte(&noiseState)%21) - 10
			noisyCanvas.SetNRGBA(x, y, color.NRGBA{
				R: clamp(int(r) + nr),
				G: clamp(int(g) + ng),
				B: clamp(int(b) + nb),
				A: 255,
			})
			hr := int(compareNextByte(&heavyState)%121) - 60
			hg := int(compareNextByte(&heavyState)%121) - 60
			hb := int(compareNextByte(&heavyState)%121) - 60
			heavyCanvas.SetNRGBA(x, y, color.NRGBA{
				R: clamp(int(r) + hr),
				G: clamp(int(g) + hg),
				B: clamp(int(b) + hb),
				A: 255,
			})
		}
	}
	base := compareOpenGoImage(t, baseCanvas)
	noisy := compareOpenGoImage(t, noisyCanvas)
	heavy := compareOpenGoImage(t, heavyCanvas)

	result, err := base.Compare(noisy, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("compare noisy: %v", err)
	}
	if result.PSNR < 28 || result.PSNR > 36 {
		t.Fatalf("noisy PSNR = %v, want in (28, 36)", result.PSNR)
	}
	if result.SSIM <= 0.85 || result.SSIM >= 1 {
		t.Fatalf("noisy SSIM = %v, want in (0.85, 1)", result.SSIM)
	}
	if result.MAE <= 3 || result.MAE >= 8 {
		t.Fatalf("noisy MAE = %v, want in (3, 8)", result.MAE)
	}
	if result.DiffPixels == 0 {
		t.Fatal("expected differing pixels in noisy comparison")
	}
	wantRatio := float64(result.DiffPixels) / (width * height)
	if result.DiffRatio != wantRatio {
		t.Fatalf("DiffRatio = %v, want %v", result.DiffRatio, wantRatio)
	}
	if result.DiffBounds.Empty() || !result.DiffBounds.In(image.Rect(0, 0, width, height)) {
		t.Fatalf("DiffBounds = %v, want non-empty inside image", result.DiffBounds)
	}
	if result.RMSE <= 0 {
		t.Fatalf("RMSE = %v, want positive", result.RMSE)
	}
	wantPSNR := 10 * math.Log10(255.0*255.0/(result.RMSE*result.RMSE))
	if !compareAlmostEqual(result.PSNR, wantPSNR) {
		t.Fatalf("PSNR = %v, want %v from RMSE", result.PSNR, wantPSNR)
	}

	heavyResult, err := base.Compare(heavy, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("compare heavy noise: %v", err)
	}
	if heavyResult.PSNR >= result.PSNR {
		t.Fatalf("heavy noise PSNR %v should be lower than mild noise PSNR %v", heavyResult.PSNR, result.PSNR)
	}
	if heavyResult.SSIM >= result.SSIM {
		t.Fatalf("heavy noise SSIM %v should be lower than mild noise SSIM %v", heavyResult.SSIM, result.SSIM)
	}
}

func TestCompareGrayRGBAndAlpha(t *testing.T) {
	t.Run("gray expands to rgb", func(t *testing.T) {
		const width, height = 16, 12
		grayCanvas := image.NewGray(image.Rect(0, 0, width, height))
		rgbCanvas := image.NewNRGBA(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				value := uint8((x*13 + y*7) % 256)
				grayCanvas.SetGray(x, y, color.Gray{Y: value})
				rgbCanvas.SetNRGBA(x, y, color.NRGBA{R: value, G: value, B: value, A: 255})
			}
		}
		grayImg := compareOpenGoImage(t, grayCanvas)
		rgbImg := compareOpenGoImage(t, rgbCanvas)
		if grayImg.Bands() != 1 {
			t.Fatalf("gray bands = %d, want 1", grayImg.Bands())
		}
		if rgbImg.Bands() != 3 {
			t.Fatalf("rgb bands = %d, want 3", rgbImg.Bands())
		}
		result, err := grayImg.Compare(rgbImg, vips.CompareOptions{})
		if err != nil {
			t.Fatalf("compare: %v", err)
		}
		if result.MAE != 0 || result.RMSE != 0 || !math.IsInf(result.PSNR, 1) || result.SSIM != 1 {
			t.Fatalf("gray vs rgb metrics = %+v, want identical", result)
		}
		if result.DiffPixels != 0 || !result.DiffBounds.Empty() {
			t.Fatalf("gray vs rgb diff = %d %v, want none", result.DiffPixels, result.DiffBounds)
		}
	})

	t.Run("transparent composites over background", func(t *testing.T) {
		transparent := compareOpenGoImage(t, compareSolidNRGBA(8, 8, 0, 0, 0, 0))
		white := compareOpenGoImage(t, compareSolidNRGBA(8, 8, 255, 255, 255, 255))
		black := compareOpenGoImage(t, compareSolidNRGBA(8, 8, 0, 0, 0, 255))
		if transparent.Bands() != 4 {
			t.Fatalf("transparent bands = %d, want 4", transparent.Bands())
		}
		if white.Bands() != 3 || black.Bands() != 3 {
			t.Fatalf("opaque bands = %d/%d, want 3/3", white.Bands(), black.Bands())
		}

		defaultEqual, err := transparent.Compare(white, vips.CompareOptions{})
		if err != nil {
			t.Fatalf("compare transparent vs white: %v", err)
		}
		if defaultEqual.MAE != 0 || !math.IsInf(defaultEqual.PSNR, 1) || defaultEqual.SSIM != 1 || defaultEqual.DiffPixels != 0 {
			t.Fatalf("transparent vs white on default background = %+v, want identical", defaultEqual)
		}

		defaultDifferent, err := transparent.Compare(black, vips.CompareOptions{})
		if err != nil {
			t.Fatalf("compare transparent vs black: %v", err)
		}
		if defaultDifferent.MAE != 255 || defaultDifferent.RMSE != 255 || !compareAlmostEqual(defaultDifferent.PSNR, 0) {
			t.Fatalf("transparent vs black metrics = %+v, want full error", defaultDifferent)
		}
		if defaultDifferent.DiffPixels != 64 || defaultDifferent.DiffBounds != image.Rect(0, 0, 8, 8) {
			t.Fatalf("transparent vs black diff = %d %v", defaultDifferent.DiffPixels, defaultDifferent.DiffBounds)
		}

		blackBackground := vips.ColorBlack
		blackEqual, err := transparent.Compare(black, vips.CompareOptions{AlphaBackground: &blackBackground})
		if err != nil {
			t.Fatalf("compare transparent vs black on black: %v", err)
		}
		if blackEqual.MAE != 0 || !math.IsInf(blackEqual.PSNR, 1) || blackEqual.SSIM != 1 || blackEqual.DiffPixels != 0 {
			t.Fatalf("transparent vs black on black background = %+v, want identical", blackEqual)
		}
		whiteDifferent, err := transparent.Compare(white, vips.CompareOptions{AlphaBackground: &blackBackground})
		if err != nil {
			t.Fatalf("compare transparent vs white on black: %v", err)
		}
		if whiteDifferent.DiffPixels != 64 || whiteDifferent.MAE != 255 {
			t.Fatalf("transparent vs white on black = %+v, want full difference", whiteDifferent)
		}
	})

	t.Run("semi transparent blend matches composited rgb", func(t *testing.T) {
		semi := compareOpenGoImage(t, compareSolidNRGBA(4, 4, 100, 150, 200, 128))
		whiteComposite := compareOpenGoImage(t, compareSolidNRGBA(4, 4, 177, 202, 227, 255))
		if semi.Bands() != 4 {
			t.Fatalf("semi-transparent bands = %d, want 4", semi.Bands())
		}
		whiteResult, err := semi.Compare(whiteComposite, vips.CompareOptions{})
		if err != nil {
			t.Fatalf("compare semi vs white composite: %v", err)
		}
		if whiteResult.MAE != 0 || !math.IsInf(whiteResult.PSNR, 1) || whiteResult.SSIM != 1 || whiteResult.DiffPixels != 0 {
			t.Fatalf("semi vs white composite = %+v, want identical", whiteResult)
		}

		customBackground := vips.Color{R: 10, G: 20, B: 30}
		customComposite := compareOpenGoImage(t, compareSolidNRGBA(4, 4, 55, 85, 115, 255))
		customResult, err := semi.Compare(customComposite, vips.CompareOptions{AlphaBackground: &customBackground})
		if err != nil {
			t.Fatalf("compare semi vs custom composite: %v", err)
		}
		if customResult.MAE != 0 || !math.IsInf(customResult.PSNR, 1) || customResult.SSIM != 1 || customResult.DiffPixels != 0 {
			t.Fatalf("semi vs custom composite = %+v, want identical", customResult)
		}
	})
}

func TestCompareSizeMismatch(t *testing.T) {
	base := compareOpenGoImage(t, compareSolidNRGBA(8, 8, 1, 2, 3, 255))
	taller := compareOpenGoImage(t, compareSolidNRGBA(8, 9, 1, 2, 3, 255))
	wider := compareOpenGoImage(t, compareSolidNRGBA(9, 8, 1, 2, 3, 255))

	cases := []struct {
		name  string
		left  *vips.Image
		right *vips.Image
	}{
		{name: "different height", left: base, right: taller},
		{name: "different width", left: base, right: wider},
		{name: "reversed height", left: taller, right: base},
		{name: "reversed width", left: wider, right: base},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, computeDiff := range []bool{false, true} {
				result, err := tc.left.Compare(tc.right, vips.CompareOptions{ComputeDiff: computeDiff})
				if !errors.Is(err, vips.ErrCompareSizeMismatch) {
					t.Fatalf("error = %v, want ErrCompareSizeMismatch", err)
				}
				if result != nil {
					t.Fatalf("result = %+v, want nil on size mismatch", result)
				}
				var vipsErr *vips.Error
				if !errors.As(err, &vipsErr) {
					t.Fatalf("error type = %T, want *vips.Error", err)
				}
			}
		})
	}

	firstBytes := compareEncodePNG(t, compareSolidNRGBA(8, 8, 1, 2, 3, 255))
	secondBytes := compareEncodePNG(t, compareSolidNRGBA(8, 9, 1, 2, 3, 255))
	result, err := vips.Compare(firstBytes, secondBytes, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrCompareSizeMismatch) {
		t.Fatalf("bytes helper error = %v, want ErrCompareSizeMismatch", err)
	}
	if result != nil {
		t.Fatalf("bytes helper result = %+v, want nil", result)
	}
}

func TestCompareClosedAndInvalidInputs(t *testing.T) {
	valid := compareOpenGoImage(t, compareSolidNRGBA(4, 4, 10, 20, 30, 255))
	validBytes := compareEncodePNG(t, compareSolidNRGBA(4, 4, 10, 20, 30, 255))

	var nilImage *vips.Image
	result, err := nilImage.Compare(valid, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrClosed) || result != nil {
		t.Fatalf("nil receiver compare = (%v, %v), want (nil, ErrClosed)", result, err)
	}
	result, err = valid.Compare(nil, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrClosed) || result != nil {
		t.Fatalf("nil other compare = (%v, %v), want (nil, ErrClosed)", result, err)
	}

	other := compareOpenGoImage(t, compareSolidNRGBA(4, 4, 10, 20, 30, 255))
	if err := other.Close(); err != nil {
		t.Fatalf("close other: %v", err)
	}
	result, err = valid.Compare(other, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrClosed) || result != nil {
		t.Fatalf("closed other compare = (%v, %v), want (nil, ErrClosed)", result, err)
	}

	if err := valid.Close(); err != nil {
		t.Fatalf("close receiver: %v", err)
	}
	openAgain := compareOpenGoImage(t, compareSolidNRGBA(4, 4, 10, 20, 30, 255))
	result, err = valid.Compare(openAgain, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrClosed) || result != nil {
		t.Fatalf("closed receiver compare = (%v, %v), want (nil, ErrClosed)", result, err)
	}

	result, err = vips.Compare(nil, validBytes, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrEmptyInput) || result != nil {
		t.Fatalf("empty first buffer = (%v, %v), want (nil, ErrEmptyInput)", result, err)
	}
	result, err = vips.Compare(validBytes, []byte{}, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrEmptyInput) || result != nil {
		t.Fatalf("empty second buffer = (%v, %v), want (nil, ErrEmptyInput)", result, err)
	}
	result, err = vips.Compare(validBytes, []byte{0x01, 0x02, 0x03}, vips.CompareOptions{})
	if !errors.Is(err, vips.ErrUnsupportedFormat) || result != nil {
		t.Fatalf("invalid second buffer = (%v, %v), want (nil, ErrUnsupportedFormat)", result, err)
	}
}

func TestCompareBytesConvenience(t *testing.T) {
	firstCanvas := comparePatternNRGBA(16, 16, 0xCAFEBABE)
	secondCanvas := comparePatternNRGBA(16, 16, 0xCAFEBABE)
	secondCanvas.SetNRGBA(5, 6, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	firstBytes := compareEncodePNG(t, firstCanvas)
	secondBytes := compareEncodePNG(t, secondCanvas)

	byteResult, err := vips.Compare(firstBytes, secondBytes, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("bytes compare: %v", err)
	}
	if byteResult.Diff != nil {
		t.Fatal("unexpected diff image without ComputeDiff")
	}
	first := compareOpenGoImage(t, firstCanvas)
	second := compareOpenGoImage(t, secondCanvas)
	handleResult, err := first.Compare(second, vips.CompareOptions{})
	if err != nil {
		t.Fatalf("handle compare: %v", err)
	}
	if err := compareResultsEqual(handleResult, byteResult); err != nil {
		t.Fatalf("bytes vs handle result: %v", err)
	}

	withDiff, err := vips.Compare(firstBytes, secondBytes, vips.CompareOptions{ComputeDiff: true})
	if err != nil {
		t.Fatalf("bytes compare with diff: %v", err)
	}
	if withDiff.Diff == nil {
		t.Fatal("expected diff image")
	}
	defer withDiff.Diff.Close()
	diffImage, _ := compareDiffNRGBA(t, withDiff.Diff)
	if got := comparePixelAt(diffImage, 5, 6); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("changed pixel = %v, want opaque red", got)
	}
	if got := comparePixelAt(diffImage, 0, 0); got != (color.NRGBA{}) {
		t.Fatalf("unchanged pixel = %v, want transparent", got)
	}
}

func TestCompareDeterminismConcurrencyAndNoMutation(t *testing.T) {
	firstCanvas := comparePatternNRGBA(64, 48, 0x13579BDF)
	secondCanvas := comparePatternNRGBA(64, 48, 0x2468ACE0)
	state := uint32(0x0BADF00D)
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			if compareNextByte(&state)%5 == 0 {
				secondCanvas.SetNRGBA(x, y, color.NRGBA{
					R: compareNextByte(&state),
					G: compareNextByte(&state),
					B: compareNextByte(&state),
					A: 255,
				})
			}
		}
	}
	first := compareOpenGoImage(t, firstCanvas)
	second := compareOpenGoImage(t, secondCanvas)
	firstBefore, err := first.Encode(vips.Options{Type: vips.FormatPNG, StripMetadata: true})
	if err != nil {
		t.Fatalf("encode first before: %v", err)
	}
	secondBefore, err := second.Encode(vips.Options{Type: vips.FormatPNG, StripMetadata: true})
	if err != nil {
		t.Fatalf("encode second before: %v", err)
	}

	opts := vips.CompareOptions{ComputeDiff: true, Threshold: 2}
	baseline, err := first.Compare(second, opts)
	if err != nil {
		t.Fatalf("baseline compare: %v", err)
	}
	if baseline.Diff == nil {
		t.Fatal("expected baseline diff image")
	}
	defer baseline.Diff.Close()
	_, baselineDiffPixels := compareDiffNRGBA(t, baseline.Diff)

	for iteration := 0; iteration < 3; iteration++ {
		result, err := first.Compare(second, opts)
		if err != nil {
			t.Fatalf("iteration %d compare: %v", iteration, err)
		}
		if result.Diff == nil {
			t.Fatalf("iteration %d missing diff image", iteration)
		}
		if err := compareResultsEqual(baseline, result); err != nil {
			t.Fatalf("iteration %d result mismatch: %v", iteration, err)
		}
		_, diffPixels := compareDiffNRGBA(t, result.Diff)
		if !bytes.Equal(baselineDiffPixels, diffPixels) {
			t.Fatalf("iteration %d diff pixels changed", iteration)
		}
		if err := result.Diff.Close(); err != nil {
			t.Fatalf("iteration %d close diff: %v", iteration, err)
		}
	}

	const workers = 8
	results := make([]*vips.CompareResult, workers)
	errs := make([]error, workers)
	diffErr := make([]error, workers)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			result, err := first.Compare(second, opts)
			if err != nil {
				errs[index] = err
				return
			}
			results[index] = result
			if err := compareResultsEqual(baseline, result); err != nil {
				errs[index] = err
				return
			}
			if result.Diff == nil {
				errs[index] = fmt.Errorf("missing concurrent diff image")
				return
			}
			source, err := result.Diff.ToGoImage()
			if err != nil {
				errs[index] = err
				return
			}
			nrgba, ok := source.(*image.NRGBA)
			if !ok {
				errs[index] = fmt.Errorf("diff type %T", source)
				return
			}
			if !bytes.Equal(baselineDiffPixels, nrgba.Pix) {
				errs[index] = fmt.Errorf("concurrent diff pixels changed")
				return
			}
			diffErr[index] = result.Diff.Close()
		}(worker)
	}
	wg.Wait()
	for worker := 0; worker < workers; worker++ {
		if errs[worker] != nil {
			t.Fatalf("worker %d: %v", worker, errs[worker])
		}
		if diffErr[worker] != nil {
			t.Fatalf("worker %d close diff: %v", worker, diffErr[worker])
		}
	}

	firstAfter, err := first.Encode(vips.Options{Type: vips.FormatPNG, StripMetadata: true})
	if err != nil {
		t.Fatalf("encode first after: %v", err)
	}
	secondAfter, err := second.Encode(vips.Options{Type: vips.FormatPNG, StripMetadata: true})
	if err != nil {
		t.Fatalf("encode second after: %v", err)
	}
	if !bytes.Equal(firstBefore, firstAfter) {
		t.Fatal("first input pixels changed after comparisons")
	}
	if !bytes.Equal(secondBefore, secondAfter) {
		t.Fatal("second input pixels changed after comparisons")
	}
}

func TestCompareMetricRangesAndSymmetry(t *testing.T) {
	const width, height = 24, 24
	for seed := uint32(1); seed <= 12; seed++ {
		first := compareOpenGoImage(t, comparePatternNRGBA(width, height, seed*0x9E3779B9))
		second := compareOpenGoImage(t, comparePatternNRGBA(width, height, seed*0x85EBCA6B+7))
		result, err := first.Compare(second, vips.CompareOptions{})
		if err != nil {
			t.Fatalf("seed %d compare: %v", seed, err)
		}
		if result.MAE < 0 || result.MAE > 255 {
			t.Fatalf("seed %d MAE = %v, want [0,255]", seed, result.MAE)
		}
		if result.RMSE < 0 || result.RMSE > 255 {
			t.Fatalf("seed %d RMSE = %v, want [0,255]", seed, result.RMSE)
		}
		if result.PSNR < 0 || math.IsNaN(result.PSNR) {
			t.Fatalf("seed %d PSNR = %v, want >= 0", seed, result.PSNR)
		}
		if result.SSIM < -1 || result.SSIM > 1 || math.IsNaN(result.SSIM) {
			t.Fatalf("seed %d SSIM = %v, want [-1,1]", seed, result.SSIM)
		}
		wantRatio := float64(result.DiffPixels) / (width * height)
		if result.DiffRatio != wantRatio || result.DiffRatio < 0 || result.DiffRatio > 1 {
			t.Fatalf("seed %d DiffRatio = %v, want %v", seed, result.DiffRatio, wantRatio)
		}
		if result.DiffPixels == 0 {
			if !result.DiffBounds.Empty() {
				t.Fatalf("seed %d empty diff has bounds %v", seed, result.DiffBounds)
			}
		} else {
			if result.DiffBounds.Empty() || !result.DiffBounds.In(image.Rect(0, 0, width, height)) {
				t.Fatalf("seed %d bounds = %v, want inside image", seed, result.DiffBounds)
			}
		}
		if !math.IsInf(result.PSNR, 1) && result.RMSE > 0 {
			wantPSNR := 10 * math.Log10(255.0*255.0/(result.RMSE*result.RMSE))
			if !compareAlmostEqual(result.PSNR, wantPSNR) {
				t.Fatalf("seed %d PSNR = %v, want %v", seed, result.PSNR, wantPSNR)
			}
		}

		reverse, err := second.Compare(first, vips.CompareOptions{})
		if err != nil {
			t.Fatalf("seed %d reverse compare: %v", seed, err)
		}
		if !compareAlmostEqual(result.MAE, reverse.MAE) ||
			!compareAlmostEqual(result.RMSE, reverse.RMSE) ||
			!compareAlmostEqual(result.PSNR, reverse.PSNR) ||
			!compareAlmostEqual(result.SSIM, reverse.SSIM) {
			t.Fatalf("seed %d asymmetric metrics: forward %+v reverse %+v", seed, result, reverse)
		}
		if result.DiffPixels != reverse.DiffPixels || result.DiffBounds != reverse.DiffBounds {
			t.Fatalf("seed %d asymmetric diff: forward %+v reverse %+v", seed, result, reverse)
		}
	}
}
