package vips_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

const probeTestXMP = `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/" dc:creator="Tester"/></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`

var (
	probePNGSignature  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	probeDefaultLat    = [3][2]uint32{{37, 1}, {46, 1}, {30, 1}}
	probeDefaultLon    = [3][2]uint32{{122, 1}, {25, 1}, {10, 1}}
	probeDefaultAlt    = [2]uint32{1234, 10}
	probeDefaultOrient = 6
)

type probeTIFFEntry struct {
	tag    uint16
	kind   uint16
	count  uint32
	value  []byte
	target string
}

type probeTIFFDir struct {
	name    string
	entries []probeTIFFEntry
	next    string
}

type probeTIFFLayout struct {
	offset int
	extra  []int
}

func probeTIFFASCII(tag uint16, value string) probeTIFFEntry {
	data := append([]byte(value), 0)
	return probeTIFFEntry{tag: tag, kind: 2, count: uint32(len(data)), value: data}
}

func probeTIFFByte(tag uint16, values ...byte) probeTIFFEntry {
	data := append([]byte(nil), values...)
	return probeTIFFEntry{tag: tag, kind: 1, count: uint32(len(data)), value: data}
}

func probeTIFFShort(order binary.ByteOrder, tag uint16, values ...uint16) probeTIFFEntry {
	data := make([]byte, len(values)*2)
	for index, value := range values {
		order.PutUint16(data[index*2:], value)
	}
	return probeTIFFEntry{tag: tag, kind: 3, count: uint32(len(values)), value: data}
}

func probeTIFFLong(order binary.ByteOrder, tag uint16, values ...uint32) probeTIFFEntry {
	data := make([]byte, len(values)*4)
	for index, value := range values {
		order.PutUint32(data[index*4:], value)
	}
	return probeTIFFEntry{tag: tag, kind: 4, count: uint32(len(values)), value: data}
}

func probeTIFFRational(order binary.ByteOrder, tag uint16, pairs ...[2]uint32) probeTIFFEntry {
	data := make([]byte, len(pairs)*8)
	for index, pair := range pairs {
		order.PutUint32(data[index*8:], pair[0])
		order.PutUint32(data[index*8+4:], pair[1])
	}
	return probeTIFFEntry{tag: tag, kind: 5, count: uint32(len(pairs)), value: data}
}

func probeTIFFUndefined(tag uint16, data []byte) probeTIFFEntry {
	return probeTIFFEntry{tag: tag, kind: 7, count: uint32(len(data)), value: append([]byte(nil), data...)}
}

func probeTIFFPointer(tag uint16, target string) probeTIFFEntry {
	return probeTIFFEntry{tag: tag, kind: 4, count: 1, target: target}
}

func probeBuildTIFF(order binary.ByteOrder, ifd0 string, dirs []probeTIFFDir) []byte {
	layouts := make([]probeTIFFLayout, len(dirs))
	cursor := 8
	for index := range dirs {
		if cursor%2 != 0 {
			cursor++
		}
		layouts[index].offset = cursor
		layouts[index].extra = make([]int, len(dirs[index].entries))
		for entryIndex := range layouts[index].extra {
			layouts[index].extra[entryIndex] = -1
		}
		cursor += 2 + len(dirs[index].entries)*12 + 4
	}
	if cursor%2 != 0 {
		cursor++
	}
	extraCursor := cursor
	for index := range dirs {
		for entryIndex, entry := range dirs[index].entries {
			if entry.target == "" && len(entry.value) > 4 {
				if extraCursor%2 != 0 {
					extraCursor++
				}
				layouts[index].extra[entryIndex] = extraCursor
				extraCursor += len(entry.value)
			}
		}
	}
	buf := make([]byte, extraCursor)
	if order == binary.LittleEndian {
		copy(buf[:2], "II")
	} else {
		copy(buf[:2], "MM")
	}
	order.PutUint16(buf[2:4], 42)
	offsets := make(map[string]int, len(dirs))
	for index := range dirs {
		offsets[dirs[index].name] = layouts[index].offset
	}
	ifd0Offset, ok := offsets[ifd0]
	if !ok {
		panic("test TIFF missing IFD0")
	}
	order.PutUint32(buf[4:8], uint32(ifd0Offset))
	for index := range dirs {
		dir := dirs[index]
		layout := layouts[index]
		pos := layout.offset
		order.PutUint16(buf[pos:pos+2], uint16(len(dir.entries)))
		pos += 2
		for entryIndex, entry := range dir.entries {
			order.PutUint16(buf[pos:pos+2], entry.tag)
			order.PutUint16(buf[pos+2:pos+4], entry.kind)
			order.PutUint32(buf[pos+4:pos+8], entry.count)
			field := buf[pos+8 : pos+12]
			switch {
			case entry.target != "":
				targetOffset, ok := offsets[entry.target]
				if !ok {
					panic("test TIFF missing target IFD")
				}
				order.PutUint32(field, uint32(targetOffset))
			case len(entry.value) <= 4:
				copy(field, entry.value)
			default:
				order.PutUint32(field, uint32(layout.extra[entryIndex]))
			}
			pos += 12
		}
		if dir.next != "" {
			nextOffset, ok := offsets[dir.next]
			if !ok {
				panic("test TIFF missing next IFD")
			}
			order.PutUint32(buf[pos:pos+4], uint32(nextOffset))
		}
	}
	for index := range dirs {
		layout := layouts[index]
		for entryIndex, entry := range dirs[index].entries {
			if layout.extra[entryIndex] >= 0 {
				copy(buf[layout.extra[entryIndex]:], entry.value)
			}
		}
	}
	return buf
}

