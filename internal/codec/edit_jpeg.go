package codec

import (
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
)

type jpegEditSegment struct {
	marker  byte
	start   int
	end     int
	payload []byte
}

func validateJPEGScanEdit(data []byte, pos int) error {
	inEntropy := true
	markers := 0
	for {
		if pos > len(data) {
			return editError("truncated JPEG scan data")
		}
		if inEntropy {
			found := false
			for pos < len(data) {
				if data[pos] != 0xFF {
					pos++
					continue
				}
				next := pos + 1
				for next < len(data) && data[next] == 0xFF {
					next++
				}
				if next >= len(data) {
					return editError("truncated JPEG scan data")
				}
				code := data[next]
				switch {
				case code == 0x00:
					pos = next + 1
				case code >= 0xD0 && code <= 0xD7:
					pos = next + 1
				case code == 0xD9:
					return nil
				default:
					pos = next - 1
					found = true
				}
				if found {
					break
				}
			}
			if !found {
				return editError("JPEG scan data missing EOI marker")
			}
			inEntropy = false
			continue
		}
		if pos >= len(data) || data[pos] != 0xFF {
			return editError("invalid JPEG scan marker")
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			return editError("truncated JPEG marker")
		}
		code := data[pos]
		pos++
		markers++
		if markers > maxProbeSegments {
			return editError("too many JPEG segments")
		}
		if code == 0x00 {
			return editError("invalid JPEG marker")
		}
		if code == 0xD9 {
			return nil
		}
		if code == 0xD8 || code == 0x01 || (code >= 0xD0 && code <= 0xD7) {
			continue
		}
		if len(data)-pos < 2 {
			return editError("truncated JPEG segment length")
		}
		length := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if length < 2 || length > len(data)-pos {
			return editError("invalid JPEG segment length")
		}
		pos += length
		if code == 0xDA {
			inEntropy = true
		}
	}
}

func scanJPEGForEdit(data []byte) ([]jpegEditSegment, int, error) {
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, 0, editError("invalid JPEG signature")
	}
	offset := 2
	segments := 0
	sawSOF := false
	var out []jpegEditSegment
	for offset < len(data) {
		if segments >= maxProbeSegments {
			return nil, 0, editError("too many JPEG segments")
		}
		markerStart := offset
		if data[offset] != 0xFF {
			return nil, 0, editError("invalid JPEG marker")
		}
		for offset < len(data) && data[offset] == 0xFF {
			offset++
		}
		if offset >= len(data) {
			return nil, 0, editError("truncated JPEG marker")
		}
		marker := data[offset]
		offset++
		segments++
		if marker == 0x00 {
			return nil, 0, editError("invalid JPEG marker")
		}
		if marker == 0xD9 {
			return nil, 0, editError("JPEG EOI before scan data")
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			out = append(out, jpegEditSegment{marker: marker, start: markerStart, end: offset})
			continue
		}
		if len(data)-offset < 2 {
			return nil, 0, editError("truncated JPEG segment length")
		}
		length := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if length < 2 || length > len(data)-offset {
			return nil, 0, editError("invalid JPEG segment length")
		}
		segmentEnd := offset + length
		payload := data[offset+2 : segmentEnd]
		if marker == 0xDA {
			if err := validateJPEGScanEdit(data, segmentEnd); err != nil {
				return nil, 0, err
			}
			return out, markerStart, nil
		}
		if isSOFMarker(marker) {
			if len(payload) < 5 {
				return nil, 0, editError("invalid JPEG SOF segment")
			}
			sawSOF = true
		}
		out = append(out, jpegEditSegment{
			marker:  marker,
			start:   markerStart,
			end:     segmentEnd,
			payload: payload,
		})
		offset = segmentEnd
	}
	if !sawSOF {
		return nil, 0, editError("JPEG SOF marker not found")
	}
	return nil, 0, editError("JPEG scan data not found")
}

func isJPEGXMPPayload(payload []byte) bool {
	return hasStringPrefix(payload, jpegXMPPrefix) || hasStringPrefix(payload, jpegXMPExtendedPrefix)
}

func appendJPEGXMP(out []byte, xmp []byte) []byte {
	payload := make([]byte, 0, len(jpegXMPPrefix)+len(xmp))
	payload = append(payload, jpegXMPPrefix...)
	payload = append(payload, xmp...)
	return append(out, buildJPEGSegment(0xE1, payload)...)
}

func editJPEG(data []byte, edit core.MetadataEdit, before *core.MetadataReport) ([]byte, error) {
	segments, scanTailStart, err := scanJPEGForEdit(data)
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
		return nil, editTooLarge("JPEG XMP packet exceeds supported size")
	}
	if newXMP != nil && len(jpegXMPPrefix)+len(newXMP) > 0xFFFF-2 {
		return nil, editTooLarge("JPEG XMP packet exceeds APP1 segment limit")
	}
	var photoshopBlocks [][]byte
	for _, segment := range segments {
		if segment.marker == 0xED && hasStringPrefix(segment.payload, photoshopHdr) {
			photoshopBlocks = append(photoshopBlocks, segment.payload)
		}
	}
	app13Replacement, rewriteAPP13, err := rewritePhotoshopBlocks(photoshopBlocks, edit)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(data)+len(newXMP)+128)
	out = append(out, data[:2]...)
	xmpEmitted := false
	app13Emitted := false
	for _, segment := range segments {
		if segment.marker == 0xE1 && isJPEGXMPPayload(segment.payload) {
			if !xmpEmitted && newXMP != nil {
				out = appendJPEGXMP(out, newXMP)
				xmpEmitted = true
			}
			continue
		}
		if rewriteAPP13 && segment.marker == 0xED && hasStringPrefix(segment.payload, photoshopHdr) {
			if !app13Emitted && app13Replacement != nil {
				out = append(out, buildJPEGSegment(0xED, app13Replacement)...)
				app13Emitted = true
			}
			continue
		}
		if isSOFMarker(segment.marker) {
			if newXMP != nil && !xmpEmitted {
				out = appendJPEGXMP(out, newXMP)
				xmpEmitted = true
			}
			if rewriteAPP13 && app13Replacement != nil && !app13Emitted {
				out = append(out, buildJPEGSegment(0xED, app13Replacement)...)
				app13Emitted = true
			}
		}
		out = append(out, data[segment.start:segment.end]...)
	}
	out = append(out, data[scanTailStart:]...)
	return out, nil
}
