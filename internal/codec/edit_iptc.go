package codec

import (
	"bytes"
	"encoding/binary"

	"github.com/IvanDec0/go-vips/internal/core"
)

type photoshopResource struct {
	id   uint16
	raw  []byte
	data []byte
}

type iptcDataSet struct {
	record  byte
	dataset byte
	raw     []byte
}

func iptcEditAffects(edit core.MetadataEdit) bool {
	return edit.Title != nil || edit.Keywords != nil || edit.DateCreated != nil ||
		edit.Creator != nil || edit.Copyright != nil || edit.Description != nil
}

func parsePhotoshopResources(payload []byte) ([]photoshopResource, error) {
	if !hasStringPrefix(payload, photoshopHdr) {
		return nil, editError("invalid Photoshop APP13 header")
	}
	base := len(photoshopHdr)
	data := payload[base:]
	offset := 0
	resources := 0
	var out []photoshopResource
	for offset < len(data) {
		if resources >= maxPhotoshopResources {
			return nil, editTooLarge("too many Photoshop resources")
		}
		start := offset
		if len(data)-offset < 7 {
			return nil, editError("truncated Photoshop resource header")
		}
		signature := string(data[offset : offset+4])
		if signature != "8BIM" && signature != "8B64" {
			return nil, editError("invalid Photoshop resource signature")
		}
		offset += 4
		id := binary.BigEndian.Uint16(data[offset : offset+2])
		offset += 2
		nameLength := int(data[offset])
		offset++
		skip := nameLength
		if (1+nameLength)%2 != 0 {
			skip++
		}
		if skip > len(data)-offset {
			return nil, editError("truncated Photoshop resource name")
		}
		offset += skip
		if len(data)-offset < 4 {
			return nil, editError("truncated Photoshop resource size")
		}
		size := binary.BigEndian.Uint32(data[offset : offset+4])
		offset += 4
		if uint64(size) > uint64(len(data)-offset) {
			return nil, editError("truncated Photoshop resource data")
		}
		dataStart := offset
		offset += int(size)
		if size%2 == 1 {
			if offset >= len(data) {
				return nil, editError("truncated Photoshop resource padding")
			}
			offset++
		}
		out = append(out, photoshopResource{
			id:   id,
			raw:  payload[base+start : base+offset],
			data: data[dataStart : dataStart+int(size)],
		})
		resources++
	}
	return out, nil
}

func buildPhotoshopResource(id uint16, data []byte) []byte {
	out := make([]byte, 0, 4+2+2+4+len(data)+1)
	out = append(out, "8BIM"...)
	var idBytes [2]byte
	binary.BigEndian.PutUint16(idBytes[:], id)
	out = append(out, idBytes[:]...)
	out = append(out, 0x00, 0x00)
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(data)))
	out = append(out, size[:]...)
	out = append(out, data...)
	if len(data)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func parseIPTCDatasets(raw []byte) ([]iptcDataSet, error) {
	if len(raw) > maxIPTCBytes {
		return nil, editTooLarge("IPTC block exceeds supported size")
	}
	raw = bytes.TrimRight(raw, "\x00")
	var out []iptcDataSet
	offset := 0
	for offset < len(raw) {
		if len(out) >= maxIPTCDataSets {
			return nil, editTooLarge("too many IPTC datasets")
		}
		if raw[offset] != 0x1C {
			return nil, editError("invalid IPTC dataset marker")
		}
		if len(raw)-offset < 5 {
			return nil, editError("truncated IPTC dataset header")
		}
		record := raw[offset+1]
		dataset := raw[offset+2]
		lengthField := int(binary.BigEndian.Uint16(raw[offset+3 : offset+5]))
		pos := offset + 5
		length := lengthField
		if lengthField&0x8000 != 0 {
			lengthBytes := lengthField & 0x7FFF
			if lengthBytes < 1 || lengthBytes > 4 || len(raw)-pos < lengthBytes {
				return nil, editError("invalid extended IPTC dataset length")
			}
			var extended uint64
			for index := 0; index < lengthBytes; index++ {
				extended = extended<<8 | uint64(raw[pos+index])
			}
			pos += lengthBytes
			if extended > uint64(maxIPTCBytes) {
				return nil, editTooLarge("IPTC dataset exceeds supported size")
			}
			length = int(extended)
		}
		if length > len(raw)-pos {
			return nil, editError("truncated IPTC dataset value")
		}
		end := pos + length
		out = append(out, iptcDataSet{
			record:  record,
			dataset: dataset,
			raw:     raw[offset:end],
		})
		offset = end
	}
	return out, nil
}

