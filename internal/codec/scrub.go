package codec

import (
	"github.com/IvanDec0/go-vips/internal/core"
)

func scrubError(message string) error {
	return core.NewError("scrub metadata", message, nil)
}

func hasStringPrefix(data []byte, prefix string) bool {
	return len(data) >= len(prefix) && string(data[:len(prefix)]) == prefix
}

// ScrubMetadata removes embedded metadata from a JPEG, PNG or WebP container
// without decoding or re-encoding pixel data. The compressed image payload is
// copied byte-for-byte and the returned report describes removed metadata and
// before/after header-only presence. Unsupported formats return
// ErrUnsupportedOperation.
func ScrubMetadata(data []byte, opts core.ScrubOptions) ([]byte, *core.ScrubReport, error) {
	if len(data) == 0 {
		return nil, nil, core.NewError("scrub metadata", "", core.ErrEmptyInput)
	}
	format := core.DetectFormat(data)
	if format == core.FormatUnknown {
		return nil, nil, core.NewError("scrub metadata", "", core.ErrUnsupportedFormat)
	}
	switch format {
	case core.FormatJPEG, core.FormatPNG, core.FormatWebP:
	default:
		return nil, nil, core.NewError("scrub metadata", "format "+format.String()+" metadata scrub is not supported", core.ErrUnsupportedOperation)
	}
	before, err := probeScrubFormat(format, data)
	if err != nil {
		return nil, nil, core.NewError("scrub metadata", "cannot parse input headers", err)
	}
	var (
		out     []byte
		removed core.MetadataKind
		blocks  int
	)
	switch format {
	case core.FormatJPEG:
		out, removed, blocks, err = scrubJPEG(data, opts, before)
	case core.FormatPNG:
		out, removed, blocks, err = scrubPNG(data, opts, before)
	case core.FormatWebP:
		out, removed, blocks, err = scrubWebP(data, opts, before)
	}
	if err != nil {
		return nil, nil, err
	}
	after, err := probeScrubFormat(format, out)
	if err != nil {
		return nil, nil, core.NewError("scrub metadata", "scrubbed output failed validation", err)
	}
	report := &core.ScrubReport{
		Format:        format,
		RemovedKinds:  removed,
		RemovedBlocks: blocks,
		RemovedBytes:  len(data) - len(out),
		Before:        before,
		After:         after,
	}
	return out, report, nil
}

func probeScrubFormat(format core.Format, data []byte) (*core.MetadataReport, error) {
	switch format {
	case core.FormatJPEG:
		return probeJPEG(data)
	case core.FormatPNG:
		return probePNG(data)
	case core.FormatWebP:
		return probeWebP(data)
	default:
		return nil, scrubError("format " + format.String() + " metadata probe is not supported")
	}
}
