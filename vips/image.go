package vips

import (
	"image"
	"io"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/engine"
)

// Image is a handle to a libvips image pipeline. It is safe for concurrent
// reads and encodes; Close is idempotent and a finalizer releases leaked
// handles.
type Image struct {
	inner *engine.Image
}

func wrapImage(inner *engine.Image) *Image {
	if inner == nil {
		return nil
	}
	return &Image{inner: inner}
}

// OpenBuffer loads an image from encoded bytes. The bytes are copied into
// native memory so the caller may reuse or mutate the slice immediately.
func OpenBuffer(data []byte, options ...LoadOption) (*Image, error) {
	img, err := engine.OpenBuffer(data, options...)
	if err != nil {
		return nil, err
	}
	return wrapImage(img), nil
}

// OpenFile loads the metadata and pixel pipeline from an image file. Loading
// is lazy, matching libvips: the file is read when pixels are evaluated.
func OpenFile(path string, options ...LoadOption) (*Image, error) {
	img, err := engine.OpenFile(path, options...)
	if err != nil {
		return nil, err
	}
	return wrapImage(img), nil
}

// OpenReader reads r into memory and opens it as an image. For lazy loading
// from disk use OpenFile.
func OpenReader(r io.Reader, options ...LoadOption) (*Image, error) {
	img, err := engine.OpenReader(r, options...)
	if err != nil {
		return nil, err
	}
	return wrapImage(img), nil
}

// OpenGoImage converts a Go image.Image into a libvips image. PNG is the
// default output format when encoding without an explicit Options.Type.
func OpenGoImage(source image.Image) (*Image, error) {
	img, err := engine.OpenGoImage(source)
	if err != nil {
		return nil, err
	}
	return wrapImage(img), nil
}

// Close releases the native image handle. It is safe to call multiple times.
func (i *Image) Close() error {
	if i == nil || i.inner == nil {
		return nil
	}
	return i.inner.Close()
}

// Closed reports whether the handle has been released.
func (i *Image) Closed() bool {
	if i == nil || i.inner == nil {
		return true
	}
	return i.inner.Closed()
}

// Format returns the container format detected when the image was opened.
func (i *Image) Format() Format {
	if i == nil || i.inner == nil {
		return FormatUnknown
	}
	return i.inner.Format()
}

// Loader returns the libvips loader operation that accepted the input.
func (i *Image) Loader() string {
	if i == nil || i.inner == nil {
		return ""
	}
	return i.inner.Loader()
}

// Width returns the stored pixel width.
func (i *Image) Width() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Width()
}

// Height returns the stored pixel height.
func (i *Image) Height() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Height()
}

// Size returns the stored pixel dimensions.
func (i *Image) Size() Size {
	if i == nil || i.inner == nil {
		return Size{}
	}
	return i.inner.Size()
}

func (i *Image) closedError(op string) error {
	return core.NewError(op, "", core.ErrClosed)
}

// Clone returns a shallow copy of the image pipeline handle (cheap; the
// underlying pixels are shared and evaluated lazily).
func (i *Image) Clone() (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("clone")
	}
	inner, err := i.inner.Clone()
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Encode applies the full decode-transform-encode pipeline to an opened image
// using opts and returns encoded bytes. The Image remains usable.
func (i *Image) Encode(opts Options) ([]byte, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("encode")
	}
	return i.inner.Encode(toCoreOptions(opts))
}

// EncodeTo encodes the image with opts and writes the result to w.
func (i *Image) EncodeTo(w io.Writer, opts Options) error {
	if i == nil || i.inner == nil {
		return i.closedError("encode")
	}
	return i.inner.EncodeTo(w, toCoreOptions(opts))
}

// SaveFile encodes the image with opts and writes it to path.
func (i *Image) SaveFile(path string, opts Options) error {
	if i == nil || i.inner == nil {
		return i.closedError("encode")
	}
	return i.inner.SaveFile(path, toCoreOptions(opts))
}

// Thumbnail runs libvips' thumbnail pipeline over the open image.
func (i *Image) Thumbnail(width, height int, opts Options) ([]byte, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("thumbnail")
	}
	return i.inner.Thumbnail(width, height, toCoreOptions(opts))
}