func probeDefaultDirs(order binary.ByteOrder, orientation int, latRef, lonRef string, latPairs, lonPairs [3][2]uint32, altRef byte, altPair [2]uint32) []probeTIFFDir {
	ifd0 := probeTIFFDir{
		name: "ifd0",
		entries: []probeTIFFEntry{
			probeTIFFASCII(0x010E, "Test image"),
			probeTIFFASCII(0x010F, "TestCam"),
			probeTIFFASCII(0x0110, "Model X"),
			probeTIFFShort(order, 0x0112, uint16(orientation)),
			probeTIFFRational(order, 0x011A, [2]uint32{72, 1}),
			probeTIFFRational(order, 0x011B, [2]uint32{72, 1}),
			probeTIFFShort(order, 0x0128, 2),
			probeTIFFASCII(0x0131, "go-vips-test"),
			probeTIFFASCII(0x0132, "2026:12:28 10:00:00"),
			probeTIFFASCII(0x013B, "Tester"),
			probeTIFFASCII(0x8298, "Copyright Test"),
			probeTIFFPointer(0x8769, "exif"),
			probeTIFFPointer(0x8825, "gps"),
		},
		next: "thumb",
	}
	exif := probeTIFFDir{
		name: "exif",
		entries: []probeTIFFEntry{
			probeTIFFRational(order, 0x829A, [2]uint32{1, 125}),
			probeTIFFRational(order, 0x829D, [2]uint32{28, 10}),
			probeTIFFShort(order, 0x8827, 200),
			probeTIFFASCII(0x9003, "2026:12:28 10:00:00"),
			probeTIFFLong(order, 0xA002, 320),
			probeTIFFLong(order, 0xA003, 200),
			probeTIFFPointer(0xA005, "interop"),
		},
	}
	interop := probeTIFFDir{
		name: "interop",
		entries: []probeTIFFEntry{
			probeTIFFASCII(0x0001, "R98"),
			probeTIFFUndefined(0x0002, []byte("0100")),
		},
	}
	gps := probeTIFFDir{
		name: "gps",
		entries: []probeTIFFEntry{
			probeTIFFASCII(0x0001, latRef),
			probeTIFFRational(order, 0x0002, latPairs[:]...),
			probeTIFFASCII(0x0003, lonRef),
			probeTIFFRational(order, 0x0004, lonPairs[:]...),
			probeTIFFByte(0x0005, altRef),
			probeTIFFRational(order, 0x0006, altPair),
		},
	}
	thumb := probeTIFFDir{
		name: "thumb",
		entries: []probeTIFFEntry{
			probeTIFFLong(order, 256, 160),
			probeTIFFLong(order, 257, 120),
		},
	}
	return []probeTIFFDir{ifd0, exif, interop, gps, thumb}
}

func orderTag(tag uint16) uint16 { return tag }

func probeDefaultTIFF(order binary.ByteOrder) []byte {
	dirs := probeDefaultDirs(order, probeDefaultOrient, "N", "W", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt)
	return probeBuildTIFF(order, "ifd0", dirs)
}

func probeBuildTIFFImage(order binary.ByteOrder, width, height int, dirs []probeTIFFDir, xmp, iptc, icc []byte) []byte {
	entries := append([]probeTIFFEntry(nil), dirs[0].entries...)
	entries = append(entries,
		probeTIFFLong(order, 256, uint32(width)),
		probeTIFFLong(order, 257, uint32(height)),
	)
	if len(xmp) > 0 {
		entries = append(entries, probeTIFFUndefined(700, xmp))
	}
	if len(iptc) > 0 {
		entries = append(entries, probeTIFFUndefined(33723, iptc))
	}
	if len(icc) > 0 {
		entries = append(entries, probeTIFFUndefined(34675, icc))
	}
	dirs = append([]probeTIFFDir(nil), dirs...)
	dirs[0] = probeTIFFDir{name: dirs[0].name, entries: entries, next: dirs[0].next}
	return probeBuildTIFF(order, "ifd0", dirs)
}

func probeTestICC() []byte {
	const description = "Test Profile"
	desc := make([]byte, 12+len(description)+1)
	copy(desc[0:4], "desc")
	binary.BigEndian.PutUint32(desc[8:12], uint32(len(description)+1))
	copy(desc[12:], description)
	profile := make([]byte, 144+len(desc))
	binary.BigEndian.PutUint32(profile[0:4], uint32(len(profile)))
	copy(profile[36:40], "acsp")
	binary.BigEndian.PutUint32(profile[128:132], 1)
	copy(profile[132:136], "desc")
	binary.BigEndian.PutUint32(profile[136:140], 144)
	binary.BigEndian.PutUint32(profile[140:144], uint32(len(desc)))
	copy(profile[144:], desc)
	return profile
}

func probeIPTCData() []byte {
	var out []byte
	add := func(record, dataset byte, value string) {
		out = append(out, 0x1C, record, dataset, byte(len(value)>>8), byte(len(value)))
		out = append(out, value...)
	}
	add(2, 5, "Sunset Title")
	add(2, 25, "landscape")
	add(2, 25, "sunset")
	add(2, 55, "20261228")
	add(2, 80, "Ada Lovelace")
	add(2, 90, "Madrid")
	add(2, 101, "Spain")
	add(2, 105, "Sunset Headline")
	add(2, 110, "Credit Line")
	add(2, 115, "Source Line")
	add(2, 116, "Copyright Test")
	add(2, 120, "A test caption")
	return out
}

func probeJPEGSegment(marker byte, payload []byte) []byte {
	length := len(payload) + 2
	out := make([]byte, 0, 4+len(payload))
	out = append(out, 0xFF, marker, byte(length>>8), byte(length))
	out = append(out, payload...)
	return out
}

func probePhotoshopIPTC(iptc []byte) []byte {
	out := append([]byte(nil), []byte("Photoshop 3.0\x00")...)
	out = append(out, "8BIM"...)
	out = append(out, 0x04, 0x04, 0x00, 0x00)
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(iptc)))
	out = append(out, size[:]...)
	out = append(out, iptc...)
	if len(iptc)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func probeJPEGICCSegments(profile []byte) []byte {
	var out []byte
	const parts = 2
	partSize := (len(profile) + parts - 1) / parts
	if partSize < 1 {
		partSize = 1
	}
	for seq := 1; seq <= parts; seq++ {
		start := (seq - 1) * partSize
		if start > len(profile) {
			start = len(profile)
		}
		end := start + partSize
		if end > len(profile) {
			end = len(profile)
		}
		payload := append([]byte(nil), []byte("ICC_PROFILE\x00")...)
		payload = append(payload, byte(seq), byte(parts))
		payload = append(payload, profile[start:end]...)
		out = append(out, probeJPEGSegment(0xE2, payload)...)
	}
	return out
}

