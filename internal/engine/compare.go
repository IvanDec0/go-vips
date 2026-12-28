package engine

import (
	"image"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

// CompareResult holds the metrics and optional diff image handle produced by
// Image.Compare.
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

// Compare computes comparison metrics for two decoded images. It returns
// ErrCompareSizeMismatch when the dimensions differ and ErrClosed when either
// handle is closed or nil.
func (i *Image) Compare(other *Image, opts core.CompareOptions) (*CompareResult, error) {
	base, err := i.snapshot("compare")
	if err != nil {
		return nil, err
	}
	if other == nil {
		return nil, core.NewError("compare", "", core.ErrClosed)
	}
	compareTo, err := other.snapshot("compare")
	if err != nil {
		return nil, err
	}
	stats, err := raster.Compare(base, compareTo, opts)
	if err != nil {
		return nil, err
	}
	result := &CompareResult{
		Width:      stats.Width,
		Height:     stats.Height,
		MAE:        stats.MAE,
		RMSE:       stats.RMSE,
		PSNR:       stats.PSNR,
		SSIM:       stats.SSIM,
		DiffPixels: stats.DiffPixels,
		DiffRatio:  stats.DiffRatio,
		DiffBounds: stats.DiffBounds,
	}
	if stats.Diff != nil {
		meta := core.ImageMetadata{
			Size:        core.Size{Width: stats.Diff.Width, Height: stats.Diff.Height},
			Channels:    stats.Diff.Bands,
			Alpha:       stats.Diff.HasAlpha(),
			Type:        core.FormatPNG.String(),
			Format:      core.FormatPNG,
			Space:       "srgb",
			Colourspace: "srgb",
			Pages:       1,
			PageHeight:  stats.Diff.Height,
			DensityX:    72,
			DensityY:    72,
			Loader:      "compare-diff",
		}
		result.Diff = newImage(stats.Diff, core.FormatPNG, "compare-diff", meta, map[string]codec.Field{})
	}
	return result, nil
}

// CompareBuffers decodes two encoded images and compares them. Both buffers
// are decoded with the same load options; the decoded handles are released
// before returning, while a requested diff image remains owned by the result.
func CompareBuffers(first, second []byte, opts core.CompareOptions, loadOpts ...core.LoadOption) (*CompareResult, error) {
	a, err := OpenBuffer(first, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	b, err := OpenBuffer(second, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	return a.Compare(b, opts)
}
