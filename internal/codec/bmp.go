package codec

import (
	"bytes"
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

func decodeBMP(data []byte, cfg LoadOptions) (*Decoded, error) {
	if len(data) < 54 || data[0] != 'B' || data[1] != 'M' {
		return nil, core.NewError("decode bmp", "invalid BMP header", nil)
	}
	pixelOffset := int(binary.LittleEndian.Uint32(data[10:14]))
	headerSize := int(binary.LittleEndian.Uint32(data[14:18]))
	if headerSize < 40 || 14+headerSize > len(data) {
		return nil, core.NewError("decode bmp", "unsupported BMP header", nil)
	}
	width := int(int32(binary.LittleEndian.Uint32(data[18:22])))
	height := int(int32(binary.LittleEndian.Uint32(data[22:26])))
	planes := binary.LittleEndian.Uint16(data[26:28])
	bpp := int(binary.LittleEndian.Uint16(data[28:30]))
	compression := binary.LittleEndian.Uint32(data[30:34])
	if planes != 1 || width <= 0 || height == 0 || compression != 0 {
		return nil, core.NewError("decode bmp", "unsupported BMP layout", nil)
	}
	topDown := height < 0
	if topDown {
		height = -height
	}
	if height <= 0 || width > 1<<20 || height > 1<<20 {
		return nil, core.NewError("decode bmp", "invalid BMP dimensions", nil)
	}
	var palette [][3]uint8
	if bpp <= 8 {
		entrySize := 4
		if headerSize >= 108 {
			entrySize = 4
		}
		count := 1 << bpp
		paletteStart := 14 + headerSize
		if paletteStart+count*entrySize > len(data) {
			return nil, core.NewError("decode bmp", "truncated BMP palette", nil)
		}
		palette = make([][3]uint8, count)
		for i := 0; i < count; i++ {
			offset := paletteStart + i*entrySize
			palette[i] = [3]uint8{data[offset+2], data[offset+1], data[offset]}
		}
	}
	bands := 3
	if bpp == 32 {
		bands = 4
	}
	rowStride := ((width*bpp + 31) / 32) * 4
	if pixelOffset < 0 || pixelOffset+rowStride*height > len(data) {
		return nil, core.NewError("decode bmp", "truncated BMP pixels", nil)
	}
	out := raster.New(width, height, bands)
	for y := 0; y < height; y++ {
		sourceY := y
		if !topDown {
			sourceY = height - 1 - y
		}
		row := data[pixelOffset+sourceY*rowStride : pixelOffset+(sourceY+1)*rowStride]
		for x := 0; x < width; x++ {
			target := out.At(x, y)
			switch bpp {
			case 24:
				offset := x * 3
				target[0], target[1], target[2] = row[offset+2], row[offset+1], row[offset]
			case 32:
				offset := x * 4
				target[0], target[1], target[2], target[3] = row[offset+2], row[offset+1], row[offset], row[offset+3]
			case 8:
				index := int(row[x])
				if index >= len(palette) {
					index = 0
				}
				target[0], target[1], target[2] = palette[index][0], palette[index][1], palette[index][2]
			case 4:
				byteValue := row[x/2]
				index := int(byteValue >> 4)
				if x%2 == 1 {
					index = int(byteValue & 0x0F)
				}
				if index >= len(palette) {
					index = 0
				}
				target[0], target[1], target[2] = palette[index][0], palette[index][1], palette[index][2]
			case 1:
				byteValue := row[x/8]
				index := int((byteValue >> uint(7-x%8)) & 1)
				if index >= len(palette) {
					index = 0
				}
				target[0], target[1], target[2] = palette[index][0], palette[index][1], palette[index][2]
			default:
				return nil, core.NewError("decode bmp", "unsupported BMP bit depth", core.ErrUnsupportedLoad)
			}
		}
	}
	meta := makeMetadata(core.FormatBMP, "bmpload", out)
	return &Decoded{Image: out, Metadata: meta, Fields: defaultFieldMap(), Loader: "bmpload"}, nil
}

func encodeBMP(img *raster.Image, options core.Options) ([]byte, error) {
	if img == nil {
		return nil, core.NewError("encode bmp", "", core.ErrClosed)
	}
	if img.IsGray() {
		if img.HasAlpha() {
			img = img.ToRGBA()
		} else {
			img = img.ToRGB()
		}
	}
	bands := 3
	if img.HasAlpha() {
		bands = 4
	}
	bpp := bands * 8
	stride := ((img.Width*bpp + 31) / 32) * 4
	pixelSize := stride * img.Height
	fileSize := 14 + 40 + pixelSize
	var buffer bytes.Buffer
	buffer.Grow(fileSize)
	write := func(value any) {
		_ = binary.Write(&buffer, binary.LittleEndian, value)
	}
	buffer.WriteString("BM")
	write(uint32(fileSize))
	write(uint32(0))
	write(uint32(54))
	write(uint32(40))
	write(int32(img.Width))
	write(int32(img.Height))
	write(uint16(1))
	write(uint16(bpp))
	write(uint32(0))
	write(uint32(pixelSize))
	write(int32(2835))
	write(int32(2835))
	write(uint32(0))
	write(uint32(0))
	row := make([]byte, stride)
	for y := img.Height - 1; y >= 0; y-- {
		for i := range row {
			row[i] = 0
		}
		for x := 0; x < img.Width; x++ {
			pixel := img.At(x, y)
			offset := x * bands
			if bands == 4 {
				row[offset] = pixel[2]
				row[offset+1] = pixel[1]
				row[offset+2] = pixel[0]
				row[offset+3] = pixel[3]
			} else {
				row[offset] = pixel[2]
				row[offset+1] = pixel[1]
				row[offset+2] = pixel[0]
			}
		}
		buffer.Write(row)
	}
	if buffer.Len() != fileSize {
		return nil, core.NewError("encode bmp", "unexpected BMP size", nil)
	}
	return buffer.Bytes(), nil
}