func probeBuildJPEG(exifTIFF, xmp, iptc, icc []byte, comment string, width, height int) []byte {
	out := []byte{0xFF, 0xD8}
	if len(exifTIFF) > 0 {
		payload := append([]byte("Exif\x00\x00"), exifTIFF...)
		out = append(out, probeJPEGSegment(0xE1, payload)...)
	}
	if len(xmp) > 0 {
		payload := append([]byte("http://ns.adobe.com/xap/1.0/\x00"), xmp...)
		out = append(out, probeJPEGSegment(0xE1, payload)...)
	}
	if len(icc) > 0 {
		out = append(out, probeJPEGICCSegments(icc)...)
	}
	if len(iptc) > 0 {
		out = append(out, probeJPEGSegment(0xED, probePhotoshopIPTC(iptc))...)
	}
	if comment != "" {
		out = append(out, probeJPEGSegment(0xFE, []byte(comment))...)
	}
	sof := []byte{
		8, byte(height >> 8), byte(height), byte(width >> 8), byte(width),
		3, 1, 0x22, 0, 2, 0x11, 1, 3, 0x11, 1,
	}
	out = append(out, probeJPEGSegment(0xC0, sof)...)
	out = append(out, 0xFF, 0xDA, 0x00, 0x08, 1, 1, 0, 0, 63, 0)
	out = append(out, bytes.Repeat([]byte{0x55}, 32)...)
	out = append(out, 0xFF, 0xD9)
	return out
}

func probeZlib(data []byte) []byte {
	var buffer bytes.Buffer
	writer := zlib.NewWriter(&buffer)
	_, _ = writer.Write(data)
	_ = writer.Close()
	return buffer.Bytes()
}

func probePNGChunk(chunkType string, data []byte) []byte {
	out := make([]byte, 0, 12+len(data))
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(data)))
	out = append(out, length[:]...)
	out = append(out, chunkType...)
	out = append(out, data...)
	var checksum [4]byte
	binary.BigEndian.PutUint32(checksum[:], crc32.ChecksumIEEE(out[4:]))
	out = append(out, checksum[:]...)
	return out
}

func probePNGIHDR(width, height uint32) []byte {
	payload := make([]byte, 13)
	binary.BigEndian.PutUint32(payload[0:4], width)
	binary.BigEndian.PutUint32(payload[4:8], height)
	payload[8] = 8
	payload[9] = 6
	return probePNGChunk("IHDR", payload)
}

func probePNGTextPayload(keyword, text string) []byte {
	out := append([]byte(keyword), 0)
	return append(out, text...)
}

func probePNGzTXTPayload(keyword, text string) []byte {
	out := append([]byte(keyword), 0, 0)
	return append(out, probeZlib([]byte(text))...)
}

func probePNGiTXTPayload(keyword, language, text string) []byte {
	out := append([]byte(keyword), 0, 0, 0)
	out = append(out, language...)
	out = append(out, 0, 0)
	return append(out, text...)
}

func probeBuildPNG(width, height int, exifTIFF, xmp []byte, comment, zKeyword, zValue string, iccProfile []byte) []byte {
	out := append([]byte(nil), probePNGSignature...)
	out = append(out, probePNGIHDR(uint32(width), uint32(height))...)
	if len(exifTIFF) > 0 {
		out = append(out, probePNGChunk("eXIf", exifTIFF)...)
	}
	if len(xmp) > 0 {
		out = append(out, probePNGChunk("iTXt", probePNGiTXTPayload("XML:com.adobe.xmp", "", string(xmp)))...)
	}
	if comment != "" {
		out = append(out, probePNGChunk("tEXt", probePNGTextPayload("Comment", comment))...)
	}
	if zKeyword != "" {
		out = append(out, probePNGChunk("zTXt", probePNGzTXTPayload(zKeyword, zValue))...)
	}
	if len(iccProfile) > 0 {
		payload := append([]byte("ICC Profile\x00"), 0)
		payload = append(payload, probeZlib(iccProfile)...)
		out = append(out, probePNGChunk("iCCP", payload)...)
	}
	out = append(out, probePNGChunk("IDAT", probeZlib(bytes.Repeat([]byte{0}, 64)))...)
	out = append(out, probePNGChunk("IEND", nil)...)
	return out
}

