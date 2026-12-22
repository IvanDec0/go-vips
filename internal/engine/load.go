package engine

import (
	"io"
	"os"
	"strings"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
)

func imageFromDecoded(decoded *codec.Decoded) *Image {
	if decoded == nil || decoded.Image == nil {
		return nil
	}
	meta := decoded.Metadata
	meta.Size = core.Size{Width: decoded.Image.Width, Height: decoded.Image.Height}
	meta.Channels = decoded.Image.Bands
	meta.Alpha = decoded.Image.HasAlpha()
	fields := decoded.Fields
	if fields == nil {
		fields = map[string]codec.Field{}
	}
	return newImage(decoded.Image, meta.Format, decoded.Loader, meta, fields)
}

// OpenBuffer loads an image from encoded bytes. The bytes are decoded into a
// pure-Go pixel buffer, so the caller may reuse or mutate its slice
// immediately.
func OpenBuffer(data []byte, options ...core.LoadOption) (*Image, error) {
	if len(data) == 0 {
		return nil, core.NewError("open buffer", "", core.ErrEmptyInput)
	}
	decoded, err := codec.Decode(data, options...)
	if err != nil {
		return nil, err
	}
	img := imageFromDecoded(decoded)
	if img == nil {
		return nil, core.NewError("open buffer", "decoder returned no image", nil)
	}
	return img, nil
}

// OpenFile reads and decodes an image file.
func OpenFile(path string, options ...core.LoadOption) (*Image, error) {
	if strings.TrimSpace(path) == "" {
		return nil, core.NewError("open file", "path is empty", core.ErrInvalidOption)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, core.NewError("open file", err.Error(), nil)
	}
	return OpenBuffer(data, options...)
}

// OpenReader reads r into memory and opens it as an image.
func OpenReader(r io.Reader, options ...core.LoadOption) (*Image, error) {
	if r == nil {
		return nil, core.NewError("open reader", "reader is nil", core.ErrInvalidOption)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, core.NewError("open reader", "read input", err)
	}
	return OpenBuffer(data, options...)
}
