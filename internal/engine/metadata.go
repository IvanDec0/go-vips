package engine

import (
	"io"
	"os"
	"strings"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
)

// Metadata returns the header metadata of the opened image.
func (i *Image) Metadata() (core.ImageMetadata, error) {
	meta, _, _, err := i.metadataSnapshot()
	if err != nil {
		return core.ImageMetadata{}, err
	}
	return meta, nil
}

// Orientation returns the EXIF orientation tag (0 when absent).
func (i *Image) Orientation() int {
	meta, _, _, err := i.metadataSnapshot()
	if err != nil {
		return 0
	}
	return meta.Orientation
}

// Interpretation returns the colour interpretation of the image.
func (i *Image) Interpretation() (core.Interpretation, error) {
	img, err := i.snapshot("interpretation")
	if err != nil {
		return core.InterpretationError, err
	}
	if img.IsGray() {
		return core.InterpretationBW, nil
	}
	return core.InterpretationSRGB, nil
}

// ColourspaceSupported reports whether the engine can convert the image to
// another interpretation.
func (i *Image) ColourspaceSupported() (bool, error) {
	if _, err := i.snapshot("colourspace support"); err != nil {
		return false, err
	}
	return true, nil
}

// HasAlpha reports whether the image carries an alpha channel.
func (i *Image) HasAlpha() bool {
	img, err := i.snapshot("alpha")
	if err != nil {
		return false
	}
	return img.HasAlpha()
}

// HasProfile reports whether the image carries an ICC profile. The pure-Go
// codec does not decode ICC profiles, so this is always false.
func (i *Image) HasProfile() bool { return false }

// Bands returns the number of bands in the image.
func (i *Image) Bands() int {
	img, err := i.snapshot("bands")
	if err != nil {
		return 0
	}
	return img.Bands
}

// Pages returns the page count metadata.
func (i *Image) Pages() int {
	meta, _, _, err := i.metadataSnapshot()
	if err != nil {
		return 0
	}
	if meta.Pages < 1 {
		return 1
	}
	return meta.Pages
}

// PageHeight returns the page height metadata.
func (i *Image) PageHeight() int {
	meta, _, _, err := i.metadataSnapshot()
	if err != nil {
		return 0
	}
	if meta.PageHeight <= 0 {
		return i.Height()
	}
	return meta.PageHeight
}

// DensityX returns the horizontal resolution metadata.
func (i *Image) DensityX() float64 {
	meta, _, _, err := i.metadataSnapshot()
	if err != nil || meta.DensityX <= 0 {
		return 72
	}
	return meta.DensityX
}

// DensityY returns the vertical resolution metadata.
func (i *Image) DensityY() float64 {
	meta, _, _, err := i.metadataSnapshot()
	if err != nil || meta.DensityY <= 0 {
		return 72
	}
	return meta.DensityY
}

func metadataFromDecoded(decoded *codec.Decoded) core.ImageMetadata {
	meta := decoded.Metadata
	meta.Size = core.Size{Width: decoded.Image.Width, Height: decoded.Image.Height}
	meta.Channels = decoded.Image.Bands
	meta.Alpha = decoded.Image.HasAlpha()
	return meta
}

// ReadMetadata reads header metadata from encoded bytes.
func ReadMetadata(data []byte, options ...core.LoadOption) (core.ImageMetadata, error) {
	if len(data) == 0 {
		return core.ImageMetadata{}, core.NewError("metadata", "", core.ErrEmptyInput)
	}
	decoded, err := codec.Decode(data, options...)
	if err != nil {
		return core.ImageMetadata{}, err
	}
	return metadataFromDecoded(decoded), nil
}

// ProbeMetadata returns a structured header-only metadata report for encoded
// bytes without decoding pixel data.
func ProbeMetadata(data []byte) (*core.MetadataReport, error) {
	if len(data) == 0 {
		return nil, core.NewError("probe metadata", "", core.ErrEmptyInput)
	}
	return codec.ProbeMetadata(data)
}

// ProbeMetadataFile reads an image file and returns a header-only metadata
// report without decoding pixel data.
func ProbeMetadataFile(path string) (*core.MetadataReport, error) {
	if strings.TrimSpace(path) == "" {
		return nil, core.NewError("probe metadata", "path is empty", core.ErrInvalidOption)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, core.NewError("probe metadata", err.Error(), nil)
	}
	return ProbeMetadata(data)
}

// ScrubMetadata removes embedded metadata from a JPEG, PNG or WebP container
// without decoding or re-encoding pixel data.
func ScrubMetadata(data []byte, opts core.ScrubOptions) ([]byte, *core.ScrubReport, error) {
	if len(data) == 0 {
		return nil, nil, core.NewError("scrub metadata", "", core.ErrEmptyInput)
	}
	return codec.ScrubMetadata(data, opts)
}

// ScrubMetadataFile reads an image file and returns its scrubbed bytes without
// modifying the file on disk.
func ScrubMetadataFile(path string, opts core.ScrubOptions) ([]byte, *core.ScrubReport, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil, core.NewError("scrub metadata", "path is empty", core.ErrInvalidOption)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, core.NewError("scrub metadata", err.Error(), nil)
	}
	return ScrubMetadata(data, opts)
}

// EditMetadata updates bounded descriptive metadata in a JPEG, PNG or WebP
// container without decoding or re-encoding pixel data.
func EditMetadata(data []byte, edit core.MetadataEdit) ([]byte, *core.MetadataReport, error) {
	if len(data) == 0 {
		return nil, nil, core.NewError("edit metadata", "", core.ErrEmptyInput)
	}
	return codec.EditMetadata(data, edit)
}

// EditMetadataFile reads an image file and returns its edited bytes without
// modifying the file on disk.
func EditMetadataFile(path string, edit core.MetadataEdit) ([]byte, *core.MetadataReport, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil, core.NewError("edit metadata", "path is empty", core.ErrInvalidOption)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, core.NewError("edit metadata", err.Error(), nil)
	}
	return EditMetadata(data, edit)
}

// ReadMetadataReader reads header metadata from an io.Reader.
func ReadMetadataReader(r io.Reader, options ...core.LoadOption) (core.ImageMetadata, error) {
	if r == nil {
		return core.ImageMetadata{}, core.NewError("metadata", "reader is nil", core.ErrInvalidOption)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return core.ImageMetadata{}, core.NewError("metadata", "read input", err)
	}
	return ReadMetadata(data, options...)
}

// ReadSize reads the stored pixel dimensions from encoded bytes.
func ReadSize(data []byte, options ...core.LoadOption) (core.Size, error) {
	meta, err := ReadMetadata(data, options...)
	if err != nil {
		return core.Size{}, err
	}
	return meta.Size, nil
}

// ReadSizeReader reads the stored pixel dimensions from an io.Reader.
func ReadSizeReader(r io.Reader, options ...core.LoadOption) (core.Size, error) {
	meta, err := ReadMetadataReader(r, options...)
	if err != nil {
		return core.Size{}, err
	}
	return meta.Size, nil
}

// ReadMetadataFile reads header metadata from an image file.
func ReadMetadataFile(path string, options ...core.LoadOption) (core.ImageMetadata, error) {
	img, err := OpenFile(path, options...)
	if err != nil {
		return core.ImageMetadata{}, err
	}
	defer img.Close()
	return img.Metadata()
}

// ReadSizeFile reads the stored pixel dimensions of an image file.
func ReadSizeFile(path string, options ...core.LoadOption) (core.Size, error) {
	meta, err := ReadMetadataFile(path, options...)
	if err != nil {
		return core.Size{}, err
	}
	return meta.Size, nil
}