func probeWebPChunk(fourcc string, payload []byte) []byte {
	out := make([]byte, 0, 8+len(payload)+1)
	out = append(out, fourcc...)
	var length [4]byte
	binary.LittleEndian.PutUint32(length[:], uint32(len(payload)))
	out = append(out, length[:]...)
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func probeWebPTruncatedChunk(fourcc string, declared uint32, payload []byte) []byte {
	out := append([]byte(nil), fourcc...)
	var length [4]byte
	binary.LittleEndian.PutUint32(length[:], declared)
	out = append(out, length[:]...)
	return append(out, payload...)
}

func probeWebPRIFF(chunks ...[]byte) []byte {
	body := append([]byte(nil), []byte("WEBP")...)
	for _, chunk := range chunks {
		body = append(body, chunk...)
	}
	out := append([]byte(nil), []byte("RIFF")...)
	var length [4]byte
	binary.LittleEndian.PutUint32(length[:], uint32(len(body)))
	out = append(out, length[:]...)
	return append(out, body...)
}

func probeVP8X(flags byte, width, height int) []byte {
	payload := make([]byte, 10)
	payload[0] = flags
	widthMinusOne := width - 1
	heightMinusOne := height - 1
	payload[4] = byte(widthMinusOne)
	payload[5] = byte(widthMinusOne >> 8)
	payload[6] = byte(widthMinusOne >> 16)
	payload[7] = byte(heightMinusOne)
	payload[8] = byte(heightMinusOne >> 8)
	payload[9] = byte(heightMinusOne >> 16)
	return payload
}

func probeVP8LHeader(width, height int, alpha bool) []byte {
	bits := uint32(width-1) | uint32(height-1)<<14
	if alpha {
		bits |= 1 << 28
	}
	payload := make([]byte, 5)
	payload[0] = 0x2F
	binary.LittleEndian.PutUint32(payload[1:5], bits)
	return payload
}

func probeVP8LossyHeader(width, height int) []byte {
	payload := make([]byte, 10)
	payload[3], payload[4], payload[5] = 0x9D, 0x01, 0x2A
	binary.LittleEndian.PutUint16(payload[6:8], uint16(width&0x3FFF))
	binary.LittleEndian.PutUint16(payload[8:10], uint16(height&0x3FFF))
	return payload
}

func probeBuildGIF(width, height int, comments []string, xmp []byte, withImage bool) []byte {
	out := append([]byte(nil), []byte("GIF89a")...)
	var value [2]byte
	binary.LittleEndian.PutUint16(value[:], uint16(width))
	out = append(out, value[:]...)
	binary.LittleEndian.PutUint16(value[:], uint16(height))
	out = append(out, value[:]...)
	out = append(out, 0x00, 0x00, 0x00)
	for _, comment := range comments {
		out = append(out, 0x21, 0xFE)
		data := []byte(comment)
		for len(data) > 0 {
			size := len(data)
			if size > 255 {
				size = 255
			}
			out = append(out, byte(size))
			out = append(out, data[:size]...)
			data = data[size:]
		}
		out = append(out, 0x00)
	}
	if len(xmp) > 0 {
		out = append(out, 0x21, 0xFF, 0x0B)
		out = append(out, "XMP DataXMP"...)
		out = append(out, xmp...)
		out = append(out, 0x01)
		for index := 0xFF; index >= 0x01; index-- {
			out = append(out, byte(index))
		}
		out = append(out, 0x00)
	}
	if withImage {
		out = append(out, 0x2C)
		out = append(out, 0, 0, 0, 0)
		binary.LittleEndian.PutUint16(value[:], 10)
		out = append(out, value[:]...)
		out = append(out, value[:]...)
		out = append(out, 0x00)
		out = append(out, 8, 4, 1, 2, 3, 4, 0)
	}
	out = append(out, 0x3B)
	return out
}

func probeRealJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, color.RGBA{R: uint8(x * 7), G: uint8(y * 11), B: 120, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, canvas, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buffer.Bytes()
}

func probeInjectJPEGEXIF(data, exifTIFF []byte) []byte {
	payload := append([]byte("Exif\x00\x00"), exifTIFF...)
	segment := probeJPEGSegment(0xE1, payload)
	out := make([]byte, 0, len(data)+len(segment))
	out = append(out, data[:2]...)
	out = append(out, segment...)
	out = append(out, data[2:]...)
	return out
}

func probeFuzzSeeds() [][]byte {
	exif := probeDefaultTIFF(binary.LittleEndian)
	xmp := []byte(probeTestXMP)
	iptc := probeIPTCData()
	icc := probeTestICC()
	return [][]byte{
		probeBuildJPEG(exif, xmp, iptc, icc, "comment", 32, 24),
		probeBuildPNG(64, 48, exif, xmp, "comment", "Description", "ztext", icc),
		probeWebPRIFF(
			probeWebPChunk("VP8X", probeVP8X(0x3C, 80, 60)),
			probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), exif...)),
			probeWebPChunk("XMP ", xmp),
			probeWebPChunk("ICCP", icc),
			probeWebPChunk("VP8L", probeVP8LHeader(80, 60, true)),
		),
		probeBuildTIFFImage(binary.LittleEndian, 100, 80, probeDefaultDirs(binary.LittleEndian, 6, "N", "W", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt), xmp, iptc, icc),
		probeBuildTIFFImage(binary.BigEndian, 100, 80, probeDefaultDirs(binary.BigEndian, 6, "N", "W", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt), xmp, iptc, icc),
		probeBuildGIF(80, 60, []string{"comment"}, xmp, true),
	}
}

