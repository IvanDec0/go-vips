package codec

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/IvanDec0/go-vips/internal/core"
)

const (
	xmpRDFNamespace = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	xmpDCNamespace  = "http://purl.org/dc/elements/1.1/"
	xmpXMPNamespace = "http://ns.adobe.com/xap/1.0/"
	xmpXMLNamespace = "http://www.w3.org/XML/1998/namespace"

	maxMetadataEditFieldBytes = 0xFFFF
	maxMetadataEditKeywords   = maxIPTCKeywords
)

var metadataDateLayouts = []string{
	"2006-01-02",
	"2006-01-02T15:04",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04Z07:00",
}

type xmpDescriptive struct {
	Creator      string
	Copyright    string
	Title        string
	Description  string
	Keywords     []string
	DateCreated  string
	DateModified string
}

func metadataEditIsEmpty(edit core.MetadataEdit) bool {
	return edit.Creator == nil && edit.Copyright == nil && edit.Title == nil &&
		edit.Description == nil && edit.Keywords == nil &&
		edit.DateCreated == nil && edit.DateModified == nil
}

func metadataEditStringFields(edit core.MetadataEdit) []struct {
	name  string
	value *string
} {
	return []struct {
		name  string
		value *string
	}{
		{"Creator", edit.Creator},
		{"Copyright", edit.Copyright},
		{"Title", edit.Title},
		{"Description", edit.Description},
		{"DateCreated", edit.DateCreated},
		{"DateModified", edit.DateModified},
	}
}

func validXMLText(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if r < 0x20 || r == 0xFFFE || r == 0xFFFF {
			return false
		}
	}
	return true
}

func validateMetadataEdit(edit core.MetadataEdit) error {
	for _, field := range metadataEditStringFields(edit) {
		if field.value == nil {
			continue
		}
		value := *field.value
		if value == "" {
			continue
		}
		if len(value) > maxMetadataEditFieldBytes {
			return core.NewError("edit metadata", field.name+" exceeds maximum size", core.ErrMetadataTooLarge)
		}
		if !validXMLText(value) {
			return core.NewError("edit metadata", field.name+" contains invalid XML text", core.ErrInvalidOption)
		}
	}
	if edit.Keywords != nil {
		keywords := *edit.Keywords
		if len(keywords) > maxMetadataEditKeywords {
			return core.NewError("edit metadata", "keyword list exceeds maximum length", core.ErrMetadataTooLarge)
		}
		for _, keyword := range keywords {
			if keyword == "" {
				return core.NewError("edit metadata", "keyword cannot be empty", core.ErrInvalidOption)
			}
			if len(keyword) > maxMetadataEditFieldBytes {
				return core.NewError("edit metadata", "keyword exceeds maximum size", core.ErrMetadataTooLarge)
			}
			if !validXMLText(keyword) {
				return core.NewError("edit metadata", "keyword contains invalid XML text", core.ErrInvalidOption)
			}
		}
	}
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"DateCreated", edit.DateCreated},
		{"DateModified", edit.DateModified},
	} {
		if field.value == nil || *field.value == "" {
			continue
		}
		if _, ok := parseMetadataDate(*field.value); !ok {
			return core.NewError("edit metadata", field.name+" must be an ISO 8601 date or date-time", core.ErrInvalidOption)
		}
	}
	return nil
}

func parseMetadataDate(value string) (time.Time, bool) {
	if value == "" || value != strings.TrimSpace(value) {
		return time.Time{}, false
	}
	for _, layout := range metadataDateLayouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func metadataDateIPTC(value string) string {
	if value == "" {
		return ""
	}
	parsed, ok := parseMetadataDate(value)
	if !ok {
		return ""
	}
	return parsed.Format("20060102")
}

func exifDateKey(value string) (string, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"2006:01:02 15:04:05", "2006:01:02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format("20060102"), true
		}
	}
	return "", false
}

func metadataDatesConflict(exifValue, isoValue string) bool {
	if strings.TrimSpace(exifValue) == "" {
		return false
	}
	if isoValue == "" {
		return true
	}
	exifKey, exifOK := exifDateKey(exifValue)
	isoKey, isoOK := metadataDateKey(isoValue)
	if exifOK && isoOK {
		return exifKey != isoKey
	}
	return strings.TrimSpace(exifValue) != strings.TrimSpace(isoValue)
}

func metadataDateKey(value string) (string, bool) {
	parsed, ok := parseMetadataDate(value)
	if !ok {
		return "", false
	}
	return parsed.Format("20060102"), true
}

func xmpDescriptiveFromReport(xmp core.XMP) xmpDescriptive {
	return xmpDescriptive{
		Creator:      xmp.Creator,
		Copyright:    xmp.Copyright,
		Title:        xmp.Title,
		Description:  xmp.Description,
		Keywords:     append([]string(nil), xmp.Keywords...),
		DateCreated:  xmp.DateCreated,
		DateModified: xmp.DateModified,
	}
}

