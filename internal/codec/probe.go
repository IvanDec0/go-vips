package codec

import (
	"bytes"
	"compress/zlib"
	"io"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
)

// ProbeMetadata inspects container headers and metadata segments without
// decoding pixel data. Supported formats are JPEG, PNG, WebP, TIFF and GIF.
// Unknown formats return ErrUnsupportedFormat and detected formats without a
// header probe return ErrUnsupportedOperation.
func ProbeMetadata(data []byte) (*core.MetadataReport, error) {
	if len(data) == 0 {
		return nil, core.NewError("probe metadata", "", core.ErrEmptyInput)
	}
	format := core.DetectFormat(data)
	if format == core.FormatUnknown {
		return nil, core.NewError("probe metadata", "", core.ErrUnsupportedFormat)
	}
	var (
		report *core.MetadataReport
		err    error
	)
	switch format {
	case core.FormatJPEG:
		report, err = probeJPEG(data)
	case core.FormatPNG:
		report, err = probePNG(data)
	case core.FormatWebP:
		report, err = probeWebP(data)
	case core.FormatTIFF:
		report, err = probeTIFF(data)
	case core.FormatGIF:
		report, err = probeGIF(data)
	default:
		return nil, core.NewError("probe metadata", "format "+format.String()+" metadata probe is not supported", core.ErrUnsupportedOperation)
	}
	if err != nil {
		return nil, err
	}
	if report != nil {
		report.Warnings = metadataWarnings(report)
	}
	return report, nil
}

func boundedDimension(value uint32) int {
	if value == 0 || uint64(value) > uint64(maxReportDimension) {
		return 0
	}
	return int(value)
}

func applyEXIFResult(report *core.MetadataReport, result *exifResult) {
	if report == nil || result == nil {
		return
	}
	report.EXIF = result.exif
	report.Orientation = result.exif.Orientation
	report.GPS = result.gps
	if result.thumbnail {
		report.Thumbnail = true
	}
}

func setXMPData(report *core.MetadataReport, raw []byte, truncated bool) {
	if report == nil {
		return
	}
	report.XMP.Present = true
	raw = bytes.TrimRight(raw, "\x00")
	if len(raw) > maxXMPBytes {
		raw = raw[:maxXMPBytes]
		truncated = true
	}
	if truncated {
		report.XMP.Truncated = true
	}
	if report.XMP.XML == "" && len(raw) > 0 {
		report.XMP.XML = string(raw)
		parseXMPDescriptive(raw).applyTo(&report.XMP)
	}
}

func appendComment(report *core.MetadataReport, raw []byte) {
	if report == nil || len(report.Comments) >= maxComments {
		return
	}
	if len(raw) > maxCommentBytes {
		raw = raw[:maxCommentBytes]
	}
	text := strings.TrimRight(string(raw), "\x00")
	if text == "" {
		return
	}
	report.Comments = append(report.Comments, text)
}

func appendTextEntry(report *core.MetadataReport, keyword, language string, raw []byte, truncated bool) {
	if report == nil || len(report.Text) >= maxTextEntries {
		return
	}
	if len(keyword) > 256 {
		keyword = keyword[:256]
	}
	if len(language) > 64 {
		language = language[:64]
	}
	if len(raw) > maxTextBytes {
		raw = raw[:maxTextBytes]
		truncated = true
	}
	text := strings.TrimRight(string(raw), "\x00")
	report.Text = append(report.Text, core.TextEntry{
		Keyword:   keyword,
		Language:  language,
		Text:      text,
		Truncated: truncated,
	})
	if strings.EqualFold(keyword, "Comment") || strings.EqualFold(keyword, "Description") {
		appendComment(report, []byte(text))
	}
}

// inflateBounded decompresses a zlib stream up to limit bytes. It allocates at
// most limit+1 bytes and reports whether the stream was truncated or invalid.
func inflateBounded(compressed []byte, limit int) ([]byte, bool) {
	if limit < 0 {
		limit = 0
	}
	reader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, true
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	truncated := err != nil
	if len(data) > limit {
		data = data[:limit]
		truncated = true
	}
	return data, truncated
}

func parseICCData(raw []byte, truncated bool) core.ICC {
	profile := parseICCProfile(raw)
	if truncated {
		profile.Truncated = true
	}
	return profile
}
