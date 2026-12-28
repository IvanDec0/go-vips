package core

// MetadataReport is a structured, header-only metadata report for an encoded
// image. Width and Height are derived from container headers and are zero when
// the format does not expose dimensions in the inspected headers. All byte
// sizes are bounded by the probe implementation.
type MetadataReport struct {
	Format      Format
	Width       int
	Height      int
	EXIF        EXIF
	Orientation int
	GPS         GPS
	IPTC        IPTC
	XMP         XMP
	ICC         ICC
	Comments    []string
	Text        []TextEntry
	Thumbnail   bool
	// VP8XFlags holds the raw WebP VP8X feature flags byte (zero for other
	// formats). The bits are: 0x20 ICC, 0x10 alpha, 0x08 EXIF, 0x04 XMP,
	// 0x02 animation.
	VP8XFlags uint8
	// Warnings holds non-fatal observations, such as EXIF descriptive values
	// that differ from matching XMP fields while EXIF is preserved untouched.
	// Both ProbeMetadata and EditMetadata populate it consistently.
	Warnings []string
}

// GPS holds decimal GPS coordinates parsed from an EXIF GPS IFD. Present is
// true when any GPS coordinate or altitude tag was present, including zero
// coordinates. Latitude and Longitude are signed decimal degrees: south
// latitude and west longitude are negative. Altitude is in metres and is
// negative when AltitudeRef is "1" (below sea level).
type GPS struct {
	Present      bool
	Latitude     float64
	LatitudeRef  string
	Longitude    float64
	LongitudeRef string
	Altitude     float64
	AltitudeRef  string
}

// IPTC holds common IPTC-IIM datasets. Present reports whether IPTC-IIM data
// was found, even when none of the selected fields were populated.
type IPTC struct {
	Present     bool
	Keywords    []string
	Byline      string
	Caption     string
	Copyright   string
	Title       string
	DateCreated string
	City        string
	Country     string
	Headline    string
	Credit      string
	Source      string
}

// XMP describes an embedded XMP packet. XML is the raw packet, capped to the
// probe metadata limit; Truncated reports that the packet exceeded the limit.
// Creator, Copyright, Title, Description, Keywords, DateCreated and
// DateModified are parsed from the packet's dc and xmp descriptive properties
// and are empty when absent or when the XML cannot be parsed.
type XMP struct {
	Present      bool
	XML          string
	Truncated    bool
	Creator      string
	Copyright    string
	Title        string
	Description  string
	Keywords     []string
	DateCreated  string
	DateModified string
}

// ICC describes an embedded ICC profile. Size is the profile size in bytes
// (from the ICC header when available, otherwise the collected payload size).
type ICC struct {
	Present     bool
	Size        int
	Description string
	Truncated   bool
}

// TextEntry is a PNG text chunk (tEXt, zTXt or iTXt) other than XMP.
type TextEntry struct {
	Keyword   string
	Language  string
	Text      string
	Truncated bool
}

// MetadataEdit describes bounded descriptive metadata edits for EditMetadata.
// Every field is optional: a nil pointer leaves the current value unchanged,
// while a non-nil pointer sets the value. A pointer to an empty string clears
// that field; Keywords points to the complete replacement list, so a pointer
// to an empty slice clears all keywords.
//
// Creator maps to XMP dc:creator and, for JPEG, IPTC Byline (2:80); Copyright
// to dc:rights and IPTC Copyright Notice (2:116); Title to dc:title and IPTC
// Object Name (2:05); Description to dc:description and IPTC Caption/Abstract
// (2:120); Keywords to dc:subject and repeated IPTC Keywords (2:25);
// DateCreated to xmp:CreateDate and IPTC Date Created (2:55, as CCYYMMDD) and
// DateModified to xmp:ModifyDate. Date values must be ISO 8601 dates or
// date-times (for example 2026-12-28 or 2026-12-28T10:00:00Z). XMP is written
// for JPEG, PNG and WebP; IPTC-IIM is written only in JPEG APP13. EXIF, GPS,
// ICC and other metadata are preserved untouched.
type MetadataEdit struct {
	Creator      *string
	Copyright    *string
	Title        *string
	Description  *string
	Keywords     *[]string
	DateCreated  *string
	DateModified *string
}

// MetadataKind identifies a class of embedded container metadata. Values are
// bit flags and can be combined.
type MetadataKind uint8

const (
	// MetadataEXIF is an EXIF block, including its GPS IFD and thumbnail.
	MetadataEXIF MetadataKind = 1 << iota
	// MetadataGPS is GPS data inside an EXIF block. It is reported when a
	// removed EXIF block carried GPS metadata.
	MetadataGPS
	// MetadataXMP is an embedded XMP packet.
	MetadataXMP
	// MetadataIPTC is an IPTC-IIM block (in a JPEG APP13 Photoshop resource
	// block).
	MetadataIPTC
	// MetadataComments is a JPEG COM comment or a PNG tEXt/zTXt/iTXt text
	// chunk other than XMP.
	MetadataComments
	// MetadataICC is an embedded ICC colour profile.
	MetadataICC
	// MetadataOrientation is the EXIF Orientation tag.
	MetadataOrientation
)

// ScrubOptions controls which metadata ScrubMetadata removes and which blocks
// it preserves.
//
// The zero value removes identifying metadata while keeping colour and
// orientation data:
//   - EXIF blocks (including GPS and thumbnails), XMP packets, IPTC-IIM blocks
//     and comments/text are removed.
//   - Embedded ICC colour profiles are preserved.
//   - The EXIF Orientation tag is preserved. When the rest of EXIF is removed
//     and the source orientation is a non-default value (2-8), a minimal EXIF
//     block containing only Orientation is written so viewers still rotate the
//     image correctly.
type ScrubOptions struct {
	// KeepEXIF preserves EXIF blocks (including GPS and thumbnails) instead of
	// removing them. Orientation remains governed by DropOrientation.
	KeepEXIF bool
	// KeepXMP preserves embedded XMP packets instead of removing them.
	KeepXMP bool
	// KeepIPTC preserves IPTC-IIM blocks instead of removing them. In JPEG the
	// whole APP13 Photoshop resource block is kept.
	KeepIPTC bool
	// KeepComments preserves JPEG COM comments and PNG text chunks (tEXt,
	// zTXt, iTXt) other than XMP.
	KeepComments bool
	// StripICC removes embedded ICC colour profiles. ICC profiles are preserved
	// by default.
	StripICC bool
	// DropOrientation removes the EXIF Orientation tag. Orientation is
	// preserved by default; when EXIF is kept the tag is removed from IFD0 and
	// when EXIF is removed no minimal orientation block is written.
	DropOrientation bool
}

// ScrubReport describes the container-level metadata changes made by
// ScrubMetadata.
type ScrubReport struct {
	Format Format
	// RemovedKinds is a bitmask of MetadataKind values removed from the input
	// container.
	RemovedKinds MetadataKind
	// RemovedBlocks counts metadata segments/chunks removed or rewritten
	// (including an EXIF block replaced by a minimal orientation-only block).
	RemovedBlocks int
	// RemovedBytes is the number of encoded bytes removed from the container
	// (len(input) - len(output)).
	RemovedBytes int
	// Before and After are header-only metadata probes of the input and output
	// containers.
	Before *MetadataReport
	After  *MetadataReport
}
