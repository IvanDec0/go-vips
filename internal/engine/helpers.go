package engine

import (
	"io"
	"os"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

// Transform decodes, transforms and encodes an image buffer in one call.
func Transform(data []byte, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	img, err := OpenBuffer(data, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer img.Close()
	return img.Encode(opts)
}

// Convert re-encodes an image in the target format with default quality.
func Convert(data []byte, format core.Format, loadOpts ...core.LoadOption) ([]byte, error) {
	if format == core.FormatUnknown {
		return nil, core.NewError("convert", "target format is unknown", core.ErrInvalidOption)
	}
	return Transform(data, core.Options{Type: format}, loadOpts...)
}

// AutoOrient physically applies the EXIF orientation tag and re-encodes in the
// source format with default options.
func AutoOrient(data []byte, loadOpts ...core.LoadOption) ([]byte, error) {
	return Transform(data, core.Options{}, loadOpts...)
}

// Extract crops a rectangle from an image buffer and encodes it with opts.
func Extract(data []byte, left, top, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	opts.Left = left
	opts.Top = top
	opts.AreaWidth = width
	opts.AreaHeight = height
	return Transform(data, opts, loadOpts...)
}

// TransformFile decodes a file, transforms it and encodes it in one call.
func TransformFile(path string, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	img, err := OpenFile(path, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer img.Close()
	return img.Encode(opts)
}

// TransformReader reads, transforms and encodes an image from an io.Reader.
func TransformReader(r io.Reader, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	img, err := OpenReader(r, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer img.Close()
	return img.Encode(opts)
}

// ConvertFile re-encodes an image file in the target format with default
// quality.
func ConvertFile(path string, format core.Format, loadOpts ...core.LoadOption) ([]byte, error) {
	if format == core.FormatUnknown {
		return nil, core.NewError("convert", "target format is unknown", core.ErrInvalidOption)
	}
	return TransformFile(path, core.Options{Type: format}, loadOpts...)
}

// ThumbnailFile runs the thumbnail pipeline on an image file.
func ThumbnailFile(path string, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	img, err := OpenFile(path, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer img.Close()
	return img.Thumbnail(width, height, opts)
}

// ThumbnailReader reads an image from an io.Reader and runs the thumbnail
// pipeline.
func ThumbnailReader(r io.Reader, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	if r == nil {
		return nil, core.NewError("thumbnail", "reader is nil", core.ErrInvalidOption)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, core.NewError("thumbnail", "read input", err)
	}
	return Thumbnail(data, width, height, opts, loadOpts...)
}

// Thumbnail uses the pure-Go resampling pipeline. When opts.Crop is true (or
// Gravity is GravitySmart) the result fills the requested box; otherwise it
// fits within width x height preserving aspect ratio. Height 0 keeps the
// aspect ratio constrained by width alone.
func Thumbnail(data []byte, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	if len(data) == 0 {
		return nil, core.NewError("thumbnail", "", core.ErrEmptyInput)
	}
	if width <= 0 {
		return nil, core.NewError("thumbnail", "width must be positive", core.ErrInvalidOption)
	}
	if height < 0 {
		return nil, core.NewError("thumbnail", "height cannot be negative", core.ErrInvalidOption)
	}
	if err := validateOptions(opts); err != nil {
		return nil, err
	}
	img, err := OpenBuffer(data, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer img.Close()
	return img.Thumbnail(width, height, opts)
}

// Resize applies a simple contain/cover resize.
func Resize(data []byte, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	return Thumbnail(data, width, height, opts, loadOpts...)
}

// AutoOrient returns a new image handle with the EXIF orientation physically
// applied and the orientation metadata cleared.
func (i *Image) AutoOrient() (*Image, error) {
	return i.Transform(core.Options{})
}

// Resize scales the image to fit width x height while preserving aspect ratio.
func (i *Image) Resize(width, height int) (*Image, error) {
	return i.Transform(core.Options{Width: width, Height: height})
}

// Rotate rotates the image by a multiple of 45 degrees.
func (i *Image) Rotate(angle core.Angle) (*Image, error) {
	return i.Transform(core.Options{Rotate: angle})
}

// RotateDegrees rotates the image by an arbitrary angle.
func (i *Image) RotateDegrees(degrees float64) (*Image, error) {
	return i.Transform(core.Options{RotateDegrees: degrees})
}

// Flip mirrors the image horizontally or vertically.
func (i *Image) Flip(direction core.Direction) (*Image, error) {
	if direction == core.DirectionVertical {
		return i.Transform(core.Options{Flop: true})
	}
	return i.Transform(core.Options{Flip: true})
}

// Blur applies a Gaussian blur with the given sigma.
func (i *Image) Blur(sigma float64) (*Image, error) {
	return i.Transform(core.Options{GaussianBlur: core.GaussianBlur{Sigma: sigma}})
}

// Sharpen applies the configured sharpening filter.
func (i *Image) Sharpen(sharpen core.Sharpen) (*Image, error) {
	return i.Transform(core.Options{Sharpen: sharpen})
}

// SmartCrop crops the image to width x height using the saliency map.
func (i *Image) SmartCrop(width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("smartcrop", "width and height must be positive", core.ErrInvalidOption)
	}
	img, meta, format, loader, fields, err := i.snapshotAll("smartcrop")
	if err != nil {
		return nil, err
	}
	out := raster.SmartCrop(img, width, height)
	if out == nil {
		return nil, core.NewError("smartcrop", "smartcrop failed", core.ErrInvalidOption)
	}
	meta.Size = core.Size{Width: out.Width, Height: out.Height}
	meta.Channels = out.Bands
	meta.Alpha = out.HasAlpha()
	meta.Orientation = 0
	delete(fields, "orientation")
	delete(fields, "exif-ifd0-Orientation")
	return newImage(out, format, loader, meta, fields), nil
}

// ExtractArea extracts a rectangle from an open image handle.
func (i *Image) ExtractArea(left, top, width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("extract area", "width and height must be positive", core.ErrInvalidOption)
	}
	return i.Transform(core.Options{Left: left, Top: top, AreaWidth: width, AreaHeight: height})
}

// EncodeTo encodes the image with opts and writes the result to w.
func (i *Image) EncodeTo(w io.Writer, opts core.Options) error {
	if w == nil {
		return core.NewError("encode", "writer is nil", core.ErrInvalidOption)
	}
	data, err := i.Encode(opts)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return core.NewError("encode", "write output", err)
	}
	return nil
}

// SaveFile encodes the image with opts and writes it to path.
func (i *Image) SaveFile(path string, opts core.Options) error {
	if path == "" {
		return core.NewError("encode", "output path is empty", core.ErrInvalidOption)
	}
	data, err := i.Encode(opts)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return core.NewError("encode", "write file", err)
	}
	return nil
}

// Thumbnail runs the pure-Go thumbnail pipeline over an open image handle.
func (i *Image) Thumbnail(width, height int, opts core.Options) ([]byte, error) {
	if width <= 0 {
		return nil, core.NewError("thumbnail", "width must be positive", core.ErrInvalidOption)
	}
	if height < 0 {
		return nil, core.NewError("thumbnail", "height cannot be negative", core.ErrInvalidOption)
	}
	if opts.Crop && height == 0 {
		height = width
	}
	opts.Width = width
	opts.Height = height
	if opts.Gravity == core.GravitySmart || opts.SmartCrop {
		opts.Crop = true
		opts.Gravity = core.GravitySmart
	}
	return i.Encode(opts)
}
