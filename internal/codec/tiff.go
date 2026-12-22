package codec

import (
	"bytes"
	"encoding/binary"
	"sort"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

type tiffEntry struct {
	tag    uint16
	kind   uint16
	count  uint32
	offset int
}

type tiffFile struct {
	data  []byte
	order binary.ByteOrder
}

func (t *tiffFile) u16(offset int) (uint16, bool) {
	if offset < 0 || offset+2 > len(t.data) {
		return 0, false
	}
	return t.order.Uint16(t.data[offset : offset+2]), true
}

func (t *tiffFile) u32(offset int) (uint32, bool) {
	if offset < 0 || offset+4 > len(t.data) {
		return 0, false
	}
	return t.order.Uint32(t.data[offset : offset+4]), true
}

func (t *tiffFile) entryBytes(entry tiffEntry) ([]byte, bool) {
	sizes := map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 7: 1}
	size, ok := sizes[entry.kind]
	if !ok {
		return nil, false
	}
	total := int(entry.count) * size
	if total < 0 || total > len(t.data) {
		return nil, false
	}
	start := entry.offset
	if total > 4 {
		offset, ok := t.u32(entry.offset)
		if !ok {
			return nil, false
		}
		start = int(offset)
	}
	if start < 0 || start+total > len(t.data) {
		return nil, false
	}
	return t.data[start : start+total], true
}

func (t *tiffFile) ints(entry tiffEntry) []uint32 {
	raw, ok := t.entryBytes(entry)
	if !ok {
		return nil
	}
	count := int(entry.count)
	out := make([]uint32, 0, count)
	switch entry.kind {
	case 1, 2, 7:
		for i := 0; i < count && i < len(raw); i++ {
			out = append(out, uint32(raw[i]))
		}
	case 3:
		for i := 0; i < count && i*2+2 <= len(raw); i++ {
			out = append(out, uint32(t.order.Uint16(raw[i*2:i*2+2])))
		}
	case 4:
		for i := 0; i < count && i*4+4 <= len(raw); i++ {
			out = append(out, t.order.Uint32(raw[i*4:i*4+4]))
		}
	}
	return out
}

func (t *tiffFile) rational(entry tiffEntry) float64 {
	raw, ok := t.entryBytes(entry)
	if !ok || len(raw) < 8 {
		return 0
	}
	num := float64(t.order.Uint32(raw[:4]))
	den := float64(t.order.Uint32(raw[4:8]))
	if den == 0 {
		return 0
	}
	return num / den
}

func decodePackBits(input []byte, expected int) ([]byte, error) {
	out := make([]byte, 0, expected)
	for i := 0; i < len(input) && len(out) < expected; {
		n := int(int8(input[i]))
		i++
		if n >= 0 {
			count := n + 1
			if i+count > len(input) {
				count = len(input) - i
			}
			out = append(out, input[i:i+count]...)
			i += count
		} else if n != -128 {
			count := -n + 1
			if i >= len(input) {
				break
			}
			value := input[i]
			i++
			for j := 0; j < count && len(out) < expected; j++ {
				out = append(out, value)
			}
		}
	}
	if len(out) < expected {
		return nil, core.NewError("decode tiff", "truncated PackBits strip", nil)
	}
	return out[:expected], nil
}

