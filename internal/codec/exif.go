package codec

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
)

// tiffTypeSizes maps TIFF field types to the byte width of one value. Unknown
// types have width zero. Type 13 (IFD) is treated as a 4-byte offset.
var tiffTypeSizes = [...]int{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8, 4}

type tiffDoc struct {
	data  []byte
	order binary.ByteOrder
}

type exifEntry struct {
	tag   uint16
	kind  uint16
	count uint32
	field int // offset of the 4-byte value/offset field
}

func newTIFFDoc(data []byte) (*tiffDoc, bool) {
	if len(data) < 8 {
		return nil, false
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, false
	}
	doc := &tiffDoc{data: data, order: order}
	magic, ok := doc.u16(2)
	if !ok || magic != 42 {
		return nil, false
	}
	if _, ok := doc.u32(4); !ok {
		return nil, false
	}
	return doc, true
}

func (d *tiffDoc) u16(offset int) (uint16, bool) {
	if offset < 0 || offset > len(d.data) || len(d.data)-offset < 2 {
		return 0, false
	}
	return d.order.Uint16(d.data[offset : offset+2]), true
}

func (d *tiffDoc) u32(offset int) (uint32, bool) {
	if offset < 0 || offset > len(d.data) || len(d.data)-offset < 4 {
		return 0, false
	}
	return d.order.Uint32(d.data[offset : offset+4]), true
}

// entryBytes returns a view of the entry value. It never allocates based on
// the entry count. If limit is positive and the value is larger, the returned
// slice is capped and truncated is true.
func (d *tiffDoc) entryBytes(entry exifEntry, limit int) (data []byte, truncated bool, ok bool) {
	if int(entry.kind) >= len(tiffTypeSizes) {
		return nil, false, false
	}
	elemSize := tiffTypeSizes[entry.kind]
	if elemSize <= 0 {
		return nil, false, false
	}
	total := uint64(entry.count) * uint64(elemSize)
	if total > uint64(len(d.data)) {
		return nil, false, false
	}
	var start int
	if total <= 4 {
		start = entry.field
		if start < 0 || start > len(d.data) || int(total) > len(d.data)-start {
			return nil, false, false
		}
	} else {
		valueOffset, ok := d.u32(entry.field)
		if !ok || uint64(valueOffset) > uint64(len(d.data)) || total > uint64(len(d.data))-uint64(valueOffset) {
			return nil, false, false
		}
		start = int(valueOffset)
	}
	data = d.data[start : start+int(total)]
	if limit > 0 && len(data) > limit {
		data = data[:limit]
		truncated = true
	}
	return data, truncated, true
}

func (d *tiffDoc) stringValue(entry exifEntry) string {
	raw, _, ok := d.entryBytes(entry, maxEXIFStringBytes)
	if !ok {
		return ""
	}
	return string(bytes.TrimRight(raw, "\x00"))
}