// Process is an alias for Encode kept for callers migrating from bimg.
func (i *Image) Process(opts Options) ([]byte, error) {
	return i.Encode(opts)
}

// Transform runs the decode/orientation/geometry/effects pipeline and returns
// a new lazily evaluated Image handle without encoding it.
func (i *Image) Transform(opts Options) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("transform")
	}
	inner, err := i.inner.Transform(toCoreOptions(opts))
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// AutoOrient returns a new image handle with the EXIF orientation physically
// applied and the orientation metadata cleared.
func (i *Image) AutoOrient() (*Image, error) {
	return i.Transform(Options{})
}

// Resize scales the image to fit width x height while preserving aspect ratio.
func (i *Image) Resize(width, height int) (*Image, error) {
	return i.Transform(Options{Width: width, Height: height})
}

// Rotate rotates the image by a multiple of 45 degrees.
func (i *Image) Rotate(angle Angle) (*Image, error) {
	return i.Transform(Options{Rotate: angle})
}

// RotateDegrees rotates the image by an arbitrary angle.
func (i *Image) RotateDegrees(degrees float64) (*Image, error) {
	return i.Transform(Options{RotateDegrees: degrees})
}

// Flip mirrors the image horizontally or vertically.
func (i *Image) Flip(direction Direction) (*Image, error) {
	if direction == DirectionVertical {
		return i.Transform(Options{Flop: true})
	}
	return i.Transform(Options{Flip: true})
}

// Blur applies a Gaussian blur with the given sigma.
func (i *Image) Blur(sigma float64) (*Image, error) {
	return i.Transform(Options{GaussianBlur: GaussianBlur{Sigma: sigma}})
}

// Sharpen applies the configured sharpening filter.
func (i *Image) Sharpen(sharpen Sharpen) (*Image, error) {
	return i.Transform(Options{Sharpen: sharpen})
}

// SmartCrop crops the image to width x height using libvips attention
// heuristics.
func (i *Image) SmartCrop(width, height int) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("smartcrop")
	}
	inner, err := i.inner.SmartCrop(width, height)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// ExtractArea extracts a rectangle from an open image handle.
func (i *Image) ExtractArea(left, top, width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("extract area", "width and height must be positive", core.ErrInvalidOption)
	}
	if i == nil || i.inner == nil {
		return nil, i.closedError("transform")
	}
	inner, err := i.inner.ExtractArea(left, top, width, height)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Modulate adjusts brightness, saturation and hue in the LCh colour space.
// Brightness and saturation are multipliers (1.0 leaves the image unchanged);
// hue is an angle shift in degrees.
func (i *Image) Modulate(brightness, saturation, hue float64) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("modulate")
	}
	inner, err := i.inner.Modulate(brightness, saturation, hue)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Equalize applies histogram equalisation.
func (i *Image) Equalize() (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("equalize")
	}
	inner, err := i.inner.Equalize()
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Median applies a median filter with the given window size.
func (i *Image) Median(size int) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("median")
	}
	inner, err := i.inner.Median(size)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Composite composites overlay over the receiver at x, y.
func (i *Image) Composite(overlay *Image, x, y int, opts CompositeOptions) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("composite")
	}
	if overlay == nil || overlay.inner == nil {
		return nil, core.NewError("composite", "", core.ErrClosed)
	}
	inner, err := i.inner.Composite(overlay.inner, x, y, opts)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// CompositeGravity composites overlay over the receiver using a gravity
// position. GravitySmart is treated as centre placement.
func (i *Image) CompositeGravity(overlay *Image, gravity Gravity, opts CompositeOptions) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("composite")
	}
	if overlay == nil || overlay.inner == nil {
		return nil, core.NewError("composite", "", core.ErrClosed)
	}
	inner, err := i.inner.CompositeGravity(overlay.inner, gravity, opts)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Join joins other to the receiver horizontally or vertically.
func (i *Image) Join(other *Image, opts JoinOptions) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("join")
	}
	if other == nil || other.inner == nil {
		return nil, core.NewError("join", "", core.ErrClosed)
	}
	inner, err := i.inner.Join(other.inner, opts)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// DrawText renders text and composites it over the receiver at x, y.
