package codec

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
)

type tiffReader struct {
	data  []byte
	order binary.ByteOrder
}

func (r *tiffReader) u16(offset int) (uint16, bool) {
	if offset < 0 || offset+2 > len(r.data) {
		return 0, false
	}
	return r.order.Uint16(r.data[offset : offset+2]), true
}

func (r *tiffReader) u32(offset int) (uint32, bool) {
	if offset < 0 || offset+4 > len(r.data) {
		return 0, false
	}
	return r.order.Uint32(r.data[offset : offset+4]), true
}

type exifEntry struct {
	tag    uint16
	kind   uint16
	count  uint32
	offset int
}

func (r *tiffReader) entryValue(entry exifEntry) ([]byte, bool) {
	sizes := map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 7: 1, 9: 4, 10: 8}
	size, ok := sizes[entry.kind]
	if !ok {
		return nil, false
	}
	total := int(entry.count) * size
	if total < 0 || total > len(r.data) {
		return nil, false
	}
	start := entry.offset
	if total > 4 {
		valueOffset, ok := r.u32(entry.offset)
		if !ok {
			return nil, false
		}
		start = int(valueOffset)
	}
	if start < 0 || start+total > len(r.data) {
		return nil, false
	}
	return r.data[start : start+total], true
}

func (r *tiffReader) stringValue(entry exifEntry) string {
	raw, ok := r.entryValue(entry)
	if !ok {
		return ""
	}
	return strings.TrimRight(string(bytes.TrimRight(raw, "\x00")), "\x00")
}

func (r *tiffReader) intValue(entry exifEntry) int {
	raw, ok := r.entryValue(entry)
	if !ok || len(raw) == 0 {
		return 0
	}
	switch entry.kind {
	case 3:
		if len(raw) >= 2 {
			return int(r.order.Uint16(raw[:2]))
		}
	case 4, 9:
		if len(raw) >= 4 {
			return int(r.order.Uint32(raw[:4]))
		}
	case 1, 7:
		return int(raw[0])
	case 2:
		value := strings.TrimSpace(strings.TrimRight(string(raw), "\x00"))
		var parsed int
		_, _ = fmt.Sscanf(value, "%d", &parsed)
		return parsed
	}
	return 0
}

func (r *tiffReader) rationalString(entry exifEntry) string {
	raw, ok := r.entryValue(entry)
	if !ok || len(raw) < 8 {
		return ""
	}
	num := r.order.Uint32(raw[:4])
	den := r.order.Uint32(raw[4:8])
	if den == 0 {
		return fmt.Sprintf("%d/0", num)
	}
	return fmt.Sprintf("%d/%d", num, den)
}

func (r *tiffReader) rationalFloat(entry exifEntry) float64 {
	raw, ok := r.entryValue(entry)
	if !ok || len(raw) < 8 {
		return 0
	}
	num := float64(r.order.Uint32(raw[:4]))
	den := float64(r.order.Uint32(raw[4:8]))
	if den == 0 {
		return 0
	}
	return num / den
}

