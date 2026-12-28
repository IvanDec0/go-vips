package codec

import (
	"encoding/binary"
	"math"

	"github.com/IvanDec0/go-vips/internal/core"
)

type webpEditChunk struct {
	fourcc  string
	raw     []byte
	payload []byte
}

func scanWebPForEdit(data []byte) ([]webpEditChunk, bool, int, int, bool, bool, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, false, 0, 0, false, false, editError("invalid WebP header")
	}
	riffSize := binary.LittleEndian.Uint32(data[4:8])
	if uint64(riffSize)+8 != uint64(len(data)) {
		return nil, false, 0, 0, false, false, editError("invalid or truncated WebP RIFF size")
	}
	end := len(data)
	offset := 12
	chunks := 0
	var out []webpEditChunk
	hasVP8X := false
	hasImage := false
	width, height := 0, 0
	haveDims := false
	alpha := false
	animation := false
	for offset < end {
		if chunks >= maxProbeSegments {
			return nil, false, 0, 0, false, false, editError("too many WebP chunks")
		}
		if end-offset < 8 {
			return nil, false, 0, 0, false, false, editError("truncated WebP chunk header")
		}
		fourcc := string(data[offset : offset+4])
		size := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
		payloadStart := offset + 8
		if uint64(size) > uint64(end-payloadStart) {
			return nil, false, 0, 0, false, false, editError("truncated WebP chunk")
		}
		next := payloadStart + int(size)
		if size%2 == 1 {
			if next >= end {
				return nil, false, 0, 0, false, false, editError("truncated WebP chunk padding")
			}
			next++
		}
		payload := data[payloadStart : payloadStart+int(size)]
		raw := data[offset:next]
		switch fourcc {
		case "VP8X":
			if int(size) != 10 {
				return nil, false, 0, 0, false, false, editError("invalid WebP VP8X chunk")
			}
			hasVP8X = true
			if payload[0]&0x10 != 0 {
				alpha = true
			}
			width = 1 + (int(payload[4]) | int(payload[5])<<8 | int(payload[6])<<16)
			height = 1 + (int(payload[7]) | int(payload[8])<<8 | int(payload[9])<<16)
			haveDims = true
		case "VP8L":
			hasImage = true
			if len(payload) >= 5 && payload[0] == 0x2F {
				bits := binary.LittleEndian.Uint32(payload[1:5])
				if !haveDims {
					width = int(bits&0x3FFF) + 1
					height = int((bits>>14)&0x3FFF) + 1
					haveDims = true
				}
				if bits>>28&1 != 0 {
					alpha = true
				}
			}
		case "VP8 ":
			hasImage = true
			if !haveDims && len(payload) >= 10 &&
				payload[3] == 0x9D && payload[4] == 0x01 && payload[5] == 0x2A {
				width = int(binary.LittleEndian.Uint16(payload[6:8]) & 0x3FFF)
				height = int(binary.LittleEndian.Uint16(payload[8:10]) & 0x3FFF)
				if width > 0 && height > 0 {
					haveDims = true
				}
			}
		case "ALPH":
			alpha = true
		case "ANIM", "ANMF":
			animation = true
			if fourcc == "ANMF" {
				hasImage = true
			}
		}
		out = append(out, webpEditChunk{fourcc: fourcc, raw: raw, payload: payload})
		chunks++
		offset = next
	}
	if !hasImage {
		return nil, false, 0, 0, false, false, editError("WebP image chunk not found")
	}
	if !haveDims {
		return out, hasVP8X, 0, 0, alpha, animation, nil
	}
	return out, hasVP8X, width, height, alpha, animation, nil
}

func buildVP8XPayload(flags byte, width, height int) []byte {
	payload := make([]byte, 10)
	payload[0] = flags
	widthMinusOne := uint32(width - 1)
	heightMinusOne := uint32(height - 1)
	payload[4] = byte(widthMinusOne)
	payload[5] = byte(widthMinusOne >> 8)
	payload[6] = byte(widthMinusOne >> 16)
	payload[7] = byte(heightMinusOne)
	payload[8] = byte(heightMinusOne >> 8)
	payload[9] = byte(heightMinusOne >> 16)
	return payload
}

func editWebP(data []byte, edit core.MetadataEdit, before *core.MetadataReport) ([]byte, error) {
	chunks, hasVP8X, width, height, alpha, animation, err := scanWebPForEdit(data)
	if err != nil {
		return nil, err
	}
	if metadataEditIsEmpty(edit) {
		return append([]byte(nil), data...), nil
	}
	existing := xmpDescriptiveFromReport(before.XMP)
	merged := mergeMetadataEdit(existing, edit)
	newXMP := buildXMPPacket(merged)
	if len(newXMP) > maxXMPBytes {
		return nil, editTooLarge("WebP XMP packet exceeds supported size")
	}
	hasEXIF, hasICCP := false, false
	for _, chunk := range chunks {
		switch chunk.fourcc {
		case "EXIF":
			hasEXIF = true
		case "ICCP":
			hasICCP = true
		}
	}
	derivedFlags := byte(0)
	if hasEXIF {
		derivedFlags |= 0x08
	}
	if hasICCP {
		derivedFlags |= 0x20
	}
	if alpha {
		derivedFlags |= 0x10
	}
	if animation {
		derivedFlags |= 0x02
	}
	if newXMP != nil {
		derivedFlags |= 0x04
	}
	out := make([]byte, 0, len(data)+len(newXMP)+64)
	out = append(out, 'R', 'I', 'F', 'F', 0, 0, 0, 0)
	out = append(out, "WEBP"...)
	if !hasVP8X && newXMP != nil {
		if width <= 0 || height <= 0 || width > 1<<24 || height > 1<<24 {
			return nil, editError("cannot determine WebP dimensions for VP8X")
		}
		out = append(out, encodeWebPChunk("VP8X", buildVP8XPayload(derivedFlags, width, height))...)
	}
	xmpEmitted := false
	for _, chunk := range chunks {
		switch chunk.fourcc {
		case "VP8X":
			raw := append([]byte(nil), chunk.raw...)
			flags := raw[8]
			if newXMP != nil {
				flags |= 0x04
			} else {
				flags &^= 0x04
			}
			raw[8] = flags
			out = append(out, raw...)
		case "XMP ":
			if !xmpEmitted && newXMP != nil {
				out = append(out, encodeWebPChunk("XMP ", newXMP)...)
				xmpEmitted = true
			}
		default:
			out = append(out, chunk.raw...)
		}
	}
	if newXMP != nil && !xmpEmitted {
		out = append(out, encodeWebPChunk("XMP ", newXMP)...)
	}
	if uint64(len(out)-8) > math.MaxUint32 {
		return nil, editTooLarge("edited WebP exceeds RIFF size limit")
	}
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	return out, nil
}
