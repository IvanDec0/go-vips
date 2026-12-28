package codec

import (
	"encoding/binary"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
)

func iptcText(raw []byte) string {
	if len(raw) > maxIPTCFieldBytes {
		raw = raw[:maxIPTCFieldBytes]
	}
	return strings.TrimRight(string(raw), "\x00")
}

// parseIPTC parses IPTC-IIM datasets bounded by maxIPTCBytes and
// maxIPTCDataSets.
func parseIPTC(raw []byte) core.IPTC {
	out := core.IPTC{}
	if len(raw) > maxIPTCBytes {
		raw = raw[:maxIPTCBytes]
	}
	datasets := 0
	for offset := 0; offset < len(raw) && datasets < maxIPTCDataSets; {
		if raw[offset] != 0x1C {
			offset++
			continue
		}
		if len(raw)-offset < 5 {
			break
		}
		record := raw[offset+1]
		dataset := raw[offset+2]
		length := int(binary.BigEndian.Uint16(raw[offset+3 : offset+5]))
		pos := offset + 5
		if length&0x8000 != 0 {
			lengthBytes := length & 0x7FFF
			if lengthBytes < 1 || lengthBytes > 4 || len(raw)-pos < lengthBytes {
				break
			}
			var extended uint64
			for index := 0; index < lengthBytes; index++ {
				extended = extended<<8 | uint64(raw[pos+index])
			}
			pos += lengthBytes
			if extended > uint64(maxIPTCBytes) {
				break
			}
			length = int(extended)
		}
		if length < 0 || pos > len(raw) || length > len(raw)-pos {
			break
		}
		value := raw[pos : pos+length]
		offset = pos + length
		datasets++
		out.Present = true
		if record != 2 {
			continue
		}
		switch dataset {
		case 5:
			out.Title = iptcText(value)
		case 25:
			if len(out.Keywords) < maxIPTCKeywords {
				if keyword := iptcText(value); keyword != "" {
					out.Keywords = append(out.Keywords, keyword)
				}
			}
		case 55:
			out.DateCreated = iptcText(value)
		case 80:
			out.Byline = iptcText(value)
		case 90:
			out.City = iptcText(value)
		case 101:
			out.Country = iptcText(value)
		case 105:
			out.Headline = iptcText(value)
		case 110:
			out.Credit = iptcText(value)
		case 115:
			out.Source = iptcText(value)
		case 116:
			out.Copyright = iptcText(value)
		case 120:
			out.Caption = iptcText(value)
		}
	}
	return out
}

func mergeIPTC(dst *core.IPTC, src core.IPTC) {
	if !src.Present {
		return
	}
	dst.Present = true
	if len(dst.Keywords)+len(src.Keywords) > maxIPTCKeywords {
		src.Keywords = src.Keywords[:maxIPTCKeywords-len(dst.Keywords)]
	}
	dst.Keywords = append(dst.Keywords, src.Keywords...)
	if src.Title != "" {
		dst.Title = src.Title
	}
	if src.Byline != "" {
		dst.Byline = src.Byline
	}
	if src.Caption != "" {
		dst.Caption = src.Caption
	}
	if src.Copyright != "" {
		dst.Copyright = src.Copyright
	}
	if src.DateCreated != "" {
		dst.DateCreated = src.DateCreated
	}
	if src.City != "" {
		dst.City = src.City
	}
	if src.Country != "" {
		dst.Country = src.Country
	}
	if src.Headline != "" {
		dst.Headline = src.Headline
	}
	if src.Credit != "" {
		dst.Credit = src.Credit
	}
	if src.Source != "" {
		dst.Source = src.Source
	}
}
