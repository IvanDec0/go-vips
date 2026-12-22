// Package codec implements pure-Go image decoding, encoding, metadata and EXIF
// parsing. It depends only on the Go standard library.
package codec

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

// FieldKind identifies the type stored in a metadata field.
type FieldKind int

const (
	FieldString FieldKind = iota
	FieldInt
	FieldDouble
)

// Field is a typed metadata field value.
type Field struct {
	Kind   FieldKind
	String string
	Int    int
	Double float64
}

// Decoded is the result of decoding an image buffer.
type Decoded struct {
	Image    *raster.Image
	Metadata core.ImageMetadata
	Fields   map[string]Field
	Loader   string
}

var supportedLoad = map[core.Format]string{
	core.FormatJPEG: "jpegload",
	core.FormatPNG:  "pngload",
	core.FormatGIF:  "gifload",
	core.FormatBMP:  "bmpload",
	core.FormatPPM:  "ppmload",
	core.FormatQOI:  "qoiload",
	core.FormatTIFF: "tiffload",
	core.FormatWebP: "webpload",
	core.FormatSVG:  "svgload",
}

var supportedSave = map[core.Format]string{
	core.FormatJPEG: "jpegsave",
	core.FormatPNG:  "pngsave",
	core.FormatGIF:  "gifsave",
	core.FormatBMP:  "bmpsave",
	core.FormatPPM:  "ppmsave",
	core.FormatQOI:  "qoisave",
	core.FormatTIFF: "tiffsave",
	core.FormatWebP: "webpsave",
}

// IsLoadSupported reports whether the pure-Go codec can decode format.
func IsLoadSupported(format core.Format) bool {
	_, ok := supportedLoad[format]
	return ok
}

// IsSaveSupported reports whether the pure-Go codec can encode format.
func IsSaveSupported(format core.Format) bool {
	_, ok := supportedSave[format]
	return ok
}

// SupportedFormats returns the loadable formats in stable order.
func SupportedFormats() []core.Format {
	var out []core.Format
	for _, format := range core.AllFormats() {
		if IsLoadSupported(format) {
			out = append(out, format)
		}
	}
	return out
}

// LoadOptions is the resolved set of loader options.
type LoadOptions struct {
	Access       core.AccessMode
	FailOn       core.FailOn
	Shrink       int
	Page         int
	OptionString string
	Scale        float64
}

// ResolveLoadOptions applies functional options.
func ResolveLoadOptions(options []core.LoadOption) LoadOptions {
	var cfg core.LoadOptions
	for _, option := range options {
		if option != nil {
			option(&cfg)
		}
	}
	resolved := LoadOptions{Access: cfg.Access, FailOn: cfg.FailOn, Shrink: cfg.Shrink, Page: cfg.Page, OptionString: cfg.OptionString, Scale: 1}
	for _, part := range strings.Split(cfg.OptionString, ",") {
		part = strings.TrimSpace(part)
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(strings.ToLower(key)) {
		case "shrink":
			var parsed int
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &parsed); err == nil && parsed > 0 {
				resolved.Shrink = parsed
			}
		case "page":
			var parsed int
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &parsed); err == nil && parsed >= 0 {
				resolved.Page = parsed + 1
			}
		case "scale":
			var parsed float64
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%g", &parsed); err == nil && parsed > 0 {
				resolved.Scale = parsed
			}
		case "dpi":
			var parsed float64
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%g", &parsed); err == nil && parsed > 0 {
				resolved.Scale *= parsed / 72
			}
		}
	}
	return resolved
}

