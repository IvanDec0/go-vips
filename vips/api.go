package vips

import (
	"image"
	"io"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/engine"
)

func toCoreOptions(opts Options) core.Options { return core.Options(opts) }

// Configure applies process-global engine tuning. The last call wins; call it
// at startup before concurrent work begins.
func Configure(cfg Config) error { return engine.Configure(cfg) }

// Configuration returns the last configuration passed to Configure.
func Configuration() Config { return engine.Configuration() }

// DefaultConfig returns the zero configuration (default concurrency, no output
// dimension cap).
func DefaultConfig() Config { return engine.DefaultConfig() }

// SetMaxDimension caps requested output/area dimensions. Zero disables the
// library-side cap. It is equivalent to Configure(Config{MaxDimension: n}) for
// callers that only change this setting.
func SetMaxDimension(limit int) { engine.SetMaxDimension(limit) }

// EffectiveConcurrency reports the configured concurrency, or GOMAXPROCS when
// no explicit concurrency is configured.
func EffectiveConcurrency() int { return engine.EffectiveConcurrency() }

// Version returns the pure-Go engine version string.
func Version() string { return engine.Version() }

// MajorVersion returns 0 for the pure-Go engine.
func MajorVersion() int { return engine.MajorVersion() }

// MinorVersion returns 0 for the pure-Go engine.
func MinorVersion() int { return engine.MinorVersion() }

// MicroVersion returns 0 for the pure-Go engine.
func MicroVersion() int { return engine.MicroVersion() }

// MemoryStats reports Go heap statistics.
func MemoryStats() MemoryInfo { return engine.MemoryStats() }

// FormatCapabilities reports whether the pure-Go codecs can load and save the
// format.
func FormatCapabilities(f Format) (load bool, save bool) {
	return engine.FormatCapabilities(f)
}

// IsLoadSupported reports whether the pure-Go codec can decode the format.
func IsLoadSupported(f Format) bool { return engine.IsLoadSupported(f) }

// IsSaveSupported reports whether the pure-Go codec can encode the format.
// Use TrySaveSupport for a real encode probe.
func IsSaveSupported(f Format) bool { return engine.IsSaveSupported(f) }

// SupportedFormats returns formats loadable by this build.
func SupportedFormats() []Format { return engine.SupportedFormats() }

// IsOperationSupported reports whether the pure-Go engine implements the named
// operation (for example "text" or "composite2").
func IsOperationSupported(nickname string) bool { return engine.IsOperationSupported(nickname) }

// TrySaveSupport performs a tiny real encode to confirm the format works end
// to end.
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

// Thumbnail resizes the image with the pure-Go resampling pipeline. When
// opts.Crop is true (or Gravity is GravitySmart) the result fills the requested
// box; otherwise it fits within width x height preserving aspect ratio. Height
// 0 keeps the aspect ratio constrained by width alone.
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

// ProbeMetadata inspects container headers and metadata blocks without
// decoding pixel data. It supports JPEG (SOF dimensions, EXIF including GPS
// decimals and thumbnail presence, XMP, IPTC-IIM, ICC and COM comments), PNG
// (IHDR dimensions, eXIf, text chunks, XMP, iCCP), WebP (VP8X/VP8/VP8L
// dimensions, EXIF, XMP, ICCP), TIFF (IFD0/ExifIFD/GPS, XMP, IPTC, ICC) and
// GIF (screen dimensions, comments and XMP). Width and Height are zero when
// the inspected headers do not carry dimensions. Truncated trailing chunks or
// missing pixel data after valid headers still return a bounded partial report.
//
// Metadata blocks, chunk counts, IFD entries and compressed text are bounded;
// oversized blocks are truncated and flagged instead of allocating unbounded
// memory. Empty input returns ErrEmptyInput, undetected input returns
// ErrUnsupportedFormat, detected formats without a header probe return
// ErrUnsupportedOperation, and invalid or truncated essential container
// headers return an error.
func ProbeMetadata(data []byte) (*MetadataReport, error) {
	return engine.ProbeMetadata(data)
}

// ProbeMetadataFile reads an image file and returns a header-only metadata
// report without decoding pixel data. See ProbeMetadata for supported formats
// and bounds.
func ProbeMetadataFile(path string) (*MetadataReport, error) {
	return engine.ProbeMetadataFile(path)
}