func parseEXIFPayload(payload []byte) *core.EXIF {
	if len(payload) < 8 {
		return nil
	}
	var order binary.ByteOrder
	switch string(payload[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil
	}
	reader := &tiffReader{data: payload, order: order}
	magic, ok := reader.u16(2)
	if !ok || magic != 42 {
		return nil
	}
	ifd0, ok := reader.u32(4)
	if !ok {
		return nil
	}
	exif := &core.EXIF{}
	var exifIFD, gpsIFD uint32
	parseIFD := func(offset uint32, handler func(tag uint16, entry exifEntry)) {
		count, ok := reader.u16(int(offset))
		if !ok {
			return
		}
		for i := 0; i < int(count); i++ {
			entryOffset := int(offset) + 2 + i*12
			if entryOffset+12 > len(payload) {
				return
			}
			entry := exifEntry{
				tag:    order.Uint16(payload[entryOffset : entryOffset+2]),
				kind:   order.Uint16(payload[entryOffset+2 : entryOffset+4]),
				count:  order.Uint32(payload[entryOffset+4 : entryOffset+8]),
				offset: entryOffset + 8,
			}
			handler(entry.tag, entry)
		}
	}
	parseIFD(ifd0, func(tag uint16, entry exifEntry) {
		switch tag {
		case 0x010F:
			exif.Make = reader.stringValue(entry)
		case 0x0110:
			exif.Model = reader.stringValue(entry)
		case 0x0112:
			exif.Orientation = reader.intValue(entry)
		case 0x011A:
			exif.XResolution = reader.rationalString(entry)
		case 0x011B:
			exif.YResolution = reader.rationalString(entry)
		case 0x0128:
			exif.ResolutionUnit = reader.intValue(entry)
		case 0x0131:
			exif.Software = reader.stringValue(entry)
		case 0x0132:
			exif.Datetime = reader.stringValue(entry)
		case 0x0213:
			exif.YCbCrPositioning = reader.intValue(entry)
		case 0x8769:
			exifIFD = uint32(reader.intValue(entry))
		case 0x8825:
			gpsIFD = uint32(reader.intValue(entry))
		}
	})
	if exifIFD != 0 {
		parseIFD(exifIFD, func(tag uint16, entry exifEntry) {
			switch tag {
			case 0x829A:
				exif.ExposureTime = reader.rationalString(entry)
			case 0x829D:
				exif.FNumber = reader.rationalString(entry)
			case 0x8822:
				exif.ExposureProgram = reader.intValue(entry)
			case 0x8827:
				exif.ISOSpeedRatings = reader.intValue(entry)
			case 0x9000:
				exif.ExifVersion = reader.stringValue(entry)
			case 0x9003:
				exif.DateTimeOriginal = reader.stringValue(entry)
			case 0x9004:
				exif.DateTimeDigitized = reader.stringValue(entry)
			case 0x9101:
				exif.ComponentsConfiguration = reader.stringValue(entry)
			case 0x9201:
				exif.ShutterSpeedValue = reader.rationalString(entry)
			case 0x9202:
				exif.ApertureValue = reader.rationalString(entry)
			case 0x9203:
				exif.BrightnessValue = reader.rationalString(entry)
			case 0x9204:
				exif.ExposureBiasValue = reader.rationalString(entry)
			case 0x9207:
				exif.MeteringMode = reader.intValue(entry)
			case 0x9209:
				exif.Flash = reader.intValue(entry)
			case 0x920A:
				exif.FocalLength = reader.rationalString(entry)
			case 0x9214:
				exif.SubjectArea = reader.stringValue(entry)
			case 0x927C:
				exif.MakerNote = reader.stringValue(entry)
			case 0x9291:
				exif.SubSecTimeOriginal = reader.stringValue(entry)
			case 0x9292:
				exif.SubSecTimeDigitized = reader.stringValue(entry)
			case 0xA001:
				exif.ColorSpace = reader.intValue(entry)
			case 0xA002:
				exif.PixelXDimension = reader.intValue(entry)
			case 0xA003:
				exif.PixelYDimension = reader.intValue(entry)
			case 0xA217:
				exif.SensingMethod = reader.intValue(entry)
			case 0xA301:
				exif.SceneType = reader.stringValue(entry)
			case 0xA402:
				exif.ExposureMode = reader.intValue(entry)
			case 0xA403:
				exif.WhiteBalance = reader.intValue(entry)
			case 0xA405:
				exif.FocalLengthIn35mmFilm = reader.intValue(entry)
			case 0xA406:
				exif.SceneCaptureType = reader.intValue(entry)
			}
		})
	}
	if gpsIFD != 0 {
		parseIFD(gpsIFD, func(tag uint16, entry exifEntry) {
			switch tag {
			case 0x0001:
				exif.GPSLatitudeRef = reader.stringValue(entry)
			case 0x0002:
				exif.GPSLatitude = reader.stringValue(entry)
			case 0x0003:
				exif.GPSLongitudeRef = reader.stringValue(entry)
			case 0x0004:
				exif.GPSLongitude = reader.stringValue(entry)
			case 0x0005:
				exif.GPSAltitudeRef = reader.stringValue(entry)
			case 0x0006:
				exif.GPSAltitude = reader.rationalString(entry)
			case 0x000C:
				exif.GPSSpeedRef = reader.stringValue(entry)
			case 0x000D:
				exif.GPSSpeed = reader.rationalString(entry)
			case 0x0010:
				exif.GPSImgDirectionRef = reader.stringValue(entry)
			case 0x0011:
				exif.GPSImgDirection = reader.rationalString(entry)
			case 0x0017:
				exif.GPSDestBearingRef = reader.stringValue(entry)
			case 0x0018:
				exif.GPSDestBearing = reader.rationalString(entry)
			case 0x001D:
				exif.GPSDateStamp = reader.stringValue(entry)
			}
		})
	}
	return exif
}

func parseJPEGEXIF(data []byte) *core.EXIF {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil
	}
	offset := 2
	for offset+4 <= len(data) {
		if data[offset] != 0xFF {
			offset++
			continue
		}
		marker := data[offset+1]
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		if marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			offset += 2
			continue
		}
		length := int(binary.BigEndian.Uint16(data[offset+2 : offset+4]))
		if length < 2 || offset+2+length > len(data) {
			break
		}
		payload := data[offset+4 : offset+2+length]
		if marker == 0xE1 && len(payload) > 6 && string(payload[:6]) == "Exif\x00\x00" {
			return parseEXIFPayload(payload[6:])
		}
		offset += 2 + length
	}
	return nil
}

func parsePNGEXIF(data []byte) *core.EXIF {
	if len(data) < 8 || !bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}) {
		return nil
	}
	offset := 8
	for offset+12 <= len(data) {
		length := int(binary.BigEndian.Uint32(data[offset : offset+4]))
		if length < 0 || offset+12+length > len(data) {
			break
		}
		chunkType := string(data[offset+4 : offset+8])
		chunk := data[offset+8 : offset+8+length]
		if chunkType == "eXIf" {
			return parseEXIFPayload(chunk)
		}
		if chunkType == "IEND" {
			break
		}
		offset += 12 + length
	}
	return nil
}
