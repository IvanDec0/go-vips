package codec

import (
	"bytes"
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
)

const (
	jpegXMPPrefix  = "http://ns.adobe.com/xap/1.0/\x00"
	jpegExifPrefix = "Exif\x00\x00"
	jpegICCPrefix  = "ICC_PROFILE\x00"
	photoshopHdr   = "Photoshop 3.0\x00"
)

type jpegICCPart struct {
	seq   int
	total int
	data  []byte
}

func isSOFMarker(marker byte) bool {
	switch marker {
	case 0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF:
		return true
	default:
		return false
	}
}

func probeJPEG(data []byte) (*core.MetadataReport, error) {
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, core.NewError("probe metadata", "invalid JPEG signature", nil)
	}
	report := &core.MetadataReport{Format: core.FormatJPEG}
	var iccParts []jpegICCPart
	offset := 2
	segments := 0
	sawSOF := false
	for offset < len(data) && segments < maxProbeSegments {
		if data[offset] != 0xFF {
			break
		}
		for offset < len(data) && data[offset] == 0xFF {
			offset++
		}
		if offset >= len(data) {
			break
		}
		marker := data[offset]
		offset++
		segments++
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if marker == 0x00 || len(data)-offset < 2 {
			break
		}
		length := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if length < 2 || length > len(data)-offset {
			break
		}
		payload := data[offset+2 : offset+length]
		offset += length
		switch {
		case isSOFMarker(marker):
			if len(payload) >= 5 {
				height := int(binary.BigEndian.Uint16(payload[1:3]))
				width := int(binary.BigEndian.Uint16(payload[3:5]))
				report.Width = width
				report.Height = height
				sawSOF = true
			}
		case marker == 0xE1:
			handleJPEGAPP1(report, payload)
		case marker == 0xE2:
			handleJPEGAPP2(&iccParts, payload)
		case marker == 0xED:
			handleJPEGAPP13(report, payload)
		case marker == 0xFE:
			appendComment(report, payload)
		}
	}
	if !sawSOF {
		return nil, core.NewError("probe metadata", "JPEG SOF marker not found", nil)
	}
	finalizeJPEGICC(report, iccParts)
	return report, nil
}

func handleJPEGAPP1(report *core.MetadataReport, payload []byte) {
	if len(payload) >= len(jpegExifPrefix) && string(payload[:len(jpegExifPrefix)]) == jpegExifPrefix {
		if result, ok := parseEXIFResult(payload[len(jpegExifPrefix):]); ok {
			applyEXIFResult(report, result)
		}
		return
	}
	if bytes.HasPrefix(payload, []byte(jpegXMPPrefix)) {
		setXMPData(report, payload[len(jpegXMPPrefix):], false)
	}
}

func handleJPEGAPP2(parts *[]jpegICCPart, payload []byte) {
	if len(payload) < len(jpegICCPrefix)+2 || string(payload[:len(jpegICCPrefix)]) != jpegICCPrefix {
		return
	}
	if len(*parts) >= maxICCSegments {
		return
	}
	seq := int(payload[len(jpegICCPrefix)])
	total := int(payload[len(jpegICCPrefix)+1])
	if seq < 1 || total < 1 || seq > total || total > 255 {
		return
	}
	*parts = append(*parts, jpegICCPart{
		seq:   seq,
		total: total,
		data:  payload[len(jpegICCPrefix)+2:],
	})
}

func finalizeJPEGICC(report *core.MetadataReport, parts []jpegICCPart) {
	if len(parts) == 0 {
		return
	}
	totalCount := parts[0].total
	if totalCount < 1 || totalCount > maxICCSegments {
		report.ICC = core.ICC{Present: true, Truncated: true}
		return
	}
	ordered := make([]*jpegICCPart, totalCount+1)
	totalSize := 0
	for index := range parts {
		part := &parts[index]
		if part.total != totalCount || part.seq < 1 || part.seq > totalCount {
			continue
		}
		if ordered[part.seq] != nil {
			continue
		}
		ordered[part.seq] = part
		totalSize += len(part.data)
	}
	complete := true
	for seq := 1; seq <= totalCount; seq++ {
		if ordered[seq] == nil {
			complete = false
			break
		}
	}
	if complete && totalSize <= maxICCBytes {
		profile := make([]byte, 0, totalSize)
		for seq := 1; seq <= totalCount; seq++ {
			profile = append(profile, ordered[seq].data...)
		}
		report.ICC = parseICCProfile(profile)
		return
	}
	report.ICC = core.ICC{
		Present:   true,
		Size:      totalSize,
		Truncated: true,
	}
}

func handleJPEGAPP13(report *core.MetadataReport, payload []byte) {
	if len(payload) < len(photoshopHdr) || string(payload[:len(photoshopHdr)]) != photoshopHdr {
		return
	}
	data := payload[len(photoshopHdr):]
	offset := 0
	resources := 0
	for offset < len(data) && resources < maxPhotoshopResources {
		if len(data)-offset < 4 {
			return
		}
		signature := string(data[offset : offset+4])
		if signature != "8BIM" && signature != "8B64" {
			return
		}
		offset += 4
		if len(data)-offset < 2 {
			return
		}
		id := binary.BigEndian.Uint16(data[offset : offset+2])
		offset += 2
		if offset >= len(data) {
			return
		}
		nameLength := int(data[offset])
		offset++
		skip := nameLength
		if (1+nameLength)%2 != 0 {
			skip++
		}
		if skip < 0 || skip > len(data)-offset {
			return
		}
		offset += skip
		if len(data)-offset < 4 {
			return
		}
		size := binary.BigEndian.Uint32(data[offset : offset+4])
		offset += 4
		if uint64(size) > uint64(len(data)-offset) {
			return
		}
		resource := data[offset : offset+int(size)]
		offset += int(size)
		if size%2 == 1 && offset < len(data) {
			offset++
		}
		resources++
		switch id {
		case 0x0404:
			mergeIPTC(&report.IPTC, parseIPTC(resource))
		case 0x040C:
			report.Thumbnail = true
		}
	}
}
