package engine

import (
	"image"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

// OpenGoImage converts a Go image.Image into an engine image. PNG is the
// default output format when encoding without an explicit Options.Type.
func OpenGoImage(source image.Image) (*Image, error) {
	if source == nil {
		return nil, core.NewError("open go image", "image is nil", core.ErrInvalidOption)
	}
	rasterImage := raster.FromGoImage(source)
	if rasterImage == nil {
		return nil, core.NewError("open go image", "image has empty bounds", core.ErrInvalidOption)
	}
	space := "srgb"
	if rasterImage.IsGray() {
		space = "b-w"
	}
	meta := core.ImageMetadata{
		Size:        core.Size{Width: rasterImage.Width, Height: rasterImage.Height},
		Channels:    rasterImage.Bands,
		Alpha:       rasterImage.HasAlpha(),
		Type:        core.FormatPNG.String(),
		Format:      core.FormatPNG,
		Space:       space,
		Colourspace: space,
		Pages:       1,
		PageHeight:  rasterImage.Height,
		DensityX:    72,
		DensityY:    72,
		Loader:      "go-image",
	}
	return newImage(rasterImage, core.FormatPNG, "go-image", meta, map[string]codec.Field{}), nil
}

// EncodeGoImage converts a Go image.Image and encodes it with opts. When
// opts.Type is zero, PNG is used.
func EncodeGoImage(source image.Image, opts core.Options) ([]byte, error) {
	if opts.Type == core.FormatUnknown {
		opts.Type = core.FormatPNG
	}
	handle, err := OpenGoImage(source)
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	return handle.Encode(opts)
}

// Decode decodes bytes, applies the transform options and returns a Go
// image.Image in 8-bit sRGB space.
func Decode(data []byte, opts core.Options, loadOpts ...core.LoadOption) (image.Image, error) {
	handle, err := OpenBuffer(data, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	transformed, err := handle.Transform(opts)
	if err != nil {
		return nil, err
	}
	defer transformed.Close()
	return transformed.ToGoImage()
}

// ToGoImage converts the image into an 8-bit Go image.Image without an encode
// round-trip.
func (i *Image) ToGoImage() (image.Image, error) {
	img, err := i.snapshot("to go image")
	if err != nil {
		return nil, err
	}
	out := img.ToGoImage()
	if out == nil {
		return nil, core.NewError("to go image", "image has no pixels", nil)
	}
	return out, nil
}