// Decode decodes an image buffer. The returned raster image is 8-bit.
func Decode(data []byte, options ...core.LoadOption) (*Decoded, error) {
	if len(data) == 0 {
		return nil, core.NewError("decode", "", core.ErrEmptyInput)
	}
	format := core.DetectFormat(data)
	if format == core.FormatUnknown {
		return nil, core.NewError("decode", "", core.ErrUnsupportedFormat)
	}
	if !IsLoadSupported(format) {
		return nil, core.NewError("decode", "format "+format.String()+" is not supported by the pure-Go codec", core.ErrUnsupportedLoad)
	}
	cfg := ResolveLoadOptions(options)
	var decoded *Decoded
	var err error
	switch format {
	case core.FormatJPEG:
		decoded, err = decodeJPEG(data, cfg)
	case core.FormatPNG:
		decoded, err = decodePNG(data, cfg)
	case core.FormatGIF:
		decoded, err = decodeGIF(data, cfg)
	case core.FormatBMP:
		decoded, err = decodeBMP(data, cfg)
	case core.FormatPPM:
		decoded, err = decodePPM(data, cfg)
	case core.FormatQOI:
		decoded, err = decodeQOI(data, cfg)
	case core.FormatTIFF:
		decoded, err = decodeTIFF(data, cfg)
	case core.FormatWebP:
		decoded, err = decodeWebP(data, cfg)
	case core.FormatSVG:
		decoded, err = decodeSVG(data, cfg)
	}
	if err != nil {
		return nil, err
	}
	if decoded == nil || decoded.Image == nil {
		return nil, core.NewError("decode", "decoder returned no image", nil)
	}
	if cfg.Shrink > 1 {
		width := decoded.Image.Width / cfg.Shrink
		height := decoded.Image.Height / cfg.Shrink
		if width < 1 {
			width = 1
		}
		if height < 1 {
			height = 1
		}
		decoded.Image = raster.Resize(decoded.Image, width, height, core.InterpolatorBilinear)
		decoded.Metadata.Size = core.Size{Width: width, Height: height}
	}
	decoded.Metadata.Channels = decoded.Image.Bands
	decoded.Metadata.Alpha = decoded.Image.HasAlpha()
	decoded.Metadata.Size = core.Size{Width: decoded.Image.Width, Height: decoded.Image.Height}
	return decoded, nil
}

// Encode encodes an image with the given format and options.
func Encode(img *raster.Image, format core.Format, options core.Options) ([]byte, error) {
	return EncodeWithFields(img, format, options, nil)
}

// EncodeWithFields encodes an image and optionally writes supported metadata
// fields (currently JPEG EXIF orientation) when StripMetadata is false.
func EncodeWithFields(img *raster.Image, format core.Format, options core.Options, fields map[string]Field) ([]byte, error) {
	if img == nil {
		return nil, core.NewError("encode", "", core.ErrClosed)
	}
	if format == core.FormatUnknown {
		return nil, core.NewError("encode", "output format is unknown", core.ErrUnsupportedSave)
	}
	if !IsSaveSupported(format) {
		return nil, core.NewError("encode", "format "+format.String()+" is not supported by the pure-Go codec", core.ErrUnsupportedSave)
	}
	switch format {
	case core.FormatJPEG:
		return encodeJPEG(img, options, fields)
	case core.FormatPNG:
		return encodePNG(img, options)
	case core.FormatGIF:
		return encodeGIF(img, options)
	case core.FormatBMP:
		return encodeBMP(img, options)
	case core.FormatPPM:
		return encodePPM(img, options)
	case core.FormatQOI:
		return encodeQOI(img, options)
	case core.FormatTIFF:
		return encodeTIFF(img, options)
	case core.FormatWebP:
		return encodeWebP(img, options)
	default:
		return nil, core.NewError("encode", "format "+format.String()+" cannot be saved", core.ErrUnsupportedSave)
	}
}

func makeMetadata(format core.Format, loader string, img *raster.Image) core.ImageMetadata {
	space := "srgb"
	if img.IsGray() {
		space = "b-w"
	}
	return core.ImageMetadata{
		Size:        core.Size{Width: img.Width, Height: img.Height},
		Channels:    img.Bands,
		Alpha:       img.HasAlpha(),
		Type:        format.String(),
		Format:      format,
		Space:       space,
		Colourspace: space,
		Pages:       1,
		PageHeight:  img.Height,
		DensityX:    72,
		DensityY:    72,
		Loader:      loader,
	}
}

func defaultFieldMap() map[string]Field { return map[string]Field{} }

func decodeStdImage(data []byte, format core.Format, loader string, decode func(io.Reader) (image.Image, error), cfg LoadOptions) (*Decoded, error) {
	source, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, core.NewError("decode "+format.String(), err.Error(), nil)
	}
	rasterImage := raster.FromGoImage(source)
	if rasterImage == nil {
		return nil, core.NewError("decode "+format.String(), "decoder returned no pixels", nil)
	}
	meta := makeMetadata(format, loader, rasterImage)
	return &Decoded{Image: rasterImage, Metadata: meta, Fields: defaultFieldMap(), Loader: loader}, nil
}

func toRGBAImage(img *raster.Image) image.Image {
	if img == nil {
		return nil
	}
	if img.IsGray() && !img.HasAlpha() {
		return img.ToGoImage()
	}
	return img.ToNRGBA()
}

func flattenForOpaque(img *raster.Image) image.Image {
	if img == nil {
		return nil
	}
	if img.HasAlpha() {
		return img.Flatten(color.NRGBA{A: 255}).ToGoImage()
	}
	return img.ToGoImage()
}