func TestProbeMetadataFormats(t *testing.T) {
	exif := probeDefaultTIFF(binary.LittleEndian)
	xmp := []byte(probeTestXMP)
	iptc := probeIPTCData()
	icc := probeTestICC()

	webpData := probeWebPRIFF(
		probeWebPChunk("VP8X", probeVP8X(0x3C, 800, 600)),
		probeWebPChunk("EXIF", append(append([]byte(nil), []byte("Exif\x00\x00")...), exif...)),
		probeWebPChunk("XMP ", xmp),
		probeWebPChunk("ICCP", icc),
		probeWebPChunk("VP8L", probeVP8LHeader(800, 600, true)),
	)

	cases := []struct {
		name            string
		data            []byte
		wantFormat      vips.Format
		wantWidth       int
		wantHeight      int
		wantOrientation int
		wantEXIF        bool
		wantIPTC        bool
		wantXMP         bool
		wantICC         bool
		wantThumbnail   bool
		wantVP8X        uint8
		wantComments    []string
		check           func(t *testing.T, report *vips.MetadataReport)
	}{
		{
			name:            "jpeg",
			data:            probeBuildJPEG(exif, xmp, iptc, icc, "JPEG comment", 320, 200),
			wantFormat:      vips.FormatJPEG,
			wantWidth:       320,
			wantHeight:      200,
			wantOrientation: 6,
			wantEXIF:        true,
			wantIPTC:        true,
			wantXMP:         true,
			wantICC:         true,
			wantThumbnail:   true,
			wantComments:    []string{"JPEG comment"},
		},
		{
			name:            "png",
			data:            probeBuildPNG(640, 480, exif, xmp, "PNG comment", "Description", "Compressed description", icc),
			wantFormat:      vips.FormatPNG,
			wantWidth:       640,
			wantHeight:      480,
			wantOrientation: 6,
			wantEXIF:        true,
			wantXMP:         true,
			wantICC:         true,
			wantThumbnail:   true,
			wantComments:    []string{"PNG comment", "Compressed description"},
			check: func(t *testing.T, report *vips.MetadataReport) {
				t.Helper()
				if len(report.Text) != 2 {
					t.Fatalf("PNG text entries = %+v, want 2", report.Text)
				}
				foundComment, foundDescription := false, false
				for _, entry := range report.Text {
					switch entry.Keyword {
					case "Comment":
						foundComment = entry.Text == "PNG comment" && !entry.Truncated
					case "Description":
						foundDescription = entry.Text == "Compressed description" && !entry.Truncated
					}
				}
				if !foundComment || !foundDescription {
					t.Fatalf("PNG text entries = %+v", report.Text)
				}
			},
		},
		{
			name:            "webp",
			data:            webpData,
			wantFormat:      vips.FormatWebP,
			wantWidth:       800,
			wantHeight:      600,
			wantOrientation: 6,
			wantEXIF:        true,
			wantXMP:         true,
			wantICC:         true,
			wantThumbnail:   true,
			wantVP8X:        0x3C,
		},
		{
			name:            "tiff",
			data:            probeBuildTIFFImage(binary.LittleEndian, 1024, 768, probeDefaultDirs(binary.LittleEndian, 6, "N", "W", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt), xmp, iptc, icc),
			wantFormat:      vips.FormatTIFF,
			wantWidth:       1024,
			wantHeight:      768,
			wantOrientation: 6,
			wantEXIF:        true,
			wantIPTC:        true,
			wantXMP:         true,
			wantICC:         true,
			wantThumbnail:   true,
		},
		{
			name:            "gif",
			data:            probeBuildGIF(240, 160, []string{"GIF comment one", "GIF comment two"}, xmp, true),
			wantFormat:      vips.FormatGIF,
			wantWidth:       240,
			wantHeight:      160,
			wantOrientation: 0,
			wantXMP:         true,
			wantComments:    []string{"GIF comment one", "GIF comment two"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := vips.ProbeMetadata(tc.data)
			if err != nil {
				t.Fatalf("ProbeMetadata: %v", err)
			}
			if report == nil {
				t.Fatal("ProbeMetadata returned nil report")
			}
			if report.Format != tc.wantFormat {
				t.Fatalf("Format = %s, want %s", report.Format, tc.wantFormat)
			}
			if report.Width != tc.wantWidth || report.Height != tc.wantHeight {
				t.Fatalf("dimensions = %dx%d, want %dx%d", report.Width, report.Height, tc.wantWidth, tc.wantHeight)
			}
			if report.Orientation != tc.wantOrientation {
				t.Fatalf("Orientation = %d, want %d", report.Orientation, tc.wantOrientation)
			}
			if report.Thumbnail != tc.wantThumbnail {
				t.Fatalf("Thumbnail = %v, want %v", report.Thumbnail, tc.wantThumbnail)
			}
			if report.XMP.Present != tc.wantXMP {
				t.Fatalf("XMP.Present = %v, want %v", report.XMP.Present, tc.wantXMP)
			}
			if tc.wantXMP && report.XMP.XML != probeTestXMP {
				t.Fatalf("XMP.XML = %q, want fixture packet", report.XMP.XML)
			}
			if report.ICC.Present != tc.wantICC {
				t.Fatalf("ICC.Present = %v, want %v", report.ICC.Present, tc.wantICC)
			}
			if tc.wantICC {
				if report.ICC.Description != "Test Profile" {
					t.Fatalf("ICC.Description = %q, want Test Profile", report.ICC.Description)
				}
				if report.ICC.Size != len(icc) {
					t.Fatalf("ICC.Size = %d, want %d", report.ICC.Size, len(icc))
				}
				if report.ICC.Truncated {
					t.Fatal("ICC marked truncated for complete fixture")
				}
			}
			for _, want := range tc.wantComments {
				found := false
				for _, comment := range report.Comments {
					if strings.Contains(comment, want) {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("Comments = %v, missing %q", report.Comments, want)
				}
			}
			if report.VP8XFlags != tc.wantVP8X {
				t.Fatalf("VP8XFlags = 0x%02x, want 0x%02x", report.VP8XFlags, tc.wantVP8X)
			}
			if tc.wantEXIF {
				if report.EXIF.Make != "TestCam" || report.EXIF.Model != "Model X" || report.EXIF.Software != "go-vips-test" {
					t.Fatalf("EXIF = %+v", report.EXIF)
				}
				if report.EXIF.ImageDescription != "Test image" || report.EXIF.Artist != "Tester" || report.EXIF.Copyright != "Copyright Test" {
					t.Fatalf("EXIF descriptive fields = %+v", report.EXIF)
				}
				if report.EXIF.InteroperabilityIndex != "R98" || report.EXIF.InteroperabilityVersion != "0100" {
					t.Fatalf("EXIF interop fields = %+v", report.EXIF)
				}
				if report.EXIF.GPSLatitude != "37/1, 46/1, 30/1" || report.EXIF.GPSLongitude != "122/1, 25/1, 10/1" {
					t.Fatalf("EXIF GPS strings = %q, %q", report.EXIF.GPSLatitude, report.EXIF.GPSLongitude)
				}
				if !report.GPS.Present || report.GPS.LatitudeRef != "N" || report.GPS.LongitudeRef != "W" {
					t.Fatalf("GPS = %+v", report.GPS)
				}
				if math.Abs(report.GPS.Latitude-37.775) > 1e-9 {
					t.Fatalf("GPS.Latitude = %v, want 37.775", report.GPS.Latitude)
				}
				if math.Abs(report.GPS.Longitude-(-122.41944444444444)) > 1e-9 {
					t.Fatalf("GPS.Longitude = %v", report.GPS.Longitude)
				}
				if math.Abs(report.GPS.Altitude-123.4) > 1e-9 || report.GPS.AltitudeRef != "0" {
					t.Fatalf("GPS altitude = %v ref=%q", report.GPS.Altitude, report.GPS.AltitudeRef)
				}
			}
			if tc.wantIPTC {
				if !report.IPTC.Present {
					t.Fatal("IPTC.Present = false")
				}
				if report.IPTC.Title != "Sunset Title" || report.IPTC.Byline != "Ada Lovelace" ||
					report.IPTC.Caption != "A test caption" || report.IPTC.Copyright != "Copyright Test" ||
					report.IPTC.DateCreated != "20261228" || report.IPTC.City != "Madrid" ||
					report.IPTC.Country != "Spain" || report.IPTC.Headline != "Sunset Headline" ||
					report.IPTC.Credit != "Credit Line" || report.IPTC.Source != "Source Line" {
					t.Fatalf("IPTC = %+v", report.IPTC)
				}
				if len(report.IPTC.Keywords) != 2 || report.IPTC.Keywords[0] != "landscape" || report.IPTC.Keywords[1] != "sunset" {
					t.Fatalf("IPTC keywords = %v", report.IPTC.Keywords)
				}
			} else if report.IPTC.Present {
				t.Fatalf("unexpected IPTC = %+v", report.IPTC)
			}
			if tc.check != nil {
				tc.check(t, report)
			}
		})
	}
}

func TestProbeMetadataGPSTable(t *testing.T) {
	zeroPairs := [3][2]uint32{{0, 1}, {0, 1}, {0, 1}}
	cases := []struct {
		name        string
		latRef      string
		lonRef      string
		latPairs    [3][2]uint32
		lonPairs    [3][2]uint32
		altRef      byte
		altPair     [2]uint32
		wantLat     float64
		wantLon     float64
		wantAlt     float64
		wantAltRef  string
		wantLatText string
		wantLonText string
	}{
		{
			name:        "north-east",
			latRef:      "N",
			lonRef:      "E",
			latPairs:    [3][2]uint32{{37, 1}, {46, 1}, {30, 1}},
			lonPairs:    [3][2]uint32{{122, 1}, {25, 1}, {10, 1}},
			altRef:      0,
			altPair:     [2]uint32{1234, 10},
			wantLat:     37.775,
			wantLon:     122.41944444444444,
			wantAlt:     123.4,
			wantAltRef:  "0",
			wantLatText: "37/1, 46/1, 30/1",
			wantLonText: "122/1, 25/1, 10/1",
		},
		{
			name:        "south-west",
			latRef:      "S",
			lonRef:      "W",
			latPairs:    [3][2]uint32{{33, 1}, {52, 1}, {0, 1}},
			lonPairs:    [3][2]uint32{{151, 1}, {12, 1}, {0, 1}},
			altRef:      1,
			altPair:     [2]uint32{105, 10},
			wantLat:     -(33 + 52.0/60.0),
			wantLon:     -(151 + 12.0/60.0),
			wantAlt:     -10.5,
			wantAltRef:  "1",
			wantLatText: "33/1, 52/1, 0/1",
			wantLonText: "151/1, 12/1, 0/1",
		},
		{
			name:        "zero-coordinates",
			latRef:      "N",
			lonRef:      "E",
			latPairs:    zeroPairs,
			lonPairs:    zeroPairs,
			altRef:      0,
			altPair:     [2]uint32{0, 1},
			wantLat:     0,
			wantLon:     0,
			wantAlt:     0,
			wantAltRef:  "0",
			wantLatText: "0/1, 0/1, 0/1",
			wantLonText: "0/1, 0/1, 0/1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dirs := probeDefaultDirs(binary.LittleEndian, 1, tc.latRef, tc.lonRef, tc.latPairs, tc.lonPairs, tc.altRef, tc.altPair)
			exif := probeBuildTIFF(binary.LittleEndian, "ifd0", dirs)
			report, err := vips.ProbeMetadata(probeBuildJPEG(exif, nil, nil, nil, "", 100, 80))
			if err != nil {
				t.Fatalf("ProbeMetadata: %v", err)
			}
			if !report.GPS.Present {
				t.Fatalf("GPS.Present = false")
			}
			if report.GPS.LatitudeRef != tc.latRef || report.GPS.LongitudeRef != tc.lonRef {
				t.Fatalf("GPS refs = %q/%q, want %q/%q", report.GPS.LatitudeRef, report.GPS.LongitudeRef, tc.latRef, tc.lonRef)
			}
			if math.Abs(report.GPS.Latitude-tc.wantLat) > 1e-9 {
				t.Fatalf("Latitude = %v, want %v", report.GPS.Latitude, tc.wantLat)
			}
			if math.Abs(report.GPS.Longitude-tc.wantLon) > 1e-9 {
				t.Fatalf("Longitude = %v, want %v", report.GPS.Longitude, tc.wantLon)
			}
			if math.Abs(report.GPS.Altitude-tc.wantAlt) > 1e-9 {
				t.Fatalf("Altitude = %v, want %v", report.GPS.Altitude, tc.wantAlt)
			}
			if report.GPS.AltitudeRef != tc.wantAltRef {
				t.Fatalf("AltitudeRef = %q, want %q", report.GPS.AltitudeRef, tc.wantAltRef)
			}
			if report.EXIF.GPSLatitude != tc.wantLatText || report.EXIF.GPSLongitude != tc.wantLonText {
				t.Fatalf("EXIF GPS strings = %q, %q", report.EXIF.GPSLatitude, report.EXIF.GPSLongitude)
			}
		})
	}
}

