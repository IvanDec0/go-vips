package engine

import (
	"io"
	"os"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/native"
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
// source format with default options (quality 75, metadata preserved except
// the now-stale orientation tag).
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
// pipeline over the encoded bytes.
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

// Thumbnail runs libvips' thumbnail pipeline over an open image handle.
func (i *Image) Thumbnail(width, height int, opts core.Options) ([]byte, error) {
	if width <= 0 {
		return nil, core.NewError("thumbnail", "width must be positive", core.ErrInvalidOption)
	}
	if height < 0 {
		return nil, core.NewError("thumbnail", "height cannot be negative", core.ErrInvalidOption)
	}
	if err := validateOptions(opts); err != nil {
		return nil, err
	}
	source, err := i.native("thumbnail")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	crop := 0
	if opts.Crop || opts.Gravity == core.GravitySmart || opts.SmartCrop {
		crop = interestingForOptions(opts)
	}
	size := 2 // VIPS_SIZE_DOWN
	if opts.Enlarge {
		size = 0 // VIPS_SIZE_BOTH
	}
	thumb, err := source.ThumbnailImage(width, height, size, crop, opts.NoAutoRotate)
	if err != nil {
		return nil, err
	}
	defer thumb.Unref()
	resolved := applyDefaultOptions(opts, i.format)
	return encodeNative(thumb, i.format, resolved)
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

// SmartCrop crops the image to width x height using libvips attention
// heuristics.
func (i *Image) SmartCrop(width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("smartcrop", "width and height must be positive", core.ErrInvalidOption)
	}
	source, err := i.native("smartcrop")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	out, err := source.SmartCrop(width, height)
	if err != nil {
		return nil, err
	}
	return newImage(out, i.format, i.loader), nil
}

func interestingForOptions(opts core.Options) int {
	if opts.Gravity == core.GravitySmart || opts.SmartCrop {
		return 3 // VIPS_INTERESTING_ATTENTION
	}
	return 1 // VIPS_INTERESTING_CENTRE
}

// Thumbnail uses libvips' thumbnail pipeline, which leverages shrink-on-load
// and image shrink caches for fast large reductions. When opts.Crop is true
// (or Gravity is GravitySmart) the result fills the requested box; otherwise
// it fits within width x height preserving aspect ratio. Height 0 keeps the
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
	if err := ensureInit(); err != nil {
		return nil, err
	}
	format := core.DetectFormat(data)
	loader := detectLoaderName(data)
	if loader == "" && format == core.FormatUnknown {
		return nil, core.NewError("thumbnail", "", core.ErrUnsupportedFormat)
	}
	cfg := buildLoaderOptions(loadOpts)
	optionString := loaderOptionString(cfg)
	crop := 0
	if opts.Crop || opts.Gravity == core.GravitySmart || opts.SmartCrop {
		crop = interestingForOptions(opts)
	}
	// Size: BOTH=0, UP=1, DOWN=2, FORCE=3. "down" avoids accidental upscaling
	// unless Enlarge is requested.
	size := 2 // VIPS_SIZE_DOWN
	if opts.Enlarge {
		size = 0 // VIPS_SIZE_BOTH
	}
	noRotate := opts.NoAutoRotate
	thumb, err := native.ThumbnailBuffer(data, width, height, size, crop, noRotate, optionString)
	if err != nil {
		if format != core.FormatUnknown && !IsLoadSupported(format) {
			return nil, core.NewError("thumbnail", "no loader available for format "+format.String(), core.ErrUnsupportedLoad)
		}
		return nil, err
	}
	defer thumb.Unref()
	if format == core.FormatUnknown {
		format = core.FormatFromLoaderName(loader)
	}
	resolved := applyDefaultOptions(opts, format)
	return encodeNative(thumb, format, resolved)
}

// ExtractArea extracts a rectangle from an open image handle.
func (i *Image) ExtractArea(left, top, width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("extract area", "width and height must be positive", core.ErrInvalidOption)
	}
	return i.Transform(core.Options{Left: left, Top: top, AreaWidth: width, AreaHeight: height})
}

// Resize applies a simple contain/cover resize using the fast thumbnail path.
func Resize(data []byte, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	return Thumbnail(data, width, height, opts, loadOpts...)
}
