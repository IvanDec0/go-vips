package codec

import (
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
)

func probeWebP(data []byte) (*core.MetadataReport, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, core.NewError("probe metadata", "invalid WebP header", nil)
	}
	report := &core.MetadataReport{Format: core.FormatWebP}
	end := len(data)
	riffSize := binary.LittleEndian.Uint32(data[4:8])
	if riffSize >= 4 {
		if candidate := uint64(riffSize) + 8; candidate >= 12 && candidate < uint64(end) {
			end = int(candidate)
		}
	}
	offset := 12
	chunks := 0
	vp8xDims := false
	for offset+8 <= end && chunks < maxProbeSegments {
		fourcc := string(data[offset : offset+4])
		size := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
		payloadStart := offset + 8
		available := end - payloadStart
		truncated := uint64(size) > uint64(available)
		payloadLen := available
		if !truncated {
			payloadLen = int(size)
		}
		payload := data[payloadStart : payloadStart+payloadLen]
		chunks++
		switch fourcc {
		case "VP8X":
			if len(payload) >= 10 {
				report.VP8XFlags = payload[0]
				width := 1 + (int(payload[4]) | int(payload[5])<<8 | int(payload[6])<<16)
				height := 1 + (int(payload[7]) | int(payload[8])<<8 | int(payload[9])<<16)
				report.Width = width
				report.Height = height
				vp8xDims = true
			}
		case "VP8L":
			if !vp8xDims && len(payload) >= 5 && payload[0] == 0x2F {
				bits := binary.LittleEndian.Uint32(payload[1:5])
				report.Width = int(bits&0x3FFF) + 1
				report.Height = int((bits>>14)&0x3FFF) + 1
			}
		case "VP8 ":
			if !vp8xDims && len(payload) >= 10 &&
				payload[3] == 0x9D && payload[4] == 0x01 && payload[5] == 0x2A {
				width := int(binary.LittleEndian.Uint16(payload[6:8]) & 0x3FFF)
				height := int(binary.LittleEndian.Uint16(payload[8:10]) & 0x3FFF)
				if width > 0 && height > 0 {
					report.Width = width
					report.Height = height
				}
			}
		case "EXIF":
			rawLen := len(payload)
			if rawLen > maxMetadataBlock {
				rawLen = maxMetadataBlock
			}
			if result, ok := parseEXIFResult(payload[:rawLen]); ok {
				applyEXIFResult(report, result)
			}
		case "XMP ":
			rawLen := len(payload)
			if rawLen > maxXMPBytes {
				rawLen = maxXMPBytes
			}
			chunkTruncated := truncated || uint64(size) > uint64(maxXMPBytes) || len(payload) > maxXMPBytes
			setXMPData(report, payload[:rawLen], chunkTruncated)
		case "ICCP":
			rawLen := len(payload)
			if rawLen > maxICCBytes {
				rawLen = maxICCBytes
			}
			chunkTruncated := truncated || uint64(size) > uint64(maxICCBytes) || len(payload) > maxICCBytes
			report.ICC = parseICCData(payload[:rawLen], chunkTruncated)
		}
		if truncated {
			break
		}
		next := payloadStart + int(size)
		if size%2 == 1 {
			next++
		}
		if next <= offset {
			break
		}
		offset = next
	}
	return report, nil
}
