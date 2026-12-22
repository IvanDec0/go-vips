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

func encodeJPEG(img *raster.Image, options core.Options) ([]byte, error) {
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
	return buffer.Bytes(), nil
}
