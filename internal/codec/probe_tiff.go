package codec

import "github.com/IvanDec0/go-vips/internal/core"

func probeTIFF(data []byte) (*core.MetadataReport, error) {
	doc, ok := newTIFFDoc(data)
	if !ok {
		return nil, core.NewError("probe metadata", "invalid TIFF header", nil)
	}
	ifd0, ok := doc.u32(4)
	if !ok {
		return nil, core.NewError("probe metadata", "missing TIFF IFD", nil)
	}
	exif, ok := parseEXIFDoc(doc, ifd0)
	if !ok {
		return nil, core.NewError("probe metadata", "truncated TIFF IFD", nil)
	}
	report := &core.MetadataReport{
		Format:      core.FormatTIFF,
		EXIF:        exif.exif,
		Orientation: exif.exif.Orientation,
		GPS:         exif.gps,
		Thumbnail:   exif.thumbnail,
	}
	doc.walkIFD(ifd0, func(entry exifEntry) bool {
		switch entry.tag {
		case 256:
			if value, ok := doc.uintValue(entry); ok {
				report.Width = boundedDimension(value)
			}
		case 257:
			if value, ok := doc.uintValue(entry); ok {
				report.Height = boundedDimension(value)
			}
		case 700:
			raw, truncated, ok := doc.entryBytes(entry, maxXMPBytes)
			if ok {
				setXMPData(report, raw, truncated)
			}
		case 33723:
			raw, _, ok := doc.entryBytes(entry, maxIPTCBytes)
			if ok {
				mergeIPTC(&report.IPTC, parseIPTC(raw))
			}
		case 34675:
			raw, truncated, ok := doc.entryBytes(entry, maxICCBytes)
			if ok {
				report.ICC = parseICCData(raw, truncated)
			}
		}
		return true
	})
	return report, nil
}