func TestProbeMetadataHeaderOnlyTruncatedPixels(t *testing.T) {
	exif := probeDefaultTIFF(binary.LittleEndian)

	tagged := probeInjectJPEGEXIF(probeRealJPEG(t, 30, 15), exif)
	sos := bytes.Index(tagged, []byte{0xFF, 0xDA})
	if sos < 0 {
		t.Fatal("generated JPEG has no SOS marker")
	}
	truncatedJPEG := tagged[:sos+2]

	truncatedPNG := append([]byte(nil), probePNGSignature...)
	truncatedPNG = append(truncatedPNG, probePNGIHDR(320, 240)...)
	truncatedPNG = append(truncatedPNG, probePNGChunk("tEXt", probePNGTextPayload("Comment", "before truncation"))...)
	truncatedPNG = append(truncatedPNG, 0x00, 0x01, 0x86, 0xA0, 'I', 'D', 'A', 'T')
	truncatedPNG = append(truncatedPNG, bytes.Repeat([]byte{1}, 16)...)

	truncatedWebP := probeWebPRIFF(
		probeWebPChunk("VP8X", probeVP8X(0x0C, 400, 300)),
		probeWebPChunk("EXIF", append(append([]byte(nil), []byte("Exif\x00\x00")...), exif...)),
		probeWebPChunk("XMP ", []byte(probeTestXMP)),
		probeWebPTruncatedChunk("VP8 ", 100000, probeVP8LossyHeader(400, 300)),
	)

	tiffWithoutStrips := probeBuildTIFFImage(binary.LittleEndian, 1024, 768, probeDefaultDirs(binary.LittleEndian, 6, "N", "W", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt), []byte(probeTestXMP), probeIPTCData(), probeTestICC())

	gifWithoutPixels := probeBuildGIF(240, 160, []string{"GIF comment"}, nil, false)

	cases := []struct {
		name            string
		data            []byte
		wantFormat      vips.Format
		wantWidth       int
		wantHeight      int
		wantComment     string
		expectDecodeErr bool
	}{
		{"jpeg-missing-scan", truncatedJPEG, vips.FormatJPEG, 30, 15, "", true},
		{"png-truncated-idat", truncatedPNG, vips.FormatPNG, 320, 240, "before truncation", true},
		{"webp-truncated-pixel-chunk", truncatedWebP, vips.FormatWebP, 400, 300, "", true},
		{"tiff-missing-pixel-strips", tiffWithoutStrips, vips.FormatTIFF, 1024, 768, "", true},
		{"gif-missing-pixel-data", gifWithoutPixels, vips.FormatGIF, 240, 160, "GIF comment", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := vips.ProbeMetadata(tc.data)
			if err != nil {
				t.Fatalf("ProbeMetadata: %v", err)
			}
			if report.Format != tc.wantFormat || report.Width != tc.wantWidth || report.Height != tc.wantHeight {
				t.Fatalf("report = format %s %dx%d, want %s %dx%d", report.Format, report.Width, report.Height, tc.wantFormat, tc.wantWidth, tc.wantHeight)
			}
			if tc.wantComment != "" {
				found := false
				for _, comment := range report.Comments {
					if strings.Contains(comment, tc.wantComment) {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("Comments = %v, missing %q", report.Comments, tc.wantComment)
				}
			}
			if tc.expectDecodeErr {
				if _, err := vips.ReadMetadata(tc.data); err == nil {
					t.Fatal("ReadMetadata succeeded on truncated pixel data; test no longer proves header-only probing")
				}
			}
		})
	}
}

