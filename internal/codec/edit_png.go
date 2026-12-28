package codec

import (
	"bytes"
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
)

type pngEditChunk struct {
	chunkType string
	raw       []byte
	payload   []byte
}

func isPNGXMPChunk(chunkType string, payload []byte) bool {
	switch chunkType {
	case "tEXt", "zTXt", "iTXt":
		return pngChunkKeyword(payload) == pngXMPKeyword
	default:
		return false
	}
}

func scanPNGForEdit(data []byte) ([]pngEditChunk, error) {
	if len(data) < len(pngSignature) || !bytes.Equal(data[:len(pngSignature)], pngSignature) {
		return nil, editError("invalid PNG signature")
	}
	offset := len(pngSignature)
	chunks := 0
	sawIHDR := false
	sawIDAT := false
	sawIEND := false
	var out []pngEditChunk
	for offset < len(data) {
		if chunks >= maxProbeSegments {
			return nil, editError("too many PNG chunks")
		}
		if sawIEND {
			return nil, editError("PNG data after IEND")
		}
		if len(data)-offset < 12 {
			return nil, editError("truncated PNG chunk header")
		}
		lengthU := binary.BigEndian.Uint32(data[offset : offset+4])
		chunkType := string(data[offset+4 : offset+8])
		dataStart := offset + 8
		if uint64(lengthU)+4 > uint64(len(data)-dataStart) {
			return nil, editError("truncated PNG chunk")
		}
		length := int(lengthU)
		chunkEnd := dataStart + length + 4
		payload := data[dataStart : dataStart+length]
		raw := data[offset:chunkEnd]
		chunks++
		if !sawIHDR {
			if chunkType != "IHDR" {
				return nil, editError("PNG IHDR chunk must be first")
			}
			if length != 13 {
				return nil, editError("invalid PNG IHDR chunk")
			}
			if binary.BigEndian.Uint32(payload[0:4]) == 0 || binary.BigEndian.Uint32(payload[4:8]) == 0 {
				return nil, editError("invalid PNG dimensions")
			}
			sawIHDR = true
		} else {
			switch chunkType {
			case "IHDR":
				return nil, editError("duplicate PNG IHDR chunk")
			case "IDAT":
				sawIDAT = true
			case "IEND":
				if length != 0 {
					return nil, editError("invalid PNG IEND chunk")
				}
				sawIEND = true
			}
		}
		out = append(out, pngEditChunk{chunkType: chunkType, raw: raw, payload: payload})
		offset = chunkEnd
	}
	if !sawIHDR {
		return nil, editError("PNG IHDR chunk not found")
	}
	if !sawIDAT {
		return nil, editError("PNG IDAT chunk not found")
	}
	if !sawIEND {
		return nil, editError("PNG IEND chunk not found")
	}
	return out, nil
}

func buildPNGiTXTPayload(keyword, language, text string) []byte {
	out := make([]byte, 0, len(keyword)+5+len(language)+len(text))
	out = append(out, keyword...)
	out = append(out, 0, 0, 0)
	out = append(out, language...)
	out = append(out, 0, 0)
	out = append(out, text...)
	return out
}

func editPNG(data []byte, edit core.MetadataEdit, before *core.MetadataReport) ([]byte, error) {
	chunks, err := scanPNGForEdit(data)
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
		return nil, editTooLarge("PNG XMP packet exceeds supported size")
	}
	hasExistingXMP := false
	for _, chunk := range chunks {
		if isPNGXMPChunk(chunk.chunkType, chunk.payload) {
			hasExistingXMP = true
			break
		}
	}
	out := make([]byte, 0, len(data)+len(newXMP)+64)
	out = append(out, pngSignature...)
	xmpEmitted := false
	for _, chunk := range chunks {
		if isPNGXMPChunk(chunk.chunkType, chunk.payload) {
			if !xmpEmitted && newXMP != nil {
				payload := buildPNGiTXTPayload(pngXMPKeyword, "", string(newXMP))
				out = append(out, encodePNGChunk("iTXt", payload)...)
				xmpEmitted = true
			}
			continue
		}
		out = append(out, chunk.raw...)
		if chunk.chunkType == "IHDR" && !hasExistingXMP && newXMP != nil && !xmpEmitted {
			payload := buildPNGiTXTPayload(pngXMPKeyword, "", string(newXMP))
			out = append(out, encodePNGChunk("iTXt", payload)...)
			xmpEmitted = true
		}
	}
	return out, nil
}
