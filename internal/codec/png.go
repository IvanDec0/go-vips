package codec

import (
	"bytes"
	"image/png"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

func decodePNG(data []byte, cfg LoadOptions) (*Decoded, error) {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, core.NewError("decode png", err.Error(), nil)
	}
	img := raster.FromGoImage(source)
	if img == nil {
		return nil, core.NewError("decode png", "decoder returned no pixels", nil)
	}
	meta := makeMetadata(core.FormatPNG, "pngload", img)
	fields := defaultFieldMap()
	if exif := parsePNGEXIF(data); exif != nil {
		meta.EXIF = *exif
		meta.Orientation = exif.Orientation
	}
	return &Decoded{Image: img, Metadata: meta, Fields: fields, Loader: "pngload"}, nil
}

func encodePNG(img *raster.Image, options core.Options) ([]byte, error) {
	level := png.DefaultCompression
	switch {
	case options.Compression <= 0:
		level = png.DefaultCompression
	case options.Compression <= 2:
		level = png.BestSpeed
	case options.Compression >= 8:
		level = png.BestCompression
	}
	encoder := png.Encoder{CompressionLevel: level}
	var buffer bytes.Buffer
	if err := encoder.Encode(&buffer, toRGBAImage(img)); err != nil {
		return nil, core.NewError("encode png", err.Error(), nil)
	}
	return buffer.Bytes(), nil
}
