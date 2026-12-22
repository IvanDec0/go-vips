package vips

import (
	"image"
	"io"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/engine"
)

func toCoreOptions(opts Options) core.Options { return core.Options(opts) }

// Configure applies process-global libvips tuning. libvips is process-global,
// so the last call wins; call it at startup before concurrent work begins.
func Configure(cfg Config) error { return engine.Configure(cfg) }

// Configuration returns the last configuration passed to Configure.
func Configuration() Config { return engine.Configuration() }

// DefaultConfig returns the zero configuration (libvips defaults, no output
// dimension cap).
func DefaultConfig() Config { return engine.DefaultConfig() }

// SetMaxDimension caps requested output/area dimensions. Zero disables the
// library-side cap. It is equivalent to Configure(Config{MaxDimension: n}) for
// callers that only change this setting.
func SetMaxDimension(limit int) { engine.SetMaxDimension(limit) }

// EffectiveConcurrency reports libvips' current worker concurrency.
func EffectiveConcurrency() int { return engine.EffectiveConcurrency() }

// Version returns the linked libvips version string.
func Version() string { return engine.Version() }

// MajorVersion returns the linked libvips major version.
func MajorVersion() int { return engine.MajorVersion() }

// MinorVersion returns the linked libvips minor version.
func MinorVersion() int { return engine.MinorVersion() }

// MicroVersion returns the linked libvips micro version.
func MicroVersion() int { return engine.MicroVersion() }

// MemoryStats reports libvips tracked allocations.
func MemoryStats() MemoryInfo { return engine.MemoryStats() }

// FormatCapabilities reports whether the linked libvips build can load and
// save the format. Results are cached for the process lifetime.
func FormatCapabilities(f Format) (load bool, save bool) {
	return engine.FormatCapabilities(f)
}

// IsLoadSupported reports whether the format has a loader operation.
func IsLoadSupported(f Format) bool { return engine.IsLoadSupported(f) }

// IsSaveSupported reports whether the format has a saver operation. Format
// constraints (for example an AVIF encoder inside libheif) may still fail at
// encode time; use TrySaveSupport for a real encode probe if needed.
func IsSaveSupported(f Format) bool { return engine.IsSaveSupported(f) }

// SupportedFormats returns formats loadable by this build.
func SupportedFormats() []Format { return engine.SupportedFormats() }

// IsOperationSupported reports whether the linked libvips build exposes the
// named operation (for example "text" or "composite2").
func IsOperationSupported(nickname string) bool { return engine.IsOperationSupported(nickname) }

// TrySaveSupport performs a tiny real encode to confirm the format works end to
// end (useful for AVIF encoders that may be missing inside libheif).
func TrySaveSupport(f Format) bool { return engine.TrySaveSupport(f) }

// Transform decodes, transforms and encodes an image buffer in one call.
func Transform(data []byte, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.Transform(data, toCoreOptions(opts), loadOpts...)
}

// TransformReader reads an image from r, transforms it and encodes it.
func TransformReader(r io.Reader, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.TransformReader(r, toCoreOptions(opts), loadOpts...)
}

// TransformFile decodes an image file, transforms it and encodes it.
func TransformFile(path string, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.TransformFile(path, toCoreOptions(opts), loadOpts...)
}

// Convert re-encodes an image in the target format with default quality.
func Convert(data []byte, format Format, loadOpts ...LoadOption) ([]byte, error) {
	return engine.Convert(data, format, loadOpts...)
}

// ConvertFile re-encodes an image file in the target format with default
// quality.
func ConvertFile(path string, format Format, loadOpts ...LoadOption) ([]byte, error) {
	return engine.ConvertFile(path, format, loadOpts...)
}

// AutoOrient physically applies the EXIF orientation tag and re-encodes in the
// source format with default options (quality 75, metadata preserved except
// the now-stale orientation tag).
func AutoOrient(data []byte, loadOpts ...LoadOption) ([]byte, error) {
	return engine.AutoOrient(data, loadOpts...)
}

// Extract crops a rectangle from an image buffer and encodes it with opts.
func Extract(data []byte, left, top, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.Extract(data, left, top, width, height, toCoreOptions(opts), loadOpts...)
}

// Thumbnail uses libvips' thumbnail pipeline, which leverages shrink-on-load
// and image shrink caches for fast large reductions. When opts.Crop is true
// (or Gravity is GravitySmart) the result fills the requested box; otherwise
// it fits within width x height preserving aspect ratio. Height 0 keeps the
// aspect ratio constrained by width alone.
func Thumbnail(data []byte, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.Thumbnail(data, width, height, toCoreOptions(opts), loadOpts...)
}

// ThumbnailReader reads an image from r and runs the thumbnail pipeline.
func ThumbnailReader(r io.Reader, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.ThumbnailReader(r, width, height, toCoreOptions(opts), loadOpts...)
}

// ThumbnailFile runs the thumbnail pipeline on an image file.
func ThumbnailFile(path string, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.ThumbnailFile(path, width, height, toCoreOptions(opts), loadOpts...)
}

// Resize applies a simple contain/cover resize using the fast thumbnail path.
func Resize(data []byte, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return engine.Resize(data, width, height, toCoreOptions(opts), loadOpts...)
}

// ReadMetadata reads header metadata from encoded bytes without decoding the
// pixel data.
func ReadMetadata(data []byte, options ...LoadOption) (ImageMetadata, error) {
	return engine.ReadMetadata(data, options...)
}

// ReadMetadataReader reads header metadata from an io.Reader.
func ReadMetadataReader(r io.Reader, options ...LoadOption) (ImageMetadata, error) {
	return engine.ReadMetadataReader(r, options...)
}

// ReadSize reads the stored pixel dimensions from encoded bytes.
func ReadSize(data []byte, options ...LoadOption) (Size, error) {
	return engine.ReadSize(data, options...)
}

// ReadSizeReader reads the stored pixel dimensions from an io.Reader.
func ReadSizeReader(r io.Reader, options ...LoadOption) (Size, error) {
	return engine.ReadSizeReader(r, options...)
}

// ReadMetadataFile reads header metadata from an image file.
func ReadMetadataFile(path string, options ...LoadOption) (ImageMetadata, error) {
	return engine.ReadMetadataFile(path, options...)
}

// ReadSizeFile reads the stored pixel dimensions of an image file.
func ReadSizeFile(path string, options ...LoadOption) (Size, error) {
	return engine.ReadSizeFile(path, options...)
}

// Decode decodes bytes, applies opts as transformations and returns a Go
// image.Image in 8-bit sRGB space. Encoding fields in opts are ignored.
func Decode(data []byte, opts Options, loadOpts ...LoadOption) (image.Image, error) {
	return engine.Decode(data, toCoreOptions(opts), loadOpts...)
}

// EncodeGoImage converts a Go image.Image and encodes it with opts. When
// opts.Type is zero, PNG is used.
func EncodeGoImage(source image.Image, opts Options) ([]byte, error) {
	return engine.EncodeGoImage(source, toCoreOptions(opts))
}

// TextImage renders text into a transparent RGBA image with the requested
// colour applied. It requires libvips built with pango text support; check
// IsOperationSupported("text") when the build is unknown.
func TextImage(text string, opts TextOptions) (*Image, error) {
	inner, err := engine.TextImage(text, opts)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}