func (d xmpDescriptive) applyTo(xmp *core.XMP) {
	if xmp == nil {
		return
	}
	xmp.Creator = d.Creator
	xmp.Copyright = d.Copyright
	xmp.Title = d.Title
	xmp.Description = d.Description
	xmp.Keywords = append([]string(nil), d.Keywords...)
	xmp.DateCreated = d.DateCreated
	xmp.DateModified = d.DateModified
}

func (d xmpDescriptive) hasFields() bool {
	return d.Creator != "" || d.Copyright != "" || d.Title != "" ||
		d.Description != "" || len(d.Keywords) > 0 ||
		d.DateCreated != "" || d.DateModified != ""
}

func mergeMetadataEdit(existing xmpDescriptive, edit core.MetadataEdit) xmpDescriptive {
	if edit.Creator != nil {
		existing.Creator = *edit.Creator
	}
	if edit.Copyright != nil {
		existing.Copyright = *edit.Copyright
	}
	if edit.Title != nil {
		existing.Title = *edit.Title
	}
	if edit.Description != nil {
		existing.Description = *edit.Description
	}
	if edit.Keywords != nil {
		existing.Keywords = append([]string(nil), (*edit.Keywords)...)
	}
	if edit.DateCreated != nil {
		existing.DateCreated = *edit.DateCreated
	}
	if edit.DateModified != nil {
		existing.DateModified = *edit.DateModified
	}
	return existing
}

type xmpListItem struct {
	lang string
	text string
}

func pickXMPListItem(items []xmpListItem) string {
	for _, item := range items {
		if strings.EqualFold(item.lang, "x-default") && item.text != "" {
			return item.text
		}
	}
	for _, item := range items {
		if item.text != "" {
			return item.text
		}
	}
	if len(items) > 0 {
		return items[0].text
	}
	return ""
}

func parseXMPDescriptive(data []byte) xmpDescriptive {
	var fields xmpDescriptive
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var (
		activeDC   string
		activeDate string
		inLI       bool
		liLang     string
		liText     strings.Builder
		dcDirect   strings.Builder
		dcItems    []xmpListItem
		dateText   strings.Builder
	)
	resetDC := func() {
		activeDC = ""
		inLI = false
		liLang = ""
		liText.Reset()
		dcDirect.Reset()
		dcItems = nil
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Space == xmpRDFNamespace && t.Name.Local == "Description" {
				for _, attr := range t.Attr {
					if attr.Value == "" {
						continue
					}
					switch attr.Name.Space {
					case xmpDCNamespace:
						switch attr.Name.Local {
						case "creator":
							fields.Creator = attr.Value
						case "title":
							fields.Title = attr.Value
						case "description":
							fields.Description = attr.Value
						case "rights":
							fields.Copyright = attr.Value
						case "subject":
							fields.Keywords = []string{attr.Value}
						}
					case xmpXMPNamespace:
						switch attr.Name.Local {
						case "CreateDate":
							fields.DateCreated = attr.Value
						case "ModifyDate":
							fields.DateModified = attr.Value
						}
					}
				}
				continue
			}
			if t.Name.Space == xmpDCNamespace {
				switch t.Name.Local {
				case "title", "creator", "description", "rights", "subject":
					activeDC = t.Name.Local
					inLI = false
					liLang = ""
					liText.Reset()
					dcDirect.Reset()
					dcItems = nil
				}
				continue
			}
			if t.Name.Space == xmpRDFNamespace && t.Name.Local == "li" && activeDC != "" {
				inLI = true
				liLang = ""
				liText.Reset()
				for _, attr := range t.Attr {
					if attr.Name.Space == xmpXMLNamespace && attr.Name.Local == "lang" {
						liLang = attr.Value
					}
				}
				continue
			}
			if t.Name.Space == xmpXMPNamespace && (t.Name.Local == "CreateDate" || t.Name.Local == "ModifyDate") {
				activeDate = t.Name.Local
				dateText.Reset()
			}
		case xml.CharData:
			switch {
			case inLI:
				liText.Write(t)
			case activeDate != "":
				dateText.Write(t)
			case activeDC != "":
				dcDirect.Write(t)
			}
		case xml.EndElement:
			if t.Name.Space == xmpRDFNamespace && t.Name.Local == "li" && inLI {
				dcItems = append(dcItems, xmpListItem{lang: liLang, text: liText.String()})
				inLI = false
				liLang = ""
				liText.Reset()
				continue
			}
			if activeDC != "" && t.Name.Space == xmpDCNamespace && t.Name.Local == activeDC {
				switch activeDC {
				case "subject":
					if len(dcItems) > 0 {
						for _, item := range dcItems {
							if item.text != "" {
								fields.Keywords = append(fields.Keywords, item.text)
							}
						}
					} else if value := strings.TrimSpace(dcDirect.String()); value != "" {
						fields.Keywords = append(fields.Keywords, value)
					}
				case "creator":
					if len(dcItems) > 0 {
						parts := make([]string, 0, len(dcItems))
						for _, item := range dcItems {
							if item.text != "" {
								parts = append(parts, item.text)
							}
						}
						if len(parts) > 0 {
							fields.Creator = strings.Join(parts, ", ")
						}
					} else if value := strings.TrimSpace(dcDirect.String()); value != "" {
						fields.Creator = value
					}
				case "title":
					if value := pickXMPListItem(dcItems); value != "" {
						fields.Title = value
					} else if value := strings.TrimSpace(dcDirect.String()); value != "" {
						fields.Title = value
					}
				case "description":
					if value := pickXMPListItem(dcItems); value != "" {
						fields.Description = value
					} else if value := strings.TrimSpace(dcDirect.String()); value != "" {
						fields.Description = value
					}
				case "rights":
					if value := pickXMPListItem(dcItems); value != "" {
						fields.Copyright = value
					} else if value := strings.TrimSpace(dcDirect.String()); value != "" {
						fields.Copyright = value
					}
				}
				resetDC()
				continue
			}
			if activeDate != "" && t.Name.Space == xmpXMPNamespace && t.Name.Local == activeDate {
				value := strings.TrimSpace(dateText.String())
				if value != "" {
					if activeDate == "CreateDate" {
						fields.DateCreated = value
					} else {
						fields.DateModified = value
					}
				}
				activeDate = ""
				dateText.Reset()
			}
		}
	}
	return fields
}

