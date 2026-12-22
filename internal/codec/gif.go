package codec

import (
	"bytes"
	"image/gif"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

func decodeGIF(data []byte, cfg LoadOptions) (*Decoded, error) {
	animation, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, core.NewError("decode gif", err.Error(), nil)
	}
	if len(animation.Image) == 0 {
		return nil, core.NewError("decode gif", "GIF has no frames", nil)
	}
	page := 0
	if cfg.Page > 0 {
		page = cfg.Page - 1
	}
	if page >= len(animation.Image) {
		return nil, core.NewError("decode gif", "requested page is out of range", core.ErrInvalidOption)
	}
	img := raster.FromGoImage(animation.Image[page])
	if img == nil {
		return nil, core.NewError("decode gif", "decoder returned no pixels", nil)
	}
	meta := makeMetadata(core.FormatGIF, "gifload", img)
	meta.Pages = len(animation.Image)
	meta.PageHeight = animation.Config.Height
	return &Decoded{Image: img, Metadata: meta, Fields: defaultFieldMap(), Loader: "gifload"}, nil
}

func encodeGIF(img *raster.Image, options core.Options) ([]byte, error) {
	var buffer bytes.Buffer
	if err := gif.Encode(&buffer, toRGBAImage(img), &gif.Options{NumColors: 256}); err != nil {
		return nil, core.NewError("encode gif", err.Error(), nil)
	}
	return buffer.Bytes(), nil
}
