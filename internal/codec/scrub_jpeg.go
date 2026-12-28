package codec

import (
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
)

const jpegXMPExtendedPrefix = "http://ns.adobe.com/xmp/extension/\x00"

func buildJPEGSegment(marker byte, payload []byte) []byte {
	out := make([]byte, 0, len(payload)+4)
	length := len(payload) + 2
	out = append(out, 0xFF, marker, byte(length>>8), byte(length))
	out = append(out, payload...)
	return out
}

func scrubJPEG(data []byte, opts core.ScrubOptions, before *core.MetadataReport) ([]byte, core.MetadataKind, int, error) {
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, 0, 0, scrubError("invalid JPEG signature")
	}
	out := make([]byte, 0, len(data))
	out = append(out, data[0], data[1])

	orientation := before.Orientation
	needMinimal := !opts.KeepEXIF && !opts.DropOrientation && orientation >= 2 && orientation <= 8
	minimalEmitted := false
	var removed core.MetadataKind
	blocks := 0
	orientationMarked := false
	markOrientationRemoved := func() {
		if !orientationMarked && orientation != 0 {
			removed |= core.MetadataOrientation
			orientationMarked = true
		}
	}
	markGPS := func() {
		if before.GPS.Present {
			removed |= core.MetadataGPS
		}
	}

	sawSOF := false
	sawSOS := false
	offset := 2
	segments := 0
	for offset < len(data) {
		if segments >= maxProbeSegments {
			return nil, 0, 0, scrubError("too many JPEG segments")
		}
		markerStart := offset
		if data[offset] != 0xFF {
			return nil, 0, 0, scrubError("invalid JPEG marker")
		}
		for offset < len(data) && data[offset] == 0xFF {
			offset++
		}
		if offset >= len(data) {
			return nil, 0, 0, scrubError("truncated JPEG marker")
		}
		marker := data[offset]
		offset++
		segments++
		if marker == 0x00 {
			return nil, 0, 0, scrubError("invalid JPEG marker")
		}
		if marker == 0xD9 {
			return nil, 0, 0, scrubError("JPEG EOI before scan data")
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			out = append(out, data[markerStart:offset]...)
			continue
		}
		if len(data)-offset < 2 {
			return nil, 0, 0, scrubError("truncated JPEG segment length")
		}
		length := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if length < 2 || length > len(data)-offset {
			return nil, 0, 0, scrubError("invalid JPEG segment length")
		}
		segmentEnd := offset + length
		payload := data[offset+2 : segmentEnd]
		if marker == 0xDA {
			if err := validateJPEGScan(data, segmentEnd); err != nil {
				return nil, 0, 0, err
			}
			out = append(out, data[markerStart:]...)
			sawSOS = true
			break
		}
		keep := true
		var replacement []byte
		switch {
		case isSOFMarker(marker):
			if len(payload) < 5 {
				return nil, 0, 0, scrubError("invalid JPEG SOF segment")
			}
			sawSOF = true
		case marker == 0xE1:
			switch {
			case hasStringPrefix(payload, jpegExifPrefix):
				if opts.KeepEXIF {
					if opts.DropOrientation {
						if mutated, changed := stripEXIFOrientation(payload); changed {
							replacement = buildJPEGSegment(0xE1, mutated)
							markOrientationRemoved()
							blocks++
						}
					}
				} else {
					keep = false
					removed |= core.MetadataEXIF
					markGPS()
					blocks++
					if opts.DropOrientation {
						markOrientationRemoved()
					} else if needMinimal && !minimalEmitted {
						minimal := append([]byte(jpegExifPrefix), minimalEXIFTIFF(orientation)...)
						replacement = buildJPEGSegment(0xE1, minimal)
						minimalEmitted = true
					}
				}
			case hasStringPrefix(payload, jpegXMPPrefix), hasStringPrefix(payload, jpegXMPExtendedPrefix):
				if !opts.KeepXMP {
					keep = false
					removed |= core.MetadataXMP
					blocks++
				}
			}
		case marker == 0xE2:
			if hasStringPrefix(payload, jpegICCPrefix) && opts.StripICC {
				keep = false
				removed |= core.MetadataICC
				blocks++
			}
		case marker == 0xED:
			if hasStringPrefix(payload, photoshopHdr) && !opts.KeepIPTC {
				keep = false
				removed |= core.MetadataIPTC
				blocks++
			}
		case marker == 0xFE:
			if !opts.KeepComments {
				keep = false
				removed |= core.MetadataComments
				blocks++
			}
		}
		if replacement != nil {
			out = append(out, replacement...)
		} else if keep {
			out = append(out, data[markerStart:segmentEnd]...)
		}
		offset = segmentEnd
	}
	if !sawSOF {
		return nil, 0, 0, scrubError("JPEG SOF marker not found")
	}
	if !sawSOS {
		return nil, 0, 0, scrubError("JPEG scan data not found")
	}
	return out, removed, blocks, nil
}

// validateJPEGScan walks the marker structure after the first SOS header and
// requires a terminating EOI marker. It is bounded by maxProbeSegments for
// non-entropy marker segments; entropy bytes are scanned linearly.
func validateJPEGScan(data []byte, pos int) error {
	inEntropy := true
	markers := 0
	for {
		if pos > len(data) {
			return scrubError("truncated JPEG scan data")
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
					return scrubError("truncated JPEG scan data")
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
				return scrubError("JPEG scan data missing EOI marker")
			}
			inEntropy = false
			continue
		}
		if pos >= len(data) || data[pos] != 0xFF {
			return scrubError("invalid JPEG scan marker")
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			return scrubError("truncated JPEG marker")
		}
		code := data[pos]
		pos++
		markers++
		if markers > maxProbeSegments {
			return scrubError("too many JPEG segments")
		}
		if code == 0x00 {
			return scrubError("invalid JPEG marker")
		}
		if code == 0xD9 {
			return nil
		}
		if code == 0xD8 || code == 0x01 || (code >= 0xD0 && code <= 0xD7) {
			continue
		}
		if len(data)-pos < 2 {
			return scrubError("truncated JPEG segment length")
		}
		length := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if length < 2 || length > len(data)-pos {
			return scrubError("invalid JPEG segment length")
		}
		pos += length
		if code == 0xDA {
			inEntropy = true
		}
	}
}
