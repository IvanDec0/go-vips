package codec

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"

	"github.com/IvanDec0/go-vips/internal/core"
)

func encodePNGChunk(chunkType string, payload []byte) []byte {
	out := make([]byte, 0, 12+len(payload))
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
	out = append(out, header[:]...)
	out = append(out, chunkType...)
	out = append(out, payload...)
	var checksum [4]byte
	binary.BigEndian.PutUint32(checksum[:], crc32.ChecksumIEEE(out[4:]))
	out = append(out, checksum[:]...)
	return out
}

func pngChunkKeyword(payload []byte) string {
	nul := bytes.IndexByte(payload, 0)
	if nul < 0 {
		return ""
	}
	return string(payload[:nul])
}

func scrubPNG(data []byte, opts core.ScrubOptions, before *core.MetadataReport) ([]byte, core.MetadataKind, int, error) {
	if len(data) < len(pngSignature) || !bytes.Equal(data[:len(pngSignature)], pngSignature) {
		return nil, 0, 0, scrubError("invalid PNG signature")
	}
	out := make([]byte, 0, len(data))
	out = append(out, pngSignature...)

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

	offset := len(pngSignature)
	chunks := 0
	sawIHDR := false
	sawIDAT := false
	sawIEND := false
	for offset < len(data) {
		if chunks >= maxProbeSegments {
			return nil, 0, 0, scrubError("too many PNG chunks")
		}
		if len(data)-offset < 12 {
			return nil, 0, 0, scrubError("truncated PNG chunk header")
		}
		lengthU := binary.BigEndian.Uint32(data[offset : offset+4])
		chunkType := string(data[offset+4 : offset+8])
		dataStart := offset + 8
		if uint64(lengthU)+4 > uint64(len(data)-dataStart) {
			return nil, 0, 0, scrubError("truncated PNG chunk")
		}
		length := int(lengthU)
		chunkStart := offset
		chunkEnd := dataStart + length + 4
		payload := data[dataStart : dataStart+length]
		chunks++
		if sawIEND {
			return nil, 0, 0, scrubError("PNG data after IEND")
		}
		if !sawIHDR {
			if chunkType != "IHDR" {
				return nil, 0, 0, scrubError("PNG IHDR chunk must be first")
			}
			if length != 13 {
				return nil, 0, 0, scrubError("invalid PNG IHDR chunk")
			}
			if binary.BigEndian.Uint32(payload[0:4]) == 0 || binary.BigEndian.Uint32(payload[4:8]) == 0 {
				return nil, 0, 0, scrubError("invalid PNG dimensions")
			}
			sawIHDR = true
			out = append(out, data[chunkStart:chunkEnd]...)
			offset = chunkEnd
			continue
		}
		keep := true
		var replacement []byte
		switch chunkType {
		case "IHDR":
			return nil, 0, 0, scrubError("duplicate PNG IHDR chunk")
		case "IEND":
			if length != 0 {
				return nil, 0, 0, scrubError("invalid PNG IEND chunk")
			}
			sawIEND = true
			out = append(out, data[chunkStart:chunkEnd]...)
			offset = chunkEnd
			continue
		case "IDAT":
			sawIDAT = true
		case "eXIf":
			if opts.KeepEXIF {
				if opts.DropOrientation {
					if mutated, changed := stripEXIFOrientation(payload); changed {
						replacement = encodePNGChunk("eXIf", mutated)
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
					replacement = encodePNGChunk("eXIf", minimalEXIFTIFF(orientation))
					minimalEmitted = true
				}
			}
		case "tEXt", "zTXt", "iTXt":
			keyword := pngChunkKeyword(payload)
			if keyword == pngXMPKeyword {
				if !opts.KeepXMP {
					keep = false
					removed |= core.MetadataXMP
					blocks++
				}
			} else if !opts.KeepComments {
				keep = false
				removed |= core.MetadataComments
				blocks++
			}
		case "iCCP":
			if opts.StripICC {
				keep = false
				removed |= core.MetadataICC
				blocks++
			}
		}
		if replacement != nil {
			out = append(out, replacement...)
		} else if keep {
			out = append(out, data[chunkStart:chunkEnd]...)
		}
		offset = chunkEnd
	}
	if !sawIHDR {
		return nil, 0, 0, scrubError("PNG IHDR chunk not found")
	}
	if !sawIDAT {
		return nil, 0, 0, scrubError("PNG IDAT chunk not found")
	}
	if !sawIEND {
		return nil, 0, 0, scrubError("PNG IEND chunk not found")
	}
	return out, removed, blocks, nil
}