func decodeTIFF(data []byte, cfg LoadOptions) (*Decoded, error) {
	if len(data) < 8 {
		return nil, core.NewError("decode tiff", "truncated TIFF header", nil)
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, core.NewError("decode tiff", "invalid TIFF byte order", nil)
	}
	file := &tiffFile{data: data, order: order}
	magic, ok := file.u16(2)
	if !ok || magic != 42 {
		return nil, core.NewError("decode tiff", "invalid TIFF magic", nil)
	}
	ifdOffset, ok := file.u32(4)
	if !ok {
		return nil, core.NewError("decode tiff", "missing TIFF IFD", nil)
	}
	count, ok := file.u16(int(ifdOffset))
	if !ok {
		return nil, core.NewError("decode tiff", "truncated TIFF IFD", nil)
	}
	entries := map[uint16]tiffEntry{}
	for i := 0; i < int(count); i++ {
		offset := int(ifdOffset) + 2 + i*12
		if offset+12 > len(data) {
			return nil, core.NewError("decode tiff", "truncated TIFF entry", nil)
		}
		entry := tiffEntry{
			tag:    order.Uint16(data[offset : offset+2]),
			kind:   order.Uint16(data[offset+2 : offset+4]),
			count:  order.Uint32(data[offset+4 : offset+8]),
			offset: offset + 8,
		}
		entries[entry.tag] = entry
	}
	first := func(tag uint16, fallback int) int {
		if entry, ok := entries[tag]; ok {
			values := file.ints(entry)
			if len(values) > 0 {
				return int(values[0])
			}
		}
		return fallback
	}
	width := first(256, 0)
	height := first(257, 0)
	compression := first(259, 1)
	photometric := first(262, 1)
	samples := first(277, 1)
	planar := first(284, 1)
	orientation := first(274, 0)
	if width <= 0 || height <= 0 || samples < 1 || samples > 4 || planar != 1 {
		return nil, core.NewError("decode tiff", "unsupported TIFF geometry", core.ErrUnsupportedLoad)
	}
	if compression != 1 && compression != 32773 {
		return nil, core.NewError("decode tiff", "unsupported TIFF compression", core.ErrUnsupportedLoad)
	}
	if entry, ok := entries[258]; ok {
		bits := file.ints(entry)
		for _, value := range bits {
			if value != 8 {
				return nil, core.NewError("decode tiff", "only 8-bit TIFF samples are supported", core.ErrUnsupportedLoad)
			}
		}
	}
	stripOffsets := file.ints(entries[273])
	stripCounts := file.ints(entries[279])
	if len(stripOffsets) == 0 || len(stripOffsets) != len(stripCounts) {
		return nil, core.NewError("decode tiff", "invalid TIFF strips", nil)
	}
	rowBytes := width * samples
	expected := rowBytes * height
	pixels := make([]byte, 0, expected)
	for i, offset := range stripOffsets {
		length := int(stripCounts[i])
		if int(offset)+length > len(data) {
			return nil, core.NewError("decode tiff", "truncated TIFF strip", nil)
		}
		strip := data[int(offset) : int(offset)+length]
		if compression == 32773 {
			decoded, err := decodePackBits(strip, minIntInt(expected-len(pixels), rowBytes*height))
			if err != nil {
				return nil, err
			}
			pixels = append(pixels, decoded...)
		} else {
			pixels = append(pixels, strip...)
		}
	}
	if len(pixels) < expected {
		return nil, core.NewError("decode tiff", "truncated TIFF pixels", nil)
	}
	out := raster.New(width, height, samples)
	copy(out.Pix, pixels[:expected])
	if photometric == 0 {
		for offset := 0; offset < len(out.Pix); offset += out.Bands {
			out.Pix[offset] = 255 - out.Pix[offset]
		}
	}
	meta := makeMetadata(core.FormatTIFF, "tiffload", out)
	meta.Orientation = orientation
	if entry, ok := entries[282]; ok {
		if value := file.rational(entry); value > 0 {
			meta.DensityX = value
		}
	}
	if entry, ok := entries[283]; ok {
		if value := file.rational(entry); value > 0 {
			meta.DensityY = value
		}
	}
	fields := defaultFieldMap()
	if orientation > 1 {
		fields["orientation"] = Field{Kind: FieldInt, Int: orientation}
		fields["exif-ifd0-Orientation"] = Field{Kind: FieldInt, Int: orientation}
	}
	return &Decoded{Image: out, Metadata: meta, Fields: fields, Loader: "tiffload"}, nil
}

func minIntInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

