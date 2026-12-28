package codec

import (
	"encoding/binary"
	"math"

	"github.com/IvanDec0/go-vips/internal/core"
)

func encodeWebPChunk(fourcc string, payload []byte) []byte {
	out := make([]byte, 0, 8+len(payload)+len(payload)%2)
	out = append(out, fourcc...)
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(payload)))
	out = append(out, size[:]...)
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

// validateWebPContainer walks the RIFF chunk list and reports whether a VP8X
// chunk and an image-bearing chunk are present. It rejects truncated chunks
// and missing padding bytes.
func validateWebPContainer(data []byte, end int) (hasVP8X, hasImage bool, err error) {
	offset := 12
	chunks := 0
	for offset < end {
		if chunks >= maxProbeSegments {
			return false, false, scrubError("too many WebP chunks")
		}
		if end-offset < 8 {
			return false, false, scrubError("truncated WebP chunk header")
		}
		fourcc := string(data[offset : offset+4])
		size := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
		payloadStart := offset + 8
		if uint64(size) > uint64(end-payloadStart) {
			return false, false, scrubError("truncated WebP chunk")
		}
		next := payloadStart + int(size)
		if size%2 == 1 {
			if next >= end {
				return false, false, scrubError("truncated WebP chunk padding")
			}
			next++
		}
		chunks++
		switch fourcc {
		case "VP8X":
			if int(size) != 10 {
				return false, false, scrubError("invalid WebP VP8X chunk")
			}
			hasVP8X = true
		case "VP8 ", "VP8L", "ANMF":
			hasImage = true
		}
		offset = next
	}
	return hasVP8X, hasImage, nil
}

func scrubWebP(data []byte, opts core.ScrubOptions, before *core.MetadataReport) ([]byte, core.MetadataKind, int, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, 0, 0, scrubError("invalid WebP header")
	}
	riffSize := binary.LittleEndian.Uint32(data[4:8])
	if uint64(riffSize)+8 != uint64(len(data)) {
		return nil, 0, 0, scrubError("invalid or truncated WebP RIFF size")
	}
	end := len(data)
	hasVP8X, hasImage, err := validateWebPContainer(data, end)
	if err != nil {
		return nil, 0, 0, err
	}
	if !hasImage {
		return nil, 0, 0, scrubError("WebP image chunk not found")
	}
	if !hasVP8X {
		// A WebP without VP8X cannot carry EXIF/XMP/ICCP metadata by spec.
		out := make([]byte, len(data))
		copy(out, data)
		return out, 0, 0, nil
	}

	out := make([]byte, 0, len(data))
	out = append(out, data[:12]...)
	var vp8xFlagPositions []int
	hasEXIFOut, hasXMPOut, hasICCPOut := false, false, false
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

	offset := 12
	chunks := 0
	for offset < end {
		if chunks >= maxProbeSegments {
			return nil, 0, 0, scrubError("too many WebP chunks")
		}
		chunkStart := offset
		fourcc := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		payloadStart := offset + 8
		next := payloadStart + size
		chunkEnd := next
		if size%2 == 1 {
			chunkEnd = next + 1
		}
		payload := data[payloadStart : payloadStart+size]
		chunks++
		if fourcc == "VP8X" {
			chunkOutStart := len(out)
			out = append(out, data[chunkStart:chunkEnd]...)
			vp8xFlagPositions = append(vp8xFlagPositions, chunkOutStart+8)
			offset = chunkEnd
			continue
		}
		keep := true
		var replacement []byte
		switch fourcc {
		case "EXIF":
			if opts.KeepEXIF {
				if opts.DropOrientation {
					if mutated, changed := stripEXIFOrientation(payload); changed {
						replacement = encodeWebPChunk("EXIF", mutated)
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
					minimal := minimalEXIFTIFF(orientation)
					if hasStringPrefix(payload, jpegExifPrefix) {
						minimal = append([]byte(jpegExifPrefix), minimal...)
					}
					replacement = encodeWebPChunk("EXIF", minimal)
					minimalEmitted = true
				}
			}
		case "XMP ":
			if !opts.KeepXMP {
				keep = false
				removed |= core.MetadataXMP
				blocks++
			}
		case "ICCP":
			if opts.StripICC {
				keep = false
				removed |= core.MetadataICC
				blocks++
			}
		}
		if replacement != nil {
			out = append(out, replacement...)
			if fourcc == "EXIF" {
				hasEXIFOut = true
			}
		} else if keep {
			out = append(out, data[chunkStart:chunkEnd]...)
			switch fourcc {
			case "EXIF":
				hasEXIFOut = true
			case "XMP ":
				hasXMPOut = true
			case "ICCP":
				hasICCPOut = true
			}
		}
		offset = chunkEnd
	}
	if blocks > 0 {
		for _, position := range vp8xFlagPositions {
			flags := out[position]
			flags &^= 0x20 | 0x08 | 0x04
			if hasICCPOut {
				flags |= 0x20
			}
			if hasEXIFOut {
				flags |= 0x08
			}
			if hasXMPOut {
				flags |= 0x04
			}
			out[position] = flags
		}
	}
	if uint64(len(out)-8) > math.MaxUint32 {
		return nil, 0, 0, scrubError("scrubbed WebP exceeds RIFF size limit")
	}
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	return out, removed, blocks, nil
}
