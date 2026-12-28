package vips

import (
	"image"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/engine"
)

// CompareResult reports the difference between two images.
//
// Metrics are computed in 8-bit sRGB over the RGB channels after grayscale is
// expanded to R=G=B and alpha is composited over CompareOptions.AlphaBackground
// (white by default). The alpha channel itself is not compared separately.
// See Image.Compare for the exact metric definitions.
type CompareResult struct {
	// Width and Height are the dimensions of the compared images and of Diff.
	Width  int
	Height int

	// MAE is the mean absolute error over all compared RGB channel samples
	// (width*height*3 samples), in 0-255 units. Identical images report 0.
	MAE float64
	// RMSE is the root mean squared error over the same RGB channel samples, in
	// 0-255 units. Identical images report 0.
	RMSE float64
	// PSNR is 10*log10(255^2/MSE) in decibels, where MSE = RMSE^2. Identical
	// images (MSE 0) report +Inf. A black-versus-white image reports 0 dB.
	PSNR float64
	// SSIM is the mean luma structural similarity over local 11x11 Gaussian
	// windows (sigma 1.5, normalized, border replication). Luma is
	// 0.299R + 0.587G + 0.114B and C1 = (0.01*255)^2, C2 = (0.03*255)^2.
	// Identical images report 1; the value lies in [-1, 1].
	SSIM float64

	// DiffPixels is the number of pixels where at least one compared RGB
	// channel differs by more than CompareOptions.Threshold.
	DiffPixels int
	// DiffRatio is DiffPixels / (Width*Height), in [0, 1].
	DiffRatio float64
	// DiffBounds is the bounding rectangle of pixels counted in DiffPixels, or
	// the empty rectangle when DiffPixels is 0.
	DiffBounds image.Rectangle

	// Diff is the optional RGBA diff image with the same dimensions as the
	// compared images. Changed pixels (those counted in DiffPixels) are opaque
	// CompareOptions.DiffColor (red by default); unchanged pixels are
	// CompareOptions.DiffBackground when set, otherwise fully transparent.
	// Diff is nil unless CompareOptions.ComputeDiff is true. The caller owns
	// Diff and should Close it when done.
	Diff *Image
}

// Compare decodes two encoded images with the same load options and compares
// them. The decoded handles are released before Compare returns, so only
// CompareResult.Diff (when requested) retains an image handle. See
// Image.Compare for metrics, channel handling and error conditions.
func Compare(first, second []byte, opts CompareOptions, loadOpts ...LoadOption) (*CompareResult, error) {
	result, err := engine.CompareBuffers(first, second, opts, loadOpts...)
	if err != nil {
		return nil, err
	}
	return wrapCompareResult(result), nil
}

// Compare computes comparison metrics between the receiver and other. The
// images must have the same dimensions; otherwise ErrCompareSizeMismatch is
// returned without cropping or padding. A nil or closed receiver/other returns
// ErrClosed. Threshold values outside 0-255 return ErrInvalidOption.
//
// Comparison is performed in 8-bit sRGB RGB. Grayscale images are expanded to
// R=G=B. Images with alpha are composited over CompareOptions.AlphaBackground
// (white when nil) with round((channel*alpha + background*(255-alpha))/255);
// the alpha channel itself is not compared separately, so visually equal
// composites compare equal. Input images are never mutated and may be compared
// concurrently.
//
// MAE, RMSE and PSNR are computed over all width*height*3 RGB channel samples
// in row-major order: MAE is the mean absolute difference, RMSE is the square
// root of the mean squared difference and PSNR is 10*log10(255^2/MSE), with
// +Inf when MSE is 0. SSIM is the mean single-scale luma SSIM using 11x11
// Gaussian windows (sigma 1.5, normalized, border replication) and
// 0.299R + 0.587G + 0.114B luma, with C1 = (0.01*255)^2 and C2 = (0.03*255)^2;
// identical images report 1 and values stay in [-1, 1].
//
// A pixel is counted in DiffPixels when the largest absolute difference across
// its compared RGB channels is greater than CompareOptions.Threshold. When
// CompareOptions.ComputeDiff is true, result.Diff is a new RGBA image with
// changed pixels drawn opaque in DiffColor (red by default) and unchanged
// pixels drawn in DiffBackground (transparent by default); the caller must
// Close it.
func (i *Image) Compare(other *Image, opts CompareOptions) (*CompareResult, error) {
	if i == nil || i.inner == nil {
		return nil, core.NewError("compare", "", core.ErrClosed)
	}
	if other == nil || other.inner == nil {
		return nil, core.NewError("compare", "", core.ErrClosed)
	}
	result, err := i.inner.Compare(other.inner, opts)
	if err != nil {
		return nil, err
	}
	return wrapCompareResult(result), nil
}

func wrapCompareResult(result *engine.CompareResult) *CompareResult {
	out := &CompareResult{
		Width:      result.Width,
		Height:     result.Height,
		MAE:        result.MAE,
		RMSE:       result.RMSE,
		PSNR:       result.PSNR,
		SSIM:       result.SSIM,
		DiffPixels: result.DiffPixels,
		DiffRatio:  result.DiffRatio,
		DiffBounds: result.DiffBounds,
	}
	if result.Diff != nil {
		out.Diff = wrapImage(result.Diff)
	}
	return out
}
