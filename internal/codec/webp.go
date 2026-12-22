package codec

import (
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

func decodeWebP(data []byte, cfg LoadOptions) (*Decoded, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, core.NewError("decode webp", "invalid WebP container", nil)
	}
	offset := 12
	var lossless []byte
	sawLossy := false
	for offset+8 <= len(data) {
		fourcc := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		if size < 0 || offset+8+size > len(data) {
			return nil, core.NewError("decode webp", "truncated WebP chunk", nil)
		}
		payload := data[offset+8 : offset+8+size]
		switch fourcc {
		case "VP8L":
			lossless = payload
		case "VP8 ":
			sawLossy = true
		}
		offset += 8 + size
		if size%2 == 1 {
			offset++
		}
	}
	if len(lossless) == 0 {
		if sawLossy {
			return nil, core.NewError("decode webp", "lossy VP8 WebP is not supported by the pure-Go decoder", core.ErrUnsupportedLoad)
		}
		return nil, core.NewError("decode webp", "WebP has no VP8L lossless chunk", core.ErrUnsupportedLoad)
	}
	width, height, pixels, alphaUsed, err := decodeVP8LStream(lossless)
	if err != nil {
		return nil, core.NewError("decode webp", err.Error(), nil)
	}
	bands := 3
	if alphaUsed {
		bands = 4
	}
	out := raster.New(width, height, bands)
	for index, pixel := range pixels {
		alpha, red, green, blue := argbChannels(pixel)
		target := out.Pix[index*bands : index*bands+bands]
		target[0], target[1], target[2] = red, green, blue
		if bands == 4 {
			target[3] = alpha
		}
	}
	meta := makeMetadata(core.FormatWebP, "webpload", out)
	meta.Pages = 1
	meta.PageHeight = height
	return &Decoded{Image: out, Metadata: meta, Fields: defaultFieldMap(), Loader: "webpload"}, nil
}

func encodeWebP(img *raster.Image, options core.Options) ([]byte, error) {
	if img == nil {
		return nil, core.NewError("encode webp", "", core.ErrClosed)
	}
	alphaUsed := img.HasAlpha()
	source := img
	if alphaUsed {
		source = img.ToRGBA()
	} else {
		source = img.ToRGB()
	}
	pixels := make([]uint32, source.Width*source.Height)
	for index := 0; index < len(pixels); index++ {
		offset := index * source.Bands
		red := source.Pix[offset]
		green := source.Pix[offset+1]
		blue := source.Pix[offset+2]
		alpha := uint8(255)
		if alphaUsed {
			alpha = source.Pix[offset+3]
		}
		pixels[index] = packARGB(alpha, red, green, blue)
	}
	stream, err := encodeVP8LStream(source.Width, source.Height, pixels, alphaUsed)
	if err != nil {
		return nil, core.NewError("encode webp", err.Error(), nil)
	}
	chunkSize := len(stream)
	paddedSize := chunkSize + chunkSize%2
	riffSize := 4 + 8 + paddedSize
	out := make([]byte, 0, 8+riffSize)
	out = append(out, "RIFF"...)
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(riffSize))
	out = append(out, header[:]...)
	out = append(out, "WEBP"...)
	out = append(out, "VP8L"...)
	binary.LittleEndian.PutUint32(header[:], uint32(chunkSize))
	out = append(out, header[:]...)
	out = append(out, stream...)
	if chunkSize%2 == 1 {
		out = append(out, 0)
	}
	return out, nil
}
