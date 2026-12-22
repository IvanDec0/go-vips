package engine

import (
	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

func (i *Image) snapshotAll(op string) (*raster.Image, core.ImageMetadata, core.Format, string, map[string]codec.Field, error) {
	if i == nil {
		return nil, core.ImageMetadata{}, core.FormatUnknown, "", nil, core.NewError(op, "", core.ErrClosed)
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return nil, core.ImageMetadata{}, core.FormatUnknown, "", nil, core.NewError(op, "", core.ErrClosed)
	}
	fields := make(map[string]codec.Field, len(i.fields))
	for key, value := range i.fields {
		fields[key] = value
	}
	return i.img, i.meta, i.format, i.loader, fields, nil
}

// Encode applies the full decode-transform-encode pipeline to an opened image
// using opts and returns encoded bytes. The Image remains usable.
func (i *Image) Encode(opts core.Options) ([]byte, error) {
	img, meta, format, _, fields, err := i.snapshotAll("encode")
	if err != nil {
		return nil, err
	}
	transformed, resolved, err := transformPipeline(img, meta.Orientation, format, opts)
	if err != nil {
		return nil, err
	}
	if orientationCleared(meta.Orientation, opts) {
		delete(fields, "orientation")
		delete(fields, "exif-ifd0-Orientation")
	}
	return encodeNative(transformed, format, resolved, fields)
}

func orientationCleared(orientation int, opts core.Options) bool {
	if opts.Rotate != 0 || opts.RotateDegrees != 0 || opts.Flip || opts.Flop {
		return true
	}
	return !opts.NoAutoRotate && orientation > 1 && orientation <= 8
}

// Process is an alias for Encode kept for callers migrating from bimg.
func (i *Image) Process(opts core.Options) ([]byte, error) {
	return i.Encode(opts)
}

// Transform runs the orientation/geometry/effects pipeline and returns a new
// Image handle without encoding it.
func (i *Image) Transform(opts core.Options) (*Image, error) {
	img, meta, format, loader, fields, err := i.snapshotAll("transform")
	if err != nil {
		return nil, err
	}
	transformed, _, err := transformPipeline(img, meta.Orientation, format, opts)
	if err != nil {
		return nil, err
	}
	meta.Size = core.Size{Width: transformed.Width, Height: transformed.Height}
	meta.Channels = transformed.Bands
	meta.Alpha = transformed.HasAlpha()
	if transformed.IsGray() {
		meta.Space = "b-w"
		meta.Colourspace = "b-w"
	} else {
		meta.Space = "srgb"
		meta.Colourspace = "srgb"
	}
	if orientationCleared(meta.Orientation, opts) {
		meta.Orientation = 0
		delete(fields, "orientation")
		delete(fields, "exif-ifd0-Orientation")
	}
	return newImage(transformed, format, loader, meta, fields), nil
}

func encodeNative(img *raster.Image, format core.Format, o core.Options, fields map[string]codec.Field) ([]byte, error) {
	o = applyDefaultOptions(o, format)
	if o.Type == core.FormatUnknown {
		return nil, core.NewError("encode", "output format is unknown", core.ErrUnsupportedSave)
	}
	if !IsSaveSupported(o.Type) {
		return nil, core.NewError("encode", "format "+o.Type.String()+" cannot be saved by this pure-Go build", core.ErrUnsupportedSave)
	}
	if img == nil {
		return nil, core.NewError("encode", "", core.ErrClosed)
	}
	if o.Interpretation != core.InterpretationUnspecified && o.Interpretation != core.InterpretationSRGB && o.Interpretation != core.InterpretationRGB {
		if converted := raster.Colourspace(img, o.Interpretation); converted != nil {
			img = converted
		} else {
			return nil, core.NewError("encode", "interpretation conversion is not supported", core.ErrUnsupportedOperation)
		}
	}
	data, err := codec.EncodeWithFields(img, o.Type, o, fields)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, core.NewError("encode "+o.Type.String(), "encoder returned empty output", nil)
	}
	return data, nil
}