// ScrubMetadata removes embedded metadata from a JPEG, PNG or WebP container
// without decoding or re-encoding pixel data. It returns new encoded bytes and
// a ScrubReport describing removed kinds and before/after metadata presence.
//
// The zero-value ScrubOptions removes identifying metadata (EXIF/GPS, XMP,
// IPTC-IIM, JPEG COM comments and PNG text chunks) while preserving embedded
// ICC colour profiles and the EXIF orientation tag. When EXIF is removed and
// orientation is preserved, a minimal EXIF block containing only Orientation
// is written for non-default orientations (2-8).
//
// Compressed image payloads are copied byte-for-byte: JPEG scan data from SOS
// onward, PNG IDAT chunks and WebP image chunks (VP8, VP8L, ALPH, ANIM/ANMF)
// are not re-encoded. Container lengths, PNG CRCs for rewritten chunks and
// WebP VP8X metadata feature flags are updated. A WebP without a VP8X chunk is
// copied unchanged because it cannot carry metadata.
//
// Empty input returns ErrEmptyInput, undetected formats return
// ErrUnsupportedFormat, and formats other than JPEG/PNG/WebP (including TIFF,
// GIF, BMP, PPM, QOI and SVG) return ErrUnsupportedOperation. Malformed or
// truncated containers return an error and no output.
func ScrubMetadata(data []byte, opts ScrubOptions) ([]byte, *ScrubReport, error) {
	return engine.ScrubMetadata(data, opts)
}

// ScrubMetadataFile reads an image file and returns its scrubbed bytes without
// modifying the file on disk. See ScrubMetadata for behavior and errors; an
// empty path returns ErrInvalidOption.
func ScrubMetadataFile(path string, opts ScrubOptions) ([]byte, *ScrubReport, error) {
	return engine.ScrubMetadataFile(path, opts)
}

// EditMetadata updates bounded descriptive metadata fields in a JPEG, PNG or
// WebP container without decoding or re-encoding pixel data. It returns new
// encoded bytes and a header-only MetadataReport of the output; the input
// slice is never modified.
//
// Each non-nil pointer in MetadataEdit sets the corresponding field and a
// pointer to an empty string clears it; Keywords points to the full replacement
// list, so a pointer to an empty slice clears all keywords. An all-nil
// MetadataEdit is a validated no-op that returns a copy of the input. Applying
// the same edit twice produces identical bytes, and field order in the XMP
// packet is fixed (keywords keep their supplied order).
//
// XMP is written to each format's standard slot: JPEG APP1
// (http://ns.adobe.com/xap/1.0/), PNG iTXt keyword XML:com.adobe.xmp and WebP
// XMP plus VP8X feature flag. When an XMP edit is applied, the existing XMP
// packet is rewritten with the supported descriptive fields (Creator,
// Copyright, Title, Description, Keywords, DateCreated, DateModified); fields
// not mentioned in MetadataEdit are carried over when they can be parsed from
// the old packet, unknown XMP properties are dropped, and when no supported
// fields remain the XMP block is removed. In JPEG, Title, Description, Creator,
// Copyright, Keywords and DateCreated are also merged into IPTC-IIM resource
// 0x0404 in APP13, preserving other Photoshop 8BIM resources and unedited IPTC
// datasets; IPTC dates are written as CCYYMMDD.
//
// Compressed image payloads, EXIF/GPS, ICC profiles, JPEG COM comments, PNG
// text chunks other than XMP and unrelated chunks/segments are copied
// byte-for-byte. Existing EXIF descriptive values that conflict with an edited
// field are left untouched and reported in MetadataReport.Warnings. Edited
// DateCreated and DateModified values must be ISO 8601 dates or date-times;
// other invalid values (including invalid XML text or an empty keyword) return
// ErrInvalidOption.
//
// Empty input returns ErrEmptyInput, undetected input returns
// ErrUnsupportedFormat, and formats other than JPEG/PNG/WebP (including TIFF,
// GIF, BMP, PPM, QOI and SVG) return ErrUnsupportedOperation. Malformed or
// truncated containers return an error and no output. Values exceeding the
// format bounds (field/keyword limits, JPEG APP1 XMP segment, PNG/WebP XMP cap,
// APP13 segment or RIFF size) return ErrMetadataTooLarge.
func EditMetadata(data []byte, edit MetadataEdit) ([]byte, *MetadataReport, error) {
	return engine.EditMetadata(data, edit)
}

// EditMetadataFile reads an image file, edits its descriptive metadata and
// returns the new bytes without modifying the file on disk. See EditMetadata
// for field mapping, preservation and errors; an empty path returns
// ErrInvalidOption.
func EditMetadataFile(path string, edit MetadataEdit) ([]byte, *MetadataReport, error) {
	return engine.EditMetadataFile(path, edit)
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
// colour applied using the built-in 5x7 uppercase bitmap font.
func TextImage(text string, opts TextOptions) (*Image, error) {
	inner, err := engine.TextImage(text, opts)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}
