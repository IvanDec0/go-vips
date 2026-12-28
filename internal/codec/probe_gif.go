package codec

import (
	"bytes"
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
)

func probeGIF(data []byte) (*core.MetadataReport, error) {
	if len(data) < 13 {
		return nil, core.NewError("probe metadata", "truncated GIF header", nil)
	}
	header := string(data[:6])
	if header != "GIF87a" && header != "GIF89a" {
		return nil, core.NewError("probe metadata", "invalid GIF signature", nil)
	}
	report := &core.MetadataReport{
		Format: core.FormatGIF,
		Width:  int(binary.LittleEndian.Uint16(data[6:8])),
		Height: int(binary.LittleEndian.Uint16(data[8:10])),
	}
	packed := data[10]
	offset := 13
	if packed&0x80 != 0 {
		tableSize := 3 * (1 << ((packed & 0x07) + 1))
		if tableSize > len(data)-offset {
			return report, nil
		}
		offset += tableSize
	}
	blocks := 0
	for offset < len(data) && blocks < maxGIFBlocks {
		blocks++
		introducer := data[offset]
		offset++
		switch introducer {
		case 0x3B:
			return report, nil
		case 0x21:
			if offset >= len(data) {
				return report, nil
			}
			label := data[offset]
			offset++
			switch label {
			case 0xFE:
				raw, next, ok := readGIFSubBlocks(data, offset, maxCommentBytes)
				if len(raw) > 0 {
					appendComment(report, raw)
				}
				if !ok || next <= offset {
					return report, nil
				}
				offset = next
			case 0xFF:
				if offset >= len(data) {
					return report, nil
				}
				blockSize := int(data[offset])
				offset++
				if blockSize > len(data)-offset {
					return report, nil
				}
				appBlock := data[offset : offset+blockSize]
				offset += blockSize
				if bytes.HasPrefix(appBlock, []byte("XMP Data")) {
					raw, next, ok := readGIFXMP(data, offset)
					if len(raw) > 0 {
						setXMPData(report, raw, false)
					}
					if !ok || next <= offset {
						return report, nil
					}
					offset = next
				} else {
					next, ok := skipGIFSubBlocks(data, offset)
					if !ok || next <= offset {
						return report, nil
					}
					offset = next
				}
			default:
				next, ok := skipGIFSubBlocks(data, offset)
				if !ok || next <= offset {
					return report, nil
				}
				offset = next
			}
		case 0x2C:
			if len(data)-offset < 9 {
				return report, nil
			}
			packedImage := data[offset+8]
			offset += 9
			if packedImage&0x80 != 0 {
				tableSize := 3 * (1 << ((packedImage & 0x07) + 1))
				if tableSize > len(data)-offset {
					return report, nil
				}
				offset += tableSize
			}
			if offset >= len(data) {
				return report, nil
			}
			offset++ // LZW minimum code size; image data is skipped.
			next, ok := skipGIFSubBlocks(data, offset)
			if !ok || next <= offset {
				return report, nil
			}
			offset = next
		default:
			return report, nil
		}
	}
	return report, nil
}

func readGIFSubBlocks(data []byte, offset, limit int) ([]byte, int, bool) {
	var out []byte
	if limit < 1 {
		limit = 1
	}
	for offset < len(data) {
		size := int(data[offset])
		offset++
		if size == 0 {
			return out, offset, true
		}
		available := len(data) - offset
		if size > available {
			if len(out) < limit {
				take := available
				if take > limit-len(out) {
					take = limit - len(out)
				}
				out = append(out, data[offset:offset+take]...)
			}
			return out, len(data), false
		}
		if len(out) < limit {
			take := size
			if take > limit-len(out) {
				take = limit - len(out)
			}
			out = append(out, data[offset:offset+take]...)
		}
		offset += size
	}
	return out, offset, false
}

func skipGIFSubBlocks(data []byte, offset int) (int, bool) {
	for offset < len(data) {
		size := int(data[offset])
		offset++
		if size == 0 {
			return offset, true
		}
		if size > len(data)-offset {
			return len(data), false
		}
		offset += size
	}
	return offset, false
}

func findXMPStart(window []byte) int {
	markers := [][]byte{
		[]byte("<?xpacket begin"),
		[]byte("<x:xmpmeta"),
		[]byte("<rdf:RDF"),
	}
	best := -1
	for _, marker := range markers {
		if index := bytes.Index(window, marker); index >= 0 && (best < 0 || index < best) {
			best = index
		}
	}
	return best
}

func findXMPEnd(window []byte, start int) int {
	rest := window[start:]
	if index := bytes.Index(rest, []byte("<?xpacket end")); index >= 0 {
		after := rest[index:]
		if close := bytes.Index(after, []byte("?>")); close >= 0 {
			return start + index + close + 2
		}
	}
	for _, marker := range [][]byte{[]byte("</x:xmpmeta>"), []byte("</rdf:RDF>")} {
		if index := bytes.Index(rest, marker); index >= 0 {
			return start + index + len(marker)
		}
	}
	return -1
}

func readGIFXMP(data []byte, offset int) ([]byte, int, bool) {
	windowEnd := offset + maxXMPBytes + 4096
	if windowEnd > len(data) || windowEnd < offset {
		windowEnd = len(data)
	}
	window := data[offset:windowEnd]
	start := findXMPStart(window)
	if start >= 0 {
		end := findXMPEnd(window, start)
		if end > start {
			xml := window[start:end]
			next := -1
			searchLimit := end + 64
			if searchLimit > len(window) {
				searchLimit = len(window)
			}
			for index := end; index+3 < searchLimit; index++ {
				if window[index] == 0x01 && window[index+1] == 0xFF &&
					window[index+2] == 0xFE && window[index+3] == 0xFD {
					cursor := index + 4
					for cursor < len(window) && window[cursor] != 0x00 {
						cursor++
					}
					if cursor < len(window) {
						next = offset + cursor + 1
					}
					break
				}
			}
			if next < 0 {
				next = offset + len(window)
			}
			if len(xml) > maxXMPBytes {
				xml = xml[:maxXMPBytes]
			}
			return xml, next, next <= len(data)
		}
	}
	raw, next, ok := readGIFSubBlocks(data, offset, maxXMPBytes)
	return raw, next, ok
}