func (d *tiffDoc) intValue(entry exifEntry) int {
	raw, _, ok := d.entryBytes(entry, 8)
	if !ok || len(raw) == 0 {
		return 0
	}
	switch entry.kind {
	case 1, 7:
		return int(raw[0])
	case 6:
		return int(int8(raw[0]))
	case 3, 8:
		if len(raw) >= 2 {
			value := d.order.Uint16(raw[:2])
			if entry.kind == 8 {
				return int(int16(value))
			}
			return int(value)
		}
	case 4, 9, 13:
		if len(raw) >= 4 {
			value := d.order.Uint32(raw[:4])
			if entry.kind == 9 {
				return int(int32(value))
			}
			return int(value)
		}
	case 2:
		value := strings.TrimSpace(string(bytes.TrimRight(raw, "\x00")))
		parsed, err := strconv.Atoi(value)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func (d *tiffDoc) uintValue(entry exifEntry) (uint32, bool) {
	raw, _, ok := d.entryBytes(entry, 8)
	if !ok || len(raw) == 0 {
		return 0, false
	}
	switch entry.kind {
	case 1, 7:
		return uint32(raw[0]), true
	case 3:
		if len(raw) >= 2 {
			return uint32(d.order.Uint16(raw[:2])), true
		}
	case 4, 13:
		if len(raw) >= 4 {
			return d.order.Uint32(raw[:4]), true
		}
	}
	return 0, false
}

func (d *tiffDoc) rationalValues(entry exifEntry, limit int) ([][2]uint32, bool) {
	raw, _, ok := d.entryBytes(entry, limit)
	if !ok {
		return nil, false
	}
	count := int(entry.count)
	if count > limit/8 {
		count = limit / 8
	}
	if count <= 0 {
		return nil, false
	}
	values := make([][2]uint32, 0, count)
	for index := 0; index < count; index++ {
		offset := index * 8
		if offset+8 > len(raw) {
			break
		}
		values = append(values, [2]uint32{
			d.order.Uint32(raw[offset : offset+4]),
			d.order.Uint32(raw[offset+4 : offset+8]),
		})
	}
	return values, len(values) > 0
}

func (d *tiffDoc) rationalString(entry exifEntry) string {
	if entry.kind != 5 && entry.kind != 10 {
		return ""
	}
	values, ok := d.rationalValues(entry, 8)
	if !ok {
		return ""
	}
	num, den := values[0][0], values[0][1]
	if entry.kind == 10 {
		return formatRational(int64(int32(num)), int64(int32(den)))
	}
	return formatRational(int64(num), int64(den))
}

func formatRational(num, den int64) string {
	if den == 0 {
		return fmt.Sprintf("%d/0", num)
	}
	return fmt.Sprintf("%d/%d", num, den)
}

func (d *tiffDoc) rationalFloat(entry exifEntry) (float64, bool) {
	if entry.kind != 5 && entry.kind != 10 {
		return 0, false
	}
	values, ok := d.rationalValues(entry, 8)
	if !ok || values[0][1] == 0 {
		return 0, false
	}
	num := float64(values[0][0])
	den := float64(values[0][1])
	if entry.kind == 10 {
		num = float64(int32(values[0][0]))
		den = float64(int32(values[0][1]))
	}
	if den == 0 {
		return 0, false
	}
	return num / den, true
}

func (d *tiffDoc) rationalListString(entry exifEntry) string {
	if entry.kind != 5 && entry.kind != 10 {
		return ""
	}
	values, ok := d.rationalValues(entry, 8*16)
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(values))
	for _, pair := range values {
		if entry.kind == 10 {
			parts = append(parts, formatRational(int64(int32(pair[0])), int64(int32(pair[1]))))
		} else {
			parts = append(parts, formatRational(int64(pair[0]), int64(pair[1])))
		}
	}
	return strings.Join(parts, ", ")
}

// rationalTriple converts a three-value RATIONAL/SRATIONAL (degrees, minutes,
// seconds) into decimal degrees.
func (d *tiffDoc) rationalTriple(entry exifEntry) (float64, bool) {
	if entry.kind != 5 && entry.kind != 10 {
		return 0, false
	}
	values, ok := d.rationalValues(entry, 24)
	if !ok || len(values) < 3 {
		return 0, false
	}
	parse := func(pair [2]uint32) (float64, float64, bool) {
		if pair[1] == 0 {
			return 0, 0, false
		}
		if entry.kind == 10 {
			return float64(int32(pair[0])), float64(int32(pair[1])), true
		}
		return float64(pair[0]), float64(pair[1]), true
	}
	degNum, degDen, ok := parse(values[0])
	if !ok {
		return 0, false
	}
	minNum, minDen, ok := parse(values[1])
	if !ok {
		return 0, false
	}
	secNum, secDen, ok := parse(values[2])
	if !ok {
		return 0, false
	}
	return degNum/degDen + minNum/minDen/60 + secNum/secDen/3600, true
}

func (d *tiffDoc) gpsRefValue(entry exifEntry) string {
	if entry.kind == 2 {
		return strings.TrimSpace(d.stringValue(entry))
	}
	raw, _, ok := d.entryBytes(entry, 8)
	if !ok || len(raw) == 0 {
		return ""
	}
	switch entry.kind {
	case 1, 7:
		return strconv.Itoa(int(raw[0]))
	case 6:
		return strconv.Itoa(int(int8(raw[0])))
	case 3, 8:
		if len(raw) >= 2 {
			value := d.order.Uint16(raw[:2])
			if entry.kind == 8 {
				return strconv.Itoa(int(int16(value)))
			}
			return strconv.Itoa(int(value))
		}
	case 4, 9:
		if len(raw) >= 4 {
			value := d.order.Uint32(raw[:4])
			if entry.kind == 9 {
				return strconv.Itoa(int(int32(value)))
			}
			return strconv.Itoa(int(value))
		}
	}
	return strings.TrimSpace(string(bytes.TrimRight(raw, "\x00")))
}

// walkIFD iterates entries of one IFD in bounds. It returns the next-IFD
// offset when the full directory header was readable. Malformed or truncated
// entry tables stop iteration and return ok=true with the partial entries;
// only an unreadable IFD header returns ok=false.
func (d *tiffDoc) walkIFD(offset uint32, fn func(exifEntry) bool) (next uint32, ok bool) {
	if uint64(offset) >= uint64(len(d.data)) {
		return 0, false
	}
	start := int(offset)
	if start < 0 || len(d.data)-start < 2 {
		return 0, false
	}
	rawCount := d.order.Uint16(d.data[start : start+2])
	count := int(rawCount)
	if count > maxProbeIFDEntries {
		count = maxProbeIFDEntries
	}
	pos := start + 2
	for index := 0; index < count; index++ {
		if pos < 0 || len(d.data)-pos < 12 {
			return 0, true
		}
		entry := exifEntry{
			tag:   d.order.Uint16(d.data[pos : pos+2]),
			kind:  d.order.Uint16(d.data[pos+2 : pos+4]),
			count: d.order.Uint32(d.data[pos+4 : pos+8]),
			field: pos + 8,
		}
		pos += 12
		if !fn(entry) {
			return 0, true
		}
	}
	if count == int(rawCount) && pos >= 0 && len(d.data)-pos >= 4 {
		next = d.order.Uint32(d.data[pos : pos+4])
	}
	return next, true
}

type exifResult struct {
	exif      core.EXIF
	gps       core.GPS
	thumbnail bool
}

func trimExifPrefix(payload []byte) []byte {
	if len(payload) >= 6 && string(payload[:6]) == "Exif\x00\x00" {
		return payload[6:]
	}
	return payload
}

func parseEXIFResult(payload []byte) (*exifResult, bool) {
	payload = trimExifPrefix(payload)
	doc, ok := newTIFFDoc(payload)
	if !ok {
		return nil, false
	}
	ifd0, ok := doc.u32(4)
	if !ok {
		return nil, false
	}
	return parseEXIFDoc(doc, ifd0)
}

func parseEXIFDoc(doc *tiffDoc, ifd0 uint32) (*exifResult, bool) {
	result := &exifResult{}
	var exifIFD, gpsIFD uint32
	next, ok := doc.walkIFD(ifd0, func(entry exifEntry) bool {
		switch entry.tag {
		case 0x010E:
			result.exif.ImageDescription = doc.stringValue(entry)
		case 0x010F:
			result.exif.Make = doc.stringValue(entry)
		case 0x0110:
			result.exif.Model = doc.stringValue(entry)
		case 0x0112:
			result.exif.Orientation = doc.intValue(entry)
		case 0x011A:
			result.exif.XResolution = doc.rationalString(entry)
		case 0x011B:
			result.exif.YResolution = doc.rationalString(entry)
		case 0x0128:
			result.exif.ResolutionUnit = doc.intValue(entry)
		case 0x0131:
			result.exif.Software = doc.stringValue(entry)
		case 0x0132:
			result.exif.Datetime = doc.stringValue(entry)
		case 0x013B:
			result.exif.Artist = doc.stringValue(entry)
		case 0x0213:
			result.exif.YCbCrPositioning = doc.intValue(entry)
		case 0x8298:
			result.exif.Copyright = doc.stringValue(entry)
		case 0x8769:
			if value, ok := doc.uintValue(entry); ok {
				exifIFD = value
			}
		case 0x8825:
			if value, ok := doc.uintValue(entry); ok {
				gpsIFD = value
			}
		}
		return true
	})
	if !ok {
		return nil, false
	}
	if next != 0 && next != ifd0 && uint64(next) < uint64(len(doc.data)) {
		if count, ok := doc.u16(int(next)); ok && count > 0 {
			result.thumbnail = true
		}
	}
	visited := map[uint32]bool{ifd0: true}
	if exifIFD != 0 && !visited[exifIFD] {
		visited[exifIFD] = true
		var interopIFD uint32
		doc.walkIFD(exifIFD, func(entry exifEntry) bool {
			switch entry.tag {
			case 0x829A:
				result.exif.ExposureTime = doc.rationalString(entry)
			case 0x829D:
				result.exif.FNumber = doc.rationalString(entry)
			case 0x8822:
				result.exif.ExposureProgram = doc.intValue(entry)
			case 0x8827:
				result.exif.ISOSpeedRatings = doc.intValue(entry)
			case 0x9000:
				result.exif.ExifVersion = doc.stringValue(entry)
			case 0x9003:
				result.exif.DateTimeOriginal = doc.stringValue(entry)
			case 0x9004:
				result.exif.DateTimeDigitized = doc.stringValue(entry)
			case 0x9101:
				result.exif.ComponentsConfiguration = doc.stringValue(entry)
			case 0x9201:
				result.exif.ShutterSpeedValue = doc.rationalString(entry)
			case 0x9202:
				result.exif.ApertureValue = doc.rationalString(entry)
			case 0x9203:
				result.exif.BrightnessValue = doc.rationalString(entry)
			case 0x9204:
				result.exif.ExposureBiasValue = doc.rationalString(entry)
			case 0x9207:
				result.exif.MeteringMode = doc.intValue(entry)
			case 0x9209:
				result.exif.Flash = doc.intValue(entry)
			case 0x920A:
				result.exif.FocalLength = doc.rationalString(entry)
			case 0x9214:
				result.exif.SubjectArea = doc.stringValue(entry)
			case 0x927C:
				result.exif.MakerNote = doc.stringValue(entry)
			case 0x9291:
				result.exif.SubSecTimeOriginal = doc.stringValue(entry)
			case 0x9292:
				result.exif.SubSecTimeDigitized = doc.stringValue(entry)
			case 0xA001:
				result.exif.ColorSpace = doc.intValue(entry)
			case 0xA002:
				result.exif.PixelXDimension = doc.intValue(entry)
			case 0xA003:
				result.exif.PixelYDimension = doc.intValue(entry)
			case 0xA005:
				if value, ok := doc.uintValue(entry); ok {
					interopIFD = value
				}
			case 0xA217:
				result.exif.SensingMethod = doc.intValue(entry)
			case 0xA301:
				result.exif.SceneType = doc.stringValue(entry)
			case 0xA402:
				result.exif.ExposureMode = doc.intValue(entry)
			case 0xA403:
				result.exif.WhiteBalance = doc.intValue(entry)
			case 0xA405:
				result.exif.FocalLengthIn35mmFilm = doc.intValue(entry)
			case 0xA406:
				result.exif.SceneCaptureType = doc.intValue(entry)
			}
			return true
		})
		if interopIFD != 0 && !visited[interopIFD] {
			visited[interopIFD] = true
			doc.walkIFD(interopIFD, func(entry exifEntry) bool {
				switch entry.tag {
				case 0x0001:
					result.exif.InteroperabilityIndex = doc.stringValue(entry)
				case 0x0002:
					result.exif.InteroperabilityVersion = doc.stringValue(entry)
				}
				return true
			})
		}
	}
	if gpsIFD != 0 && !visited[gpsIFD] {
		visited[gpsIFD] = true
		parseGPSIFD(doc, gpsIFD, result)
	}
	return result, true
}

func parseGPSIFD(doc *tiffDoc, offset uint32, result *exifResult) {
	var latRef, lonRef, altRef string
	var latitude, longitude, altitude float64
	var latOK, lonOK, altOK, any bool
	doc.walkIFD(offset, func(entry exifEntry) bool {
		switch entry.tag {
		case 0x0001:
			latRef = doc.stringValue(entry)
			result.exif.GPSLatitudeRef = latRef
			any = true
		case 0x0002:
			result.exif.GPSLatitude = doc.rationalListString(entry)
			if value, ok := doc.rationalTriple(entry); ok {
				latitude, latOK = value, true
			}
			any = true
		case 0x0003:
			lonRef = doc.stringValue(entry)
			result.exif.GPSLongitudeRef = lonRef
			any = true
		case 0x0004:
			result.exif.GPSLongitude = doc.rationalListString(entry)
			if value, ok := doc.rationalTriple(entry); ok {
				longitude, lonOK = value, true
			}
			any = true
		case 0x0005:
			altRef = doc.gpsRefValue(entry)
			result.exif.GPSAltitudeRef = altRef
			any = true
		case 0x0006:
			result.exif.GPSAltitude = doc.rationalString(entry)
			if value, ok := doc.rationalFloat(entry); ok {
				altitude, altOK = value, true
			}
			any = true
		case 0x000C:
			result.exif.GPSSpeedRef = doc.stringValue(entry)
			any = true
		case 0x000D:
			result.exif.GPSSpeed = doc.rationalString(entry)
			any = true
		case 0x0010:
			result.exif.GPSImgDirectionRef = doc.stringValue(entry)
			any = true
		case 0x0011:
			result.exif.GPSImgDirection = doc.rationalString(entry)
			any = true
		case 0x0017:
			result.exif.GPSDestBearingRef = doc.stringValue(entry)
			any = true
		case 0x0018:
			result.exif.GPSDestBearing = doc.rationalString(entry)
			any = true
		case 0x001D:
			result.exif.GPSDateStamp = doc.stringValue(entry)
			any = true
		}
		return true
	})
	if !any {
		return
	}
	gps := core.GPS{
		Present:      true,
		LatitudeRef:  latRef,
		LongitudeRef: lonRef,
		AltitudeRef:  altRef,
	}
	if latOK {
		if strings.EqualFold(strings.TrimSpace(latRef), "S") {
			latitude = -latitude
		}
		gps.Latitude = latitude
	}
	if lonOK {
		if strings.EqualFold(strings.TrimSpace(lonRef), "W") {
			longitude = -longitude
		}
		gps.Longitude = longitude
	}
	if altOK {
		if strings.TrimSpace(altRef) == "1" {
			altitude = -altitude
		}
		gps.Altitude = altitude
	}
	result.gps = gps
}

func parseEXIFPayload(payload []byte) *core.EXIF {
	result, ok := parseEXIFResult(payload)
	if !ok {
		return nil
	}
	return &result.exif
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
			return parseEXIFPayload(payload)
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
