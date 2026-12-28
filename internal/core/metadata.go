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
type XMP struct {
	Present   bool
	XML       string
	Truncated bool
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