func buildIPTCDataset(record, dataset byte, value string) ([]byte, error) {
	if len(value) > 0xFFFF {
		return nil, editTooLarge("IPTC field exceeds maximum size")
	}
	out := make([]byte, 0, 9+len(value))
	if len(value) <= 0x7FFF {
		out = append(out, 0x1C, record, dataset, byte(len(value)>>8), byte(len(value)))
	} else {
		// IPTC-IIM extended length: high bit marks a 2-byte big-endian length.
		out = append(out, 0x1C, record, dataset, 0x80, 0x02, byte(len(value)>>8), byte(len(value)))
	}
	out = append(out, value...)
	return out, nil
}

// mergeIPTCData applies edited IPTC-IIM fields to an existing stream while
// preserving all other datasets verbatim. It returns the new stream and
// whether the encoded bytes changed.
func mergeIPTCData(existingRaw []byte, edit core.MetadataEdit) ([]byte, bool, error) {
	targets := make(map[byte]bool)
	var desiredString = make(map[byte]string)
	var keywords []string
	if edit.Title != nil {
		targets[5] = true
		desiredString[5] = *edit.Title
	}
	if edit.Keywords != nil {
		targets[25] = true
		keywords = append([]string(nil), (*edit.Keywords)...)
	}
	if edit.DateCreated != nil {
		targets[55] = true
		desiredString[55] = metadataDateIPTC(*edit.DateCreated)
	}
	if edit.Creator != nil {
		targets[80] = true
		desiredString[80] = *edit.Creator
	}
	if edit.Copyright != nil {
		targets[116] = true
		desiredString[116] = *edit.Copyright
	}
	if edit.Description != nil {
		targets[120] = true
		desiredString[120] = *edit.Description
	}
	existing, err := parseIPTCDatasets(existingRaw)
	if err != nil {
		return nil, false, err
	}
	var out []byte
	for _, dataset := range existing {
		if dataset.record == 2 && targets[dataset.dataset] {
			continue
		}
		out = append(out, dataset.raw...)
	}
	for _, id := range []byte{5, 25, 55, 80, 116, 120} {
		if !targets[id] {
			continue
		}
		if id == 25 {
			for _, keyword := range keywords {
				built, err := buildIPTCDataset(2, 25, keyword)
				if err != nil {
					return nil, false, err
				}
				out = append(out, built...)
			}
			continue
		}
		value := desiredString[id]
		if value == "" {
			continue
		}
		built, err := buildIPTCDataset(2, id, value)
		if err != nil {
			return nil, false, err
		}
		out = append(out, built...)
	}
	if len(out) > maxIPTCBytes {
		return nil, false, editTooLarge("IPTC block exceeds supported size")
	}
	changed := !bytes.Equal(out, existingRaw)
	if !changed {
		out = append([]byte(nil), existingRaw...)
	}
	return out, changed, nil
}

// rewritePhotoshopBlocks merges all Photoshop APP13 resource blocks and
// updates the IPTC-IIM resource when the edited fields change it. preserved
// resources are copied byte-for-byte. A nil payload with rewrite=true means
// all Photoshop blocks should be removed.
func rewritePhotoshopBlocks(blocks [][]byte, edit core.MetadataEdit) ([]byte, bool, error) {
	if !iptcEditAffects(edit) {
		return nil, false, nil
	}
	var resources []photoshopResource
	var existingIPTC []byte
	for _, payload := range blocks {
		parsed, err := parsePhotoshopResources(payload)
		if err != nil {
			return nil, false, err
		}
		for _, resource := range parsed {
			if resource.id == 0x0404 {
				existingIPTC = append(existingIPTC, resource.data...)
			}
			resources = append(resources, resource)
		}
	}
	newIPTC, changed, err := mergeIPTCData(existingIPTC, edit)
	if err != nil {
		return nil, false, err
	}
	if !changed {
		return nil, false, nil
	}
	var body []byte
	emitted := false
	for _, resource := range resources {
		if resource.id == 0x0404 {
			if !emitted && len(newIPTC) > 0 {
				body = append(body, buildPhotoshopResource(0x0404, newIPTC)...)
				emitted = true
			}
			continue
		}
		body = append(body, resource.raw...)
	}
	if !emitted && len(newIPTC) > 0 {
		body = append(body, buildPhotoshopResource(0x0404, newIPTC)...)
	}
	if len(body) == 0 {
		return nil, true, nil
	}
	payloadLen := len(photoshopHdr) + len(body)
	if payloadLen > 0xFFFF-2 {
		return nil, false, editTooLarge("JPEG APP13 IPTC block exceeds APP13 segment limit")
	}
	payload := make([]byte, 0, payloadLen)
	payload = append(payload, photoshopHdr...)
	payload = append(payload, body...)
	return payload, true, nil
}