func (i *Image) DrawText(text string, x, y int, opts TextOptions) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("draw text")
	}
	inner, err := i.inner.DrawText(text, x, y, opts)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// ToGoImage converts the image into an 8-bit sRGB Go image.Image. Common
// 8-bit inputs avoid an encode round-trip; other bit depths fall back to PNG.
func (i *Image) ToGoImage() (image.Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("to go image")
	}
	return i.inner.ToGoImage()
}

// Metadata returns the header metadata of the opened image.
func (i *Image) Metadata() (ImageMetadata, error) {
	if i == nil || i.inner == nil {
		return ImageMetadata{}, i.closedError("metadata")
	}
	return i.inner.Metadata()
}

// Orientation returns the EXIF orientation tag (0 when absent).
func (i *Image) Orientation() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Orientation()
}

// Interpretation returns the libvips interpretation of the image.
func (i *Image) Interpretation() (Interpretation, error) {
	if i == nil || i.inner == nil {
		return InterpretationError, i.closedError("interpretation")
	}
	return i.inner.Interpretation()
}

// ColourspaceSupported reports whether libvips can convert the image's colour
// space to another interpretation.
func (i *Image) ColourspaceSupported() (bool, error) {
	if i == nil || i.inner == nil {
		return false, i.closedError("colourspace support")
	}
	return i.inner.ColourspaceSupported()
}

// HasAlpha reports whether the image carries an alpha channel.
func (i *Image) HasAlpha() bool {
	if i == nil || i.inner == nil {
		return false
	}
	return i.inner.HasAlpha()
}

// HasProfile reports whether the image carries an ICC profile.
func (i *Image) HasProfile() bool {
	if i == nil || i.inner == nil {
		return false
	}
	return i.inner.HasProfile()
}

// Pages returns the page count metadata.
func (i *Image) Pages() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Pages()
}

// PageHeight returns the page height metadata.
func (i *Image) PageHeight() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.PageHeight()
}

// Bands returns the number of bands in the image.
func (i *Image) Bands() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Bands()
}

// DensityX returns the horizontal resolution metadata.
func (i *Image) DensityX() float64 {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.DensityX()
}

// DensityY returns the vertical resolution metadata.
func (i *Image) DensityY() float64 {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.DensityY()
}

// Fields returns the metadata field names present on the image.
func (i *Image) Fields() ([]string, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("fields")
	}
	return i.inner.Fields()
}

// HasField reports whether a metadata field exists on the image.
func (i *Image) HasField(name string) bool {
	if i == nil || i.inner == nil {
		return false
	}
	return i.inner.HasField(name)
}

// StringField reads an exact string metadata field.
func (i *Image) StringField(name string) (string, bool) {
	if i == nil || i.inner == nil {
		return "", false
	}
	return i.inner.StringField(name)
}

// IntField reads an exact integer metadata field.
func (i *Image) IntField(name string) (int, bool) {
	if i == nil || i.inner == nil {
		return 0, false
	}
	return i.inner.IntField(name)
}

// DoubleField reads an exact double metadata field.
func (i *Image) DoubleField(name string) (float64, bool) {
	if i == nil || i.inner == nil {
		return 0, false
	}
	return i.inner.DoubleField(name)
}

// SetStringField sets a string metadata field.
func (i *Image) SetStringField(name, value string) error {
	if i == nil || i.inner == nil {
		return i.closedError("set string field")
	}
	return i.inner.SetStringField(name, value)
}

// SetIntField sets an integer metadata field.
func (i *Image) SetIntField(name string, value int) error {
	if i == nil || i.inner == nil {
		return i.closedError("set int field")
	}
	return i.inner.SetIntField(name, value)
}

// SetDoubleField sets a double metadata field.
func (i *Image) SetDoubleField(name string, value float64) error {
	if i == nil || i.inner == nil {
		return i.closedError("set double field")
	}
	return i.inner.SetDoubleField(name, value)
}

// RemoveField removes a metadata field.
func (i *Image) RemoveField(name string) error {
	if i == nil || i.inner == nil {
		return i.closedError("remove field")
	}
	return i.inner.RemoveField(name)
}
