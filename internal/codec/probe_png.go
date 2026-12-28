package codec

import (
	"bytes"
	"encoding/binary"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

const pngXMPKeyword = "XML:com.adobe.xmp"

func probePNG(data []byte) (*core.MetadataReport, error) {
	if len(data) < len(pngSignature) || !bytes.Equal(data[:len(pngSignature)], pngSignature) {
		return nil, core.NewError("probe metadata", "invalid PNG signature", nil)
	}
	report := &core.MetadataReport{Format: core.FormatPNG}
	offset := len(pngSignature)
	chunks := 0
	sawIHDR := false
	for offset+12 <= len(data) && chunks < maxProbeSegments {
		length := binary.BigEndian.Uint32(data[offset : offset+4])
		chunkType := string(data[offset+4 : offset+8])
		dataStart := offset + 8
		remaining := len(data) - dataStart
		if uint64(length)+4 > uint64(remaining) {
			if chunkType == "IHDR" && !sawIHDR {
				return nil, core.NewError("probe metadata", "truncated PNG IHDR", nil)
			}
			break
		}
		payload := data[dataStart : dataStart+int(length)]
		offset = dataStart + int(length) + 4
		chunks++
		switch chunkType {
		case "IHDR":
			if sawIHDR {
				break
			}
			if len(payload) < 13 {
				return nil, core.NewError("probe metadata", "truncated PNG IHDR", nil)
			}
			width := binary.BigEndian.Uint32(payload[0:4])
			height := binary.BigEndian.Uint32(payload[4:8])
			if width == 0 || height == 0 {
				return nil, core.NewError("probe metadata", "invalid PNG dimensions", nil)
			}
			report.Width = boundedDimension(width)
			report.Height = boundedDimension(height)
			sawIHDR = true
		case "eXIf":
			if result, ok := parseEXIFResult(payload); ok {
				applyEXIFResult(report, result)
			}
		case "tEXt":
			handlePNGTextChunk(report, payload)
		case "zTXt":
			handlePNGzTXt(report, payload)
		case "iTXt":
			handlePNGiTXt(report, payload)
		case "iCCP":
			parsePNGiCCP(report, payload)
		case "IDAT":
			// Pixel data is intentionally skipped without inflating or decoding.
		case "IEND":
			offset = len(data)
		}
	}
	if !sawIHDR {
		return nil, core.NewError("probe metadata", "PNG IHDR chunk not found", nil)
	}
	return report, nil
}

func parsePNGiCCP(report *core.MetadataReport, payload []byte) {
	report.ICC.Present = true
	nul := bytes.IndexByte(payload, 0)
	if nul < 0 || nul+2 > len(payload) {
		report.ICC.Truncated = true
		return
	}
	if payload[nul+1] != 0 {
		report.ICC.Truncated = true
		return
	}
	raw, truncated := inflateBounded(payload[nul+2:], maxICCBytes)
	report.ICC = parseICCData(raw, truncated)
}

func handlePNGTextChunk(report *core.MetadataReport, payload []byte) {
	nul := bytes.IndexByte(payload, 0)
	if nul < 0 {
		return
	}
	keyword := string(payload[:nul])
	raw := payload[nul+1:]
	truncated := false
	if len(raw) > maxTextBytes {
		raw = raw[:maxTextBytes]
		truncated = true
	}
	if keyword == pngXMPKeyword {
		setXMPData(report, raw, truncated)
		return
	}
	appendTextEntry(report, keyword, "", raw, truncated)
}

func handlePNGzTXt(report *core.MetadataReport, payload []byte) {
	nul := bytes.IndexByte(payload, 0)
	if nul < 0 || nul+2 > len(payload) {
		return
	}
	keyword := string(payload[:nul])
	if payload[nul+1] != 0 {
		return
	}
	limit := maxTextBytes
	if keyword == pngXMPKeyword {
		limit = maxXMPBytes
	}
	raw, truncated := inflateBounded(payload[nul+2:], limit)
	if keyword == pngXMPKeyword {
		setXMPData(report, raw, truncated)
		return
	}
	appendTextEntry(report, keyword, "", raw, truncated)
}

func handlePNGiTXt(report *core.MetadataReport, payload []byte) {
	keywordEnd := bytes.IndexByte(payload, 0)
	if keywordEnd < 0 || keywordEnd+3 > len(payload) {
		return
	}
	keyword := string(payload[:keywordEnd])
	rest := payload[keywordEnd+1:]
	compressed := rest[0]
	compressionMethod := rest[1]
	rest = rest[2:]
	languageEnd := bytes.IndexByte(rest, 0)
	if languageEnd < 0 {
		return
	}
	language := string(rest[:languageEnd])
	rest = rest[languageEnd+1:]
	translatedEnd := bytes.IndexByte(rest, 0)
	if translatedEnd < 0 {
		return
	}
	raw := rest[translatedEnd+1:]
	limit := maxTextBytes
	if keyword == pngXMPKeyword {
		limit = maxXMPBytes
	}
	truncated := false
	switch compressed {
	case 0:
		if len(raw) > limit {
			raw = raw[:limit]
			truncated = true
		}
	case 1:
		if compressionMethod != 0 {
			return
		}
		raw, truncated = inflateBounded(raw, limit)
		handlePNGTextDecoded(report, keyword, language, raw, truncated)
		return
	default:
		return
	}
	handlePNGTextDecoded(report, keyword, language, raw, truncated)
}

func handlePNGTextDecoded(report *core.MetadataReport, keyword, language string, raw []byte, truncated bool) {
	if keyword == pngXMPKeyword {
		setXMPData(report, raw, truncated)
		return
	}
	if len(raw) > maxTextBytes {
		raw = raw[:maxTextBytes]
		truncated = true
	}
	appendTextEntry(report, keyword, strings.TrimSpace(language), raw, truncated)
}