type tiffWriteEntry struct {
	tag     uint16
	kind    uint16
	count   uint32
	inline  []byte
	extra   []byte
	valueAt int
}

func encodeTIFF(img *raster.Image, options core.Options) ([]byte, error) {
	if img == nil {
		return nil, core.NewError("encode tiff", "", core.ErrClosed)
	}
	samples := img.Bands
	photometric := uint16(2)
	if img.IsGray() {
		photometric = 1
	}
	var buffer bytes.Buffer
	buffer.WriteString("II")
	_ = binary.Write(&buffer, binary.LittleEndian, uint16(42))
	_ = binary.Write(&buffer, binary.LittleEndian, uint32(8))
	entries := make([]tiffWriteEntry, 0, 14)
	addShort := func(tag uint16, values ...uint16) {
		entry := tiffWriteEntry{tag: tag, kind: 3, count: uint32(len(values))}
		raw := make([]byte, len(values)*2)
		for i, value := range values {
			binary.LittleEndian.PutUint16(raw[i*2:], value)
		}
		if len(raw) <= 4 {
			entry.inline = raw
		} else {
			entry.extra = raw
		}
		entries = append(entries, entry)
	}
	addLong := func(tag uint16, values ...uint32) {
		entry := tiffWriteEntry{tag: tag, kind: 4, count: uint32(len(values))}
		raw := make([]byte, len(values)*4)
		for i, value := range values {
			binary.LittleEndian.PutUint32(raw[i*4:], value)
		}
		if len(raw) <= 4 {
			entry.inline = raw
		} else {
			entry.extra = raw
		}
		entries = append(entries, entry)
	}
	addRational := func(tag uint16, num, den uint32) {
		entry := tiffWriteEntry{tag: tag, kind: 5, count: 1}
		raw := make([]byte, 8)
		binary.LittleEndian.PutUint32(raw[:4], num)
		binary.LittleEndian.PutUint32(raw[4:], den)
		entry.extra = raw
		entries = append(entries, entry)
	}
	bits := make([]uint16, samples)
	for i := range bits {
		bits[i] = 8
	}
	addLong(256, uint32(img.Width))
	addLong(257, uint32(img.Height))
	addShort(258, bits...)
	addShort(259, 1)
	addShort(262, photometric)
	addLong(273, 0) // patched below
	addShort(277, uint16(samples))
	addLong(278, uint32(img.Height))
	addLong(279, uint32(len(img.Pix)))
	addRational(282, 72, 1)
	addRational(283, 72, 1)
	addShort(284, 1)
	addShort(296, 2)
	if img.HasAlpha() {
		addShort(338, 2)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].tag < entries[j].tag })
	ifdSize := 2 + len(entries)*12 + 4
	extraOffset := 8 + ifdSize
	extra := make([]byte, 0)
	for i := range entries {
		if len(entries[i].extra) > 0 {
			entries[i].valueAt = extraOffset + len(extra)
			extra = append(extra, entries[i].extra...)
			if len(extra)%2 != 0 {
				extra = append(extra, 0)
			}
		}
	}
	pixelOffset := 8 + ifdSize + len(extra)
	for i := range entries {
		if entries[i].tag == 273 {
			binary.LittleEndian.PutUint32(entries[i].inline, uint32(pixelOffset))
		}
	}
	var out bytes.Buffer
	out.Write(buffer.Bytes())
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(entries)))
	for _, entry := range entries {
		_ = binary.Write(&out, binary.LittleEndian, entry.tag)
		_ = binary.Write(&out, binary.LittleEndian, entry.kind)
		_ = binary.Write(&out, binary.LittleEndian, entry.count)
		if len(entry.extra) > 0 {
			_ = binary.Write(&out, binary.LittleEndian, uint32(entry.valueAt))
		} else {
			inline := make([]byte, 4)
			copy(inline, entry.inline)
			out.Write(inline)
		}
	}
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	out.Write(extra)
	out.Write(img.Pix)
	return out.Bytes(), nil
}