func TestProbeMetadataMalformedAndTruncatedHeaders(t *testing.T) {
	cases := []struct {
		name       string
		data       []byte
		wantErr    error
		wantAnyErr bool
		wantFormat vips.Format
		wantNilRep bool
	}{
		{name: "empty", data: nil, wantErr: vips.ErrEmptyInput, wantNilRep: true},
		{name: "garbage", data: []byte("not an image"), wantErr: vips.ErrUnsupportedFormat, wantNilRep: true},
		{name: "bmp-unsupported", data: append([]byte("BM"), make([]byte, 12)...), wantErr: vips.ErrUnsupportedOperation, wantNilRep: true},
		{name: "jpeg-soi-only", data: []byte{0xFF, 0xD8}, wantAnyErr: true, wantNilRep: true},
		{name: "jpeg-no-sof", data: []byte{0xFF, 0xD8, 0xFF, 0xD9}, wantAnyErr: true, wantNilRep: true},
		{name: "jpeg-truncated-app1", data: []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x20, 0x01, 0x02}, wantAnyErr: true, wantNilRep: true},
		{name: "png-partial-signature", data: []byte{0x89, 'P', 'N', 'G'}, wantAnyErr: true, wantNilRep: true},
		{name: "png-truncated-ihdr", data: append(append([]byte(nil), probePNGSignature...), 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 1), wantAnyErr: true, wantNilRep: true},
		{name: "png-zero-dimensions", data: append(append([]byte(nil), probePNGSignature...), probePNGIHDR(0, 10)...), wantAnyErr: true, wantNilRep: true},
		{name: "gif-short", data: []byte("GIF89a"), wantAnyErr: true, wantNilRep: true},
		{name: "gif-invalid-signature", data: []byte("GIF8xx\x01\x00\x01\x00\x00\x00\x00"), wantAnyErr: true, wantNilRep: true},
		{name: "tiff-short", data: []byte{'I', 'I', 0x2A, 0x00}, wantAnyErr: true, wantNilRep: true},
		{name: "tiff-bad-ifd-offset", data: []byte{'I', 'I', 0x2A, 0x00, 0x10, 0x00, 0x00, 0x00}, wantAnyErr: true, wantNilRep: true},
		{name: "webp-header-only", data: []byte("RIFF\x04\x00\x00\x00WEBP"), wantFormat: vips.FormatWebP},
		{name: "webp-truncated-metadata-chunk", data: append(append([]byte(nil), []byte("RIFF\x10\x00\x00\x00WEBP")...), []byte("VP8X\xE8\x03\x00\x00\x01\x02\x03\x04")...), wantFormat: vips.FormatWebP},
		{name: "tiff-huge-ifd-count", data: []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00, 0xFF, 0xFF}, wantFormat: vips.FormatTIFF},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := vips.ProbeMetadata(tc.data)
			switch {
			case tc.wantErr != nil:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
			case tc.wantAnyErr:
				if err == nil {
					t.Fatalf("expected error, got report %+v", report)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
			if tc.wantNilRep || tc.wantErr != nil || tc.wantAnyErr {
				if report != nil {
					t.Fatalf("expected nil report on error, got %+v", report)
				}
				return
			}
			if report == nil {
				t.Fatal("expected report")
			}
			if report.Format != tc.wantFormat {
				t.Fatalf("Format = %s, want %s", report.Format, tc.wantFormat)
			}
			if report.Width < 0 || report.Height < 0 {
				t.Fatalf("negative dimensions: %dx%d", report.Width, report.Height)
			}
		})
	}
}

