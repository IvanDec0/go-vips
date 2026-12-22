package codec

import (
	"bytes"
	"image/jpeg"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

func decodeJPEG(data []byte, cfg LoadOptions) (*Decoded, error) {
	source, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, core.NewError("decode jpeg", err.Error(), nil)
	}
	img := raster.FromGoImage(source)
	if img == nil {
		return nil, core.NewError("decode jpeg", "decoder returned no pixels", nil)
	}
	meta := makeMetadata(core.FormatJPEG, "jpegload", img)
	fields := defaultFieldMap()
	if exif := parseJPEGEXIF(data); exif != nil {
		meta.EXIF = *exif
		meta.Orientation = exif.Orientation
		if exif.Make != "" {
			fields["exif-ifd0-Make"] = Field{Kind: FieldString, String: exif.Make}
		}
		if exif.Model != "" {
			fields["exif-ifd0-Model"] = Field{Kind: FieldString, String: exif.Model}
		}
		if exif.Orientation != 0 {
			fields["orientation"] = Field{Kind: FieldInt, Int: exif.Orientation}
			fields["exif-ifd0-Orientation"] = Field{Kind: FieldInt, Int: exif.Orientation}
		}
	}
	return &Decoded{Image: img, Metadata: meta, Fields: fields, Loader: "jpegload"}, nil
}

func encodeJPEG(img *raster.Image, options core.Options, fields map[string]Field) ([]byte, error) {
	quality := options.Quality
	if quality < 1 {
		quality = 75
	}
	if quality > 100 {
		quality = 100
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, flattenForOpaque(img), &jpeg.Options{Quality: quality}); err != nil {
		return nil, core.NewError("encode jpeg", err.Error(), nil)
	}
	data := buffer.Bytes()
	if !options.StripMetadata {
		if orientation := metadataOrientation(fields); orientation >= 1 && orientation <= 8 {
			data = injectJPEGOrientation(data, orientation)
		}
	}
	return data, nil
}

func metadataOrientation(fields map[string]Field) int {
	for _, name := range []string{"orientation", "exif-ifd0-Orientation"} {
		if field, ok := fields[name]; ok && field.Kind == FieldInt && field.Int > 0 {
			return field.Int
		}
	}
	return 0
}

func injectJPEGOrientation(data []byte, orientation int) []byte {
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return data
	}
	// Minimal little-endian EXIF IFD0 carrying only Orientation (0x0112).
	payload := make([]byte, 0, 32)
	payload = append(payload, "Exif\x00\x00"...)
	payload = append(payload, 'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00)
	payload = append(payload, 0x01, 0x00) // one IFD entry
	payload = append(payload, 0x12, 0x01) // tag 0x0112
	payload = append(payload, 0x03, 0x00) // SHORT
	payload = append(payload, 0x01, 0x00, 0x00, 0x00)
	payload = append(payload, byte(orientation), byte(orientation>>8), 0x00, 0x00)
	payload = append(payload, 0x00, 0x00, 0x00, 0x00) // next IFD
	segment := make([]byte, 0, 4+len(payload))
	segment = append(segment, 0xFF, 0xE1)
	length := len(payload) + 2
	segment = append(segment, byte(length>>8), byte(length))
	segment = append(segment, payload...)
	out := make([]byte, 0, len(data)+len(segment))
	out = append(out, data[:2]...)
	out = append(out, segment...)
	out = append(out, data[2:]...)
	return out
}
