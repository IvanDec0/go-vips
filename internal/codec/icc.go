package codec

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"

	"github.com/IvanDec0/go-vips/internal/core"
)

func parseICCProfile(raw []byte) core.ICC {
	profile := core.ICC{Present: true, Size: len(raw)}
	if len(raw) >= 4 {
		declared := binary.BigEndian.Uint32(raw[:4])
		if declared > 0 && uint64(declared) <= uint64(maxICCBytes) {
			profile.Size = int(declared)
		}
	}
	if len(raw) < 132 || string(raw[36:40]) != "acsp" {
		return profile
	}
	tagCount := binary.BigEndian.Uint32(raw[128:132])
	if tagCount == 0 || tagCount > maxICCTagCount {
		return profile
	}
	tableEnd := 132 + int(tagCount)*12
	if tableEnd < 132 || tableEnd > len(raw) {
		return profile
	}
	for index := 0; index < int(tagCount); index++ {
		entryOffset := 132 + index*12
		if string(raw[entryOffset:entryOffset+4]) != "desc" {
			continue
		}
		offset := binary.BigEndian.Uint32(raw[entryOffset+4 : entryOffset+8])
		size := binary.BigEndian.Uint32(raw[entryOffset+8 : entryOffset+12])
		if uint64(offset) > uint64(len(raw)) || uint64(size) > uint64(len(raw))-uint64(offset) || size == 0 {
			return profile
		}
		if description := parseICCTag(raw[int(offset) : int(offset)+int(size)]); description != "" {
			profile.Description = description
		}
		return profile
	}
	return profile
}

func parseICCTag(tag []byte) string {
	if len(tag) < 8 {
		return ""
	}
	switch string(tag[:4]) {
	case "desc":
		if len(tag) < 12 {
			return ""
		}
		count := binary.BigEndian.Uint32(tag[8:12])
		start := 12
		if uint64(count) > uint64(len(tag)-start) {
			count = uint32(len(tag) - start)
		}
		return strings.TrimRight(string(tag[start:start+int(count)]), "\x00")
	case "text":
		return strings.TrimRight(string(tag[8:]), "\x00")
	case "mluc":
		if len(tag) < 16 {
			return ""
		}
		recordCount := binary.BigEndian.Uint32(tag[8:12])
		recordSize := binary.BigEndian.Uint32(tag[12:16])
		if recordCount == 0 || recordSize < 12 || uint64(recordSize) > uint64(len(tag)-16) {
			return ""
		}
		record := tag[16 : 16+int(recordSize)]
		length := binary.BigEndian.Uint32(record[8:12])
		offset := binary.BigEndian.Uint32(record[12:16])
		if uint64(offset) > uint64(len(tag)) || uint64(length) > uint64(len(tag))-uint64(offset) {
			return ""
		}
		raw := tag[int(offset) : int(offset)+int(length)]
		if len(raw)%2 != 0 {
			return strings.TrimRight(string(raw), "\x00")
		}
		units := make([]uint16, 0, len(raw)/2)
		for index := 0; index+2 <= len(raw); index += 2 {
			units = append(units, binary.BigEndian.Uint16(raw[index:index+2]))
		}
		return strings.TrimRight(string(utf16.Decode(units)), "\x00")
	default:
		return ""
	}
}
