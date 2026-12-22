package engine

import (
	"strings"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

// Modulate adjusts brightness, saturation and hue in LCh colour space.
func (i *Image) Modulate(brightness, saturation, hue float64) (*Image, error) {
	if brightness < 0 || saturation < 0 {
		return nil, core.NewError("modulate", "brightness and saturation cannot be negative", core.ErrInvalidOption)
	}
	img, meta, format, loader, fields, err := i.snapshotAll("modulate")
	if err != nil {
		return nil, err
	}
	out := raster.Modulate(img, brightness, saturation, hue)
	if out == nil {
		return nil, core.NewError("modulate", "modulate failed", nil)
	}
	meta.Size = core.Size{Width: out.Width, Height: out.Height}
	meta.Channels = out.Bands
	meta.Alpha = out.HasAlpha()
	if out.IsGray() {
		meta.Space, meta.Colourspace = "b-w", "b-w"
	} else {
		meta.Space, meta.Colourspace = "srgb", "srgb"
	}
	return newImage(out, format, loader, meta, fields), nil
}

// Equalize applies histogram equalisation.
func (i *Image) Equalize() (*Image, error) {
	img, meta, format, loader, fields, err := i.snapshotAll("equalize")
	if err != nil {
		return nil, err
	}
	out := raster.Equalize(img)
	return newImage(out, format, loader, meta, fields), nil
}

// Median applies a median filter with the given window size.
func (i *Image) Median(size int) (*Image, error) {
	if size <= 0 {
		return nil, core.NewError("median", "window size must be positive", core.ErrInvalidOption)
	}
	img, meta, format, loader, fields, err := i.snapshotAll("median")
	if err != nil {
		return nil, err
	}
	out := raster.Median(img, size)
	if out == nil {
		return nil, core.NewError("median", "median filter failed", core.ErrInvalidOption)
	}
	return newImage(out, format, loader, meta, fields), nil
}

func normalizeOpacity(opacity float64) (float64, error) {
	if opacity == 0 {
		return 1, nil
	}
	if opacity < 0 || opacity > 1 {
		return 0, core.NewError("composite", "opacity must be between 0 and 1", core.ErrInvalidOption)
	}
	return opacity, nil
}

func validateBlendMode(mode core.BlendMode) error {
	if mode < core.BlendOver || mode > core.BlendLuminosity {
		return core.NewError("composite", "invalid blend mode", core.ErrInvalidOption)
	}
	return nil
}

// Composite composites overlay over the receiver at x, y.
func (i *Image) Composite(overlay *Image, x, y int, opts core.CompositeOptions) (*Image, error) {
	opacity, err := normalizeOpacity(opts.Opacity)
	if err != nil {
		return nil, err
	}
	if err := validateBlendMode(opts.BlendMode); err != nil {
		return nil, err
	}
	base, meta, format, loader, fields, err := i.snapshotAll("composite")
	if err != nil {
		return nil, err
	}
	if overlay == nil {
		return nil, core.NewError("composite", "", core.ErrClosed)
	}
	over, err := overlay.snapshot("composite")
	if err != nil {
		return nil, err
	}
	out := raster.Composite(base, over, x, y, opts.BlendMode, opacity)
	if out == nil {
		return nil, core.NewError("composite", "composite failed", core.ErrInvalidOption)
	}
	meta.Size = core.Size{Width: out.Width, Height: out.Height}
	meta.Channels = out.Bands
	meta.Alpha = out.HasAlpha()
	if out.IsGray() {
		meta.Space, meta.Colourspace = "b-w", "b-w"
	} else {
		meta.Space, meta.Colourspace = "srgb", "srgb"
	}
	return newImage(out, format, loader, meta, fields), nil
}

// CompositeGravity composites overlay over the receiver using a gravity
// position. GravitySmart is treated as centre placement.
func (i *Image) CompositeGravity(overlay *Image, gravity core.Gravity, opts core.CompositeOptions) (*Image, error) {
	baseWidth, baseHeight := i.Width(), i.Height()
	if overlay == nil {
		return nil, core.NewError("composite", "", core.ErrClosed)
	}
	overlayWidth, overlayHeight := overlay.Width(), overlay.Height()
	x, y := 0, 0
	switch gravity {
	case core.GravityNorth:
		x = (baseWidth - overlayWidth) / 2
	case core.GravityEast:
		x = baseWidth - overlayWidth
		y = (baseHeight - overlayHeight) / 2
	case core.GravitySouth:
		x = (baseWidth - overlayWidth) / 2
		y = baseHeight - overlayHeight
	case core.GravityWest:
		y = (baseHeight - overlayHeight) / 2
	default:
		x = (baseWidth - overlayWidth) / 2
		y = (baseHeight - overlayHeight) / 2
	}
	return i.Composite(overlay, x, y, opts)
}

// Join joins other to the receiver horizontally or vertically.
func (i *Image) Join(other *Image, opts core.JoinOptions) (*Image, error) {
	if opts.Shim < 0 {
		return nil, core.NewError("join", "shim cannot be negative", core.ErrInvalidOption)
	}
	base, meta, format, loader, fields, err := i.snapshotAll("join")
	if err != nil {
		return nil, err
	}
	if other == nil {
		return nil, core.NewError("join", "", core.ErrClosed)
	}
	second, err := other.snapshot("join")
	if err != nil {
		return nil, err
	}
	if base.Bands != second.Bands {
		base = base.ToColorBands()
		second = second.ToColorBands()
	}
	if base.Bands != second.Bands {
		if base.Bands == 3 && second.Bands == 4 {
			base = base.AddAlpha()
		} else if base.Bands == 4 && second.Bands == 3 {
			second = second.AddAlpha()
		}
	}
	if base.Bands != second.Bands {
		return nil, core.NewError("join", "images must have matching band counts", core.ErrInvalidOption)
	}
	out := raster.Join(base, second, opts)
	if out == nil {
		return nil, core.NewError("join", "join failed", core.ErrInvalidOption)
	}
	meta.Size = core.Size{Width: out.Width, Height: out.Height}
	meta.Channels = out.Bands
	meta.Alpha = out.HasAlpha()
	if out.IsGray() {
		meta.Space, meta.Colourspace = "b-w", "b-w"
	} else {
		meta.Space, meta.Colourspace = "srgb", "srgb"
	}
	return newImage(out, format, loader, meta, fields), nil
}

// TextImage renders text into a transparent RGBA image with the requested
// colour applied using the built-in bitmap font.
func TextImage(text string, opts core.TextOptions) (*Image, error) {
	if strings.TrimSpace(text) == "" {
		return nil, core.NewError("text", "text is empty", core.ErrInvalidOption)
	}
	if opts.Width < 0 || opts.Height < 0 || opts.DPI < 0 || opts.Spacing < 0 {
		return nil, core.NewError("text", "text dimensions, DPI and spacing cannot be negative", core.ErrInvalidOption)
	}
	if opts.Align < core.AlignLow || opts.Align > core.AlignHigh {
		return nil, core.NewError("text", "invalid align value", core.ErrInvalidOption)
	}
	if opts.Wrap < core.TextWrapWord || opts.Wrap > core.TextWrapNone {
		return nil, core.NewError("text", "invalid wrap value", core.ErrInvalidOption)
	}
	out := raster.TextImage(text, opts)
	if out == nil {
		return nil, core.NewError("text", "text rendering failed", nil)
	}
	meta := core.ImageMetadata{
		Size:        core.Size{Width: out.Width, Height: out.Height},
		Channels:    out.Bands,
		Alpha:       true,
		Type:        core.FormatPNG.String(),
		Format:      core.FormatPNG,
		Space:       "srgb",
		Colourspace: "srgb",
		Pages:       1,
		PageHeight:  out.Height,
		DensityX:    72,
		DensityY:    72,
		Loader:      "text",
	}
	return newImage(out, core.FormatPNG, "text", meta, map[string]codec.Field{}), nil
}

// DrawText renders text and composites it over the receiver at x, y.
func (i *Image) DrawText(text string, x, y int, opts core.TextOptions) (*Image, error) {
	textImage, err := TextImage(text, opts)
	if err != nil {
		return nil, err
	}
	defer textImage.Close()
	return i.Composite(textImage, x, y, core.CompositeOptions{BlendMode: core.BlendOver})
}
