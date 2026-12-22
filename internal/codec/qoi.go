package codec

import (
	"bytes"
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

func qoiHash(pixel [4]uint8) int {
	return (int(pixel[0])*3 + int(pixel[1])*5 + int(pixel[2])*7 + int(pixel[3])*11) % 64
}

func decodeQOI(data []byte, cfg LoadOptions) (*Decoded, error) {
	if len(data) < 14 || string(data[:4]) != "qoif" {
		return nil, core.NewError("decode qoi", "invalid QOI header", nil)
	}
	width := int(binary.BigEndian.Uint32(data[4:8]))
	height := int(binary.BigEndian.Uint32(data[8:12]))
	channels := int(data[12])
	if width <= 0 || height <= 0 || (channels != 3 && channels != 4) {
		return nil, core.NewError("decode qoi", "invalid QOI dimensions or channels", nil)
	}
	out := raster.New(width, height, channels)
	index := make([][4]uint8, 64)
	pixel := [4]uint8{0, 0, 0, 255}
	offset := 14
	run := 0
	readByte := func() (byte, bool) {
		if offset >= len(data) {
			return 0, false
		}
		value := data[offset]
		offset++
		return value, true
	}
	for i := 0; i < width*height; i++ {
		if run > 0 {
			run--
		} else {
			byteValue, ok := readByte()
			if !ok {
				return nil, core.NewError("decode qoi", "truncated QOI chunk", nil)
			}
			switch {
			case byteValue == 0xFE:
				r, ok1 := readByte()
				g, ok2 := readByte()
				b, ok3 := readByte()
				if !ok1 || !ok2 || !ok3 {
					return nil, core.NewError("decode qoi", "truncated QOI RGB chunk", nil)
				}
				pixel[0], pixel[1], pixel[2] = r, g, b
			case byteValue == 0xFF:
				r, ok1 := readByte()
				g, ok2 := readByte()
				b, ok3 := readByte()
				a, ok4 := readByte()
				if !ok1 || !ok2 || !ok3 || !ok4 {
					return nil, core.NewError("decode qoi", "truncated QOI RGBA chunk", nil)
				}
				pixel = [4]uint8{r, g, b, a}
			case byteValue&0xC0 == 0x00:
				pixel = index[byteValue&0x3F]
			case byteValue&0xC0 == 0x40:
				pixel[0] += uint8((byteValue>>4)&0x03) - 2
				pixel[1] += uint8((byteValue>>2)&0x03) - 2
				pixel[2] += uint8(byteValue&0x03) - 2
			case byteValue&0xC0 == 0x80:
				dg := uint8(byteValue&0x3F) - 32
				next, ok := readByte()
				if !ok {
					return nil, core.NewError("decode qoi", "truncated QOI LUMA chunk", nil)
				}
				dr := uint8((next>>4)&0x0F) - 8
				db := uint8(next&0x0F) - 8
				pixel[0] += dr + dg
				pixel[1] += dg
				pixel[2] += db + dg
			default:
				run = int(byteValue & 0x3F)
			}
			index[qoiHash(pixel)] = pixel
		}
		x, y := i%width, i/width
		target := out.At(x, y)
		target[0], target[1], target[2] = pixel[0], pixel[1], pixel[2]
		if channels == 4 {
			target[3] = pixel[3]
		}
	}
	meta := makeMetadata(core.FormatQOI, "qoiload", out)
	return &Decoded{Image: out, Metadata: meta, Fields: defaultFieldMap(), Loader: "qoiload"}, nil
}

func encodeQOI(img *raster.Image, options core.Options) ([]byte, error) {
	if img == nil {
		return nil, core.NewError("encode qoi", "", core.ErrClosed)
	}
	rgba := img.ToRGBA()
	channels := 4
	if !img.HasAlpha() {
		channels = 3
	}
	var buffer bytes.Buffer
	buffer.WriteString("qoif")
	var header [10]byte
	binary.BigEndian.PutUint32(header[0:4], uint32(rgba.Width))
	binary.BigEndian.PutUint32(header[4:8], uint32(rgba.Height))
	header[8] = byte(channels)
	header[9] = 0
	buffer.Write(header[:])
	previous := [4]uint8{0, 0, 0, 255}
	run := 0
	for y := 0; y < rgba.Height; y++ {
		for x := 0; x < rgba.Width; x++ {
			pixel := rgba.At(x, y)
			current := [4]uint8{pixel[0], pixel[1], pixel[2], pixel[3]}
			if current == previous {
				run++
				if run == 62 {
					buffer.WriteByte(0xC0 | byte(run-1))
					run = 0
				}
				continue
			}
			if run > 0 {
				buffer.WriteByte(0xC0 | byte(run-1))
				run = 0
			}
			if current[3] == previous[3] {
				buffer.WriteByte(0xFE)
				buffer.WriteByte(current[0])
				buffer.WriteByte(current[1])
				buffer.WriteByte(current[2])
			} else {
				buffer.WriteByte(0xFF)
				buffer.Write(current[:])
			}
			previous = current
		}
	}
	if run > 0 {
		buffer.WriteByte(0xC0 | byte(run-1))
	}
	buffer.Write([]byte{0, 0, 0, 0, 0, 0, 0, 1})
	return buffer.Bytes(), nil
}