func TestProbeMetadataBoundsAndCaps(t *testing.T) {
	t.Run("png-compressed-text-bomb", func(t *testing.T) {
		bomb := bytes.Repeat([]byte("A"), 2<<20)
		data := append([]byte(nil), probePNGSignature...)
		data = append(data, probePNGIHDR(24, 16)...)
		data = append(data, probePNGChunk("zTXt", probePNGzTXTPayload("Comment", string(bomb)))...)
		data = append(data, probePNGChunk("IEND", nil)...)
		report, err := vips.ProbeMetadata(data)
		if err != nil {
			t.Fatalf("ProbeMetadata: %v", err)
		}
		if len(report.Text) != 1 {
			t.Fatalf("Text = %+v", report.Text)
		}
		entry := report.Text[0]
		if !entry.Truncated {
			t.Fatal("compressed text bomb was not marked truncated")
		}
		if len(entry.Text) > 256<<10 {
			t.Fatalf("text length = %d exceeds cap", len(entry.Text))
		}
		if len(report.Comments) > 0 && len(report.Comments[0]) > 64<<10 {
			t.Fatalf("comment length = %d exceeds cap", len(report.Comments[0]))
		}
	})

	t.Run("png-oversized-xmp", func(t *testing.T) {
		large := bytes.Repeat([]byte("x"), (1<<20)+4096)
		data := append([]byte(nil), probePNGSignature...)
		data = append(data, probePNGIHDR(24, 16)...)
		data = append(data, probePNGChunk("iTXt", probePNGiTXTPayload("XML:com.adobe.xmp", "", string(large)))...)
		data = append(data, probePNGChunk("IEND", nil)...)
		report, err := vips.ProbeMetadata(data)
		if err != nil {
			t.Fatalf("ProbeMetadata: %v", err)
		}
		if !report.XMP.Present || !report.XMP.Truncated {
			t.Fatalf("XMP = present:%v truncated:%v", report.XMP.Present, report.XMP.Truncated)
		}
		if len(report.XMP.XML) > 1<<20 {
			t.Fatalf("XMP length = %d exceeds cap", len(report.XMP.XML))
		}
	})

	t.Run("png-huge-declared-chunk", func(t *testing.T) {
		data := append([]byte(nil), probePNGSignature...)
		data = append(data, probePNGIHDR(320, 240)...)
		data = append(data, 0xFF, 0xFF, 0xFF, 0xFF, 't', 'E', 'X', 't', 1, 2, 3, 4)
		report, err := vips.ProbeMetadata(data)
		if err != nil {
			t.Fatalf("ProbeMetadata: %v", err)
		}
		if report.Width != 320 || report.Height != 240 {
			t.Fatalf("dimensions = %dx%d, want 320x240", report.Width, report.Height)
		}
	})
}

func TestProbeMetadataFile(t *testing.T) {
	dir := t.TempDir()
	source := probeBuildPNG(32, 16, nil, nil, "hello file", "", "", nil)
	path := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(path, source, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	report, err := vips.ProbeMetadataFile(path)
	if err != nil {
		t.Fatalf("ProbeMetadataFile: %v", err)
	}
	if report.Format != vips.FormatPNG || report.Width != 32 || report.Height != 16 {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Comments) != 1 || report.Comments[0] != "hello file" {
		t.Fatalf("Comments = %v", report.Comments)
	}
	if _, err := vips.ProbeMetadataFile(""); !errors.Is(err, vips.ErrInvalidOption) {
		t.Fatalf("empty path error = %v", err)
	}
	if _, err := vips.ProbeMetadataFile(filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("expected error for missing file")
	}
	emptyPath := filepath.Join(dir, "empty.png")
	if err := os.WriteFile(emptyPath, nil, 0o644); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	if _, err := vips.ProbeMetadataFile(emptyPath); !errors.Is(err, vips.ErrEmptyInput) {
		t.Fatalf("empty file error = %v", err)
	}
}

func TestProbeMetadataWebPDimensionsAndFlags(t *testing.T) {
	cases := []struct {
		name       string
		chunks     [][]byte
		wantWidth  int
		wantHeight int
		wantFlags  uint8
	}{
		{
			name:       "vp8l-only",
			chunks:     [][]byte{probeWebPChunk("VP8L", append(probeVP8LHeader(123, 45, false), 0))},
			wantWidth:  123,
			wantHeight: 45,
			wantFlags:  0,
		},
		{
			name:       "vp8-lossy",
			chunks:     [][]byte{probeWebPChunk("VP8 ", probeVP8LossyHeader(640, 360))},
			wantWidth:  640,
			wantHeight: 360,
			wantFlags:  0,
		},
		{
			name: "vp8x-precedence",
			chunks: [][]byte{
				probeWebPChunk("VP8X", probeVP8X(0x02, 1000, 500)),
				probeWebPChunk("VP8L", probeVP8LHeader(10, 10, true)),
			},
			wantWidth:  1000,
			wantHeight: 500,
			wantFlags:  0x02,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := vips.ProbeMetadata(probeWebPRIFF(tc.chunks...))
			if err != nil {
				t.Fatalf("ProbeMetadata: %v", err)
			}
			if report.Format != vips.FormatWebP || report.Width != tc.wantWidth || report.Height != tc.wantHeight {
				t.Fatalf("report = format %s %dx%d, want webp %dx%d", report.Format, report.Width, report.Height, tc.wantWidth, tc.wantHeight)
			}
			if report.VP8XFlags != tc.wantFlags {
				t.Fatalf("VP8XFlags = 0x%02x, want 0x%02x", report.VP8XFlags, tc.wantFlags)
			}
		})
	}
}

func TestProbeMetadataTIFFBigEndian(t *testing.T) {
	data := probeBuildTIFFImage(binary.BigEndian, 321, 123, probeDefaultDirs(binary.BigEndian, 8, "S", "E", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt), []byte(probeTestXMP), probeIPTCData(), probeTestICC())
	report, err := vips.ProbeMetadata(data)
	if err != nil {
		t.Fatalf("ProbeMetadata: %v", err)
	}
	if report.Format != vips.FormatTIFF || report.Width != 321 || report.Height != 123 {
		t.Fatalf("report = %s %dx%d", report.Format, report.Width, report.Height)
	}
	if report.Orientation != 8 || report.EXIF.Make != "TestCam" {
		t.Fatalf("EXIF = %+v", report.EXIF)
	}
	if !report.GPS.Present || report.GPS.LatitudeRef != "S" || report.GPS.Latitude != -37.775 {
		t.Fatalf("GPS = %+v", report.GPS)
	}
	if report.IPTC.Byline != "Ada Lovelace" || !report.XMP.Present || !report.ICC.Present || !report.Thumbnail {
		t.Fatalf("report = %+v", report)
	}
}
