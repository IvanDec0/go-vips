package codec

import (
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
)

func editError(message string) error {
	return core.NewError("edit metadata", message, nil)
}

func editTooLarge(message string) error {
	return core.NewError("edit metadata", message, core.ErrMetadataTooLarge)
}

// EditMetadata updates bounded descriptive metadata in a JPEG, PNG or WebP
// container without decoding or re-encoding pixel data. XMP is written for all
// three formats and IPTC-IIM is also updated in JPEG APP13 Photoshop blocks.
// Existing EXIF, GPS, ICC, comments and unrelated chunks/segments are copied
// byte-for-byte. Unsupported formats return ErrUnsupportedOperation.
func EditMetadata(data []byte, edit core.MetadataEdit) ([]byte, *core.MetadataReport, error) {
	if len(data) == 0 {
		return nil, nil, core.NewError("edit metadata", "", core.ErrEmptyInput)
	}
	format := core.DetectFormat(data)
	if format == core.FormatUnknown {
		return nil, nil, core.NewError("edit metadata", "", core.ErrUnsupportedFormat)
	}
	switch format {
	case core.FormatJPEG, core.FormatPNG, core.FormatWebP:
	default:
		return nil, nil, core.NewError("edit metadata", "format "+format.String()+" metadata editing is not supported", core.ErrUnsupportedOperation)
	}
	if err := validateMetadataEdit(edit); err != nil {
		return nil, nil, err
	}
	before, err := probeScrubFormat(format, data)
	if err != nil {
		return nil, nil, core.NewError("edit metadata", "cannot parse input headers", err)
	}
	if !metadataEditIsEmpty(edit) && before.XMP.Truncated {
		return nil, nil, editTooLarge("existing XMP packet exceeds supported size")
	}
	var out []byte
	switch format {
	case core.FormatJPEG:
		out, err = editJPEG(data, edit, before)
	case core.FormatPNG:
		out, err = editPNG(data, edit, before)
	case core.FormatWebP:
		out, err = editWebP(data, edit, before)
	}
	if err != nil {
		return nil, nil, err
	}
	after, err := probeScrubFormat(format, out)
	if err != nil {
		return nil, nil, core.NewError("edit metadata", "edited output failed validation", err)
	}
	after.Warnings = metadataWarnings(after)
	return out, after, nil
}

// metadataWarnings reports EXIF descriptive values that disagree with the
// matching XMP fields present in the same container. Both values must be
// present; EXIF is never modified by this package.
func metadataWarnings(report *core.MetadataReport) []string {
	if report == nil {
		return nil
	}
	var warnings []string
	add := func(exifTag, xmpField, exifValue, xmpValue string) {
		if strings.TrimSpace(exifValue) == "" || strings.TrimSpace(xmpValue) == "" {
			return
		}
		if strings.TrimSpace(exifValue) == strings.TrimSpace(xmpValue) {
			return
		}
		warnings = append(warnings, "EXIF "+exifTag+" differs from XMP "+xmpField+"; EXIF is preserved unchanged")
	}
	add("Artist", "creator", report.EXIF.Artist, report.XMP.Creator)
	add("Copyright", "rights", report.EXIF.Copyright, report.XMP.Copyright)
	add("ImageDescription", "description", report.EXIF.ImageDescription, report.XMP.Description)
	exifDate := report.EXIF.DateTimeOriginal
	if strings.TrimSpace(exifDate) == "" {
		exifDate = report.EXIF.Datetime
	}
	if strings.TrimSpace(exifDate) != "" && strings.TrimSpace(report.XMP.DateCreated) != "" &&
		metadataDatesConflict(exifDate, report.XMP.DateCreated) {
		warnings = append(warnings, "EXIF date differs from XMP CreateDate; EXIF is preserved unchanged")
	}
	return warnings
}