func writeXMLEscaped(buffer *bytes.Buffer, value string) {
	_ = xml.EscapeText(buffer, []byte(value))
}

func buildXMPPacket(fields xmpDescriptive) []byte {
	if !fields.hasFields() {
		return nil
	}
	var b bytes.Buffer
	b.WriteString("<?xpacket begin=\"\xef\xbb\xbf\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>\n")
	b.WriteString("<x:xmpmeta xmlns:x=\"adobe:ns:meta/\">\n")
	b.WriteString(" <rdf:RDF xmlns:rdf=\"" + xmpRDFNamespace + "\">\n")
	b.WriteString("  <rdf:Description rdf:about=\"\" xmlns:dc=\"" + xmpDCNamespace + "\" xmlns:xmp=\"" + xmpXMPNamespace + "\">\n")
	if fields.Creator != "" {
		b.WriteString("   <dc:creator><rdf:Seq><rdf:li>")
		writeXMLEscaped(&b, fields.Creator)
		b.WriteString("</rdf:li></rdf:Seq></dc:creator>\n")
	}
	if fields.Description != "" {
		b.WriteString("   <dc:description><rdf:Alt><rdf:li xml:lang=\"x-default\">")
		writeXMLEscaped(&b, fields.Description)
		b.WriteString("</rdf:li></rdf:Alt></dc:description>\n")
	}
	if fields.Copyright != "" {
		b.WriteString("   <dc:rights><rdf:Alt><rdf:li xml:lang=\"x-default\">")
		writeXMLEscaped(&b, fields.Copyright)
		b.WriteString("</rdf:li></rdf:Alt></dc:rights>\n")
	}
	if len(fields.Keywords) > 0 {
		b.WriteString("   <dc:subject><rdf:Bag>")
		for _, keyword := range fields.Keywords {
			b.WriteString("<rdf:li>")
			writeXMLEscaped(&b, keyword)
			b.WriteString("</rdf:li>")
		}
		b.WriteString("</rdf:Bag></dc:subject>\n")
	}
	if fields.Title != "" {
		b.WriteString("   <dc:title><rdf:Alt><rdf:li xml:lang=\"x-default\">")
		writeXMLEscaped(&b, fields.Title)
		b.WriteString("</rdf:li></rdf:Alt></dc:title>\n")
	}
	if fields.DateCreated != "" {
		b.WriteString("   <xmp:CreateDate>")
		writeXMLEscaped(&b, fields.DateCreated)
		b.WriteString("</xmp:CreateDate>\n")
	}
	if fields.DateModified != "" {
		b.WriteString("   <xmp:ModifyDate>")
		writeXMLEscaped(&b, fields.DateModified)
		b.WriteString("</xmp:ModifyDate>\n")
	}
	b.WriteString("  </rdf:Description>\n")
	b.WriteString(" </rdf:RDF>\n")
	b.WriteString("</x:xmpmeta>\n")
	b.WriteString("<?xpacket end=\"w\"?>")
	return b.Bytes()
}
