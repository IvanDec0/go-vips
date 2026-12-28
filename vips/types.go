package vips

import "github.com/IvanDec0/go-vips/internal/core"

// Domain types live in an internal package so the public facade and the
// execution engine share one definition without import cycles. Aliases keep
// the exported API compact and fully documented at the package level.

// Format identifies an image container format.
type Format = core.Format

const (
	FormatUnknown Format = core.FormatUnknown
	FormatJPEG    Format = core.FormatJPEG
	FormatPNG     Format = core.FormatPNG
	FormatWebP    Format = core.FormatWebP
	FormatTIFF    Format = core.FormatTIFF
	FormatGIF     Format = core.FormatGIF
	FormatPDF     Format = core.FormatPDF
	FormatSVG     Format = core.FormatSVG
	FormatHEIF    Format = core.FormatHEIF
	FormatAVIF    Format = core.FormatAVIF
	FormatJXL     Format = core.FormatJXL
	FormatQOI     Format = core.FormatQOI
	FormatBMP     Format = core.FormatBMP
	FormatMagick  Format = core.FormatMagick
	FormatPPM     Format = core.FormatPPM
	FormatJP2     Format = core.FormatJP2
)

// Angle is a rotation angle in degrees. Multiples of 45 use exact rotation.
type Angle = core.Angle

const (
	Angle0   Angle = core.Angle0
	Angle45  Angle = core.Angle45
	Angle90  Angle = core.Angle90
	Angle135 Angle = core.Angle135
	Angle180 Angle = core.Angle180
	Angle225 Angle = core.Angle225
	Angle270 Angle = core.Angle270
	Angle315 Angle = core.Angle315
)

// Gravity selects the origin for cover crops.
type Gravity = core.Gravity

const (
	GravityCenter Gravity = core.GravityCenter
	GravityNorth  Gravity = core.GravityNorth
	GravityEast   Gravity = core.GravityEast
	GravitySouth  Gravity = core.GravitySouth
	GravityWest   Gravity = core.GravityWest
	GravitySmart  Gravity = core.GravitySmart
)

// Interpolator selects the resampling kernel.
type Interpolator = core.Interpolator

const (
	InterpolatorBicubic  Interpolator = core.InterpolatorBicubic
	InterpolatorBilinear Interpolator = core.InterpolatorBilinear
	InterpolatorNohalo   Interpolator = core.InterpolatorNohalo
	InterpolatorNearest  Interpolator = core.InterpolatorNearest
	InterpolatorLanczos2 Interpolator = core.InterpolatorLanczos2
	InterpolatorLanczos3 Interpolator = core.InterpolatorLanczos3
	InterpolatorLBB      Interpolator = core.InterpolatorLBB
)

// Direction selects the axis for flips.
type Direction = core.Direction

const (
	DirectionHorizontal Direction = core.DirectionHorizontal
	DirectionVertical   Direction = core.DirectionVertical
)

// Interpretation maps colour interpretations.
type Interpretation = core.Interpretation

const (
	InterpretationUnspecified Interpretation = core.InterpretationUnspecified
	InterpretationError       Interpretation = core.InterpretationError
	InterpretationMultiband   Interpretation = core.InterpretationMultiband
	InterpretationBW          Interpretation = core.InterpretationBW
	InterpretationCMYK        Interpretation = core.InterpretationCMYK
	InterpretationRGB         Interpretation = core.InterpretationRGB
	InterpretationSRGB        Interpretation = core.InterpretationSRGB
	InterpretationRGB16       Interpretation = core.InterpretationRGB16
	InterpretationGREY16      Interpretation = core.InterpretationGREY16
	InterpretationScRGB       Interpretation = core.InterpretationScRGB
	InterpretationLAB         Interpretation = core.InterpretationLAB
	InterpretationXYZ         Interpretation = core.InterpretationXYZ
	InterpretationHistogram   Interpretation = core.InterpretationHistogram
	InterpretationLCH         Interpretation = core.InterpretationLCH
	InterpretationHSV         Interpretation = core.InterpretationHSV
	InterpretationOKLAB       Interpretation = core.InterpretationOKLAB
	InterpretationOKLCH       Interpretation = core.InterpretationOKLCH
)

// Extend controls how pixels outside the original bounds are generated.
type Extend = core.Extend

const (
	ExtendBlack      Extend = core.ExtendBlack
	ExtendCopy       Extend = core.ExtendCopy
	ExtendRepeat     Extend = core.ExtendRepeat
	ExtendMirror     Extend = core.ExtendMirror
	ExtendWhite      Extend = core.ExtendWhite
	ExtendBackground Extend = core.ExtendBackground
	ExtendLast       Extend = core.ExtendLast
)

// AccessMode selects the loader access pattern (compatibility setting).
type AccessMode = core.AccessMode

const (
	AccessDefault    AccessMode = core.AccessDefault
	AccessRandom     AccessMode = core.AccessRandom
	AccessSequential AccessMode = core.AccessSequential
)

// FailOn selects how strictly truncated or corrupt input is reported.
type FailOn = core.FailOn

const (
	FailOnDefault   FailOn = core.FailOnDefault
	FailOnNone      FailOn = core.FailOnNone
	FailOnTruncated FailOn = core.FailOnTruncated
	FailOnError     FailOn = core.FailOnError
	FailOnWarning   FailOn = core.FailOnWarning
)

// Color is an 8-bit RGB colour; alpha is managed by the image itself.
type Color = core.Color

var (
	ColorBlack = core.ColorBlack
	ColorWhite = core.ColorWhite
)

// GaussianBlur controls Gaussian blurring.
type GaussianBlur = core.GaussianBlur

// Sharpen controls sharpening.
type Sharpen = core.Sharpen

// Align selects horizontal text alignment.
type Align = core.Align

const (
	AlignLow    Align = core.AlignLow
	AlignCentre Align = core.AlignCentre
	AlignHigh   Align = core.AlignHigh
)

// TextWrap controls how text lines wrap when a width is set.
type TextWrap = core.TextWrap

const (
	TextWrapWord     TextWrap = core.TextWrapWord
	TextWrapChar     TextWrap = core.TextWrapChar
	TextWrapWordChar TextWrap = core.TextWrapWordChar
	TextWrapNone     TextWrap = core.TextWrapNone
)

// BlendMode selects a Porter-Duff/compositing blend mode.
type BlendMode = core.BlendMode

const (
	BlendOver        BlendMode = core.BlendOver
	BlendClear       BlendMode = core.BlendClear
	BlendSource      BlendMode = core.BlendSource
	BlendIn          BlendMode = core.BlendIn
	BlendOut         BlendMode = core.BlendOut
	BlendAtop        BlendMode = core.BlendAtop
	BlendDest        BlendMode = core.BlendDest
	BlendDestOver    BlendMode = core.BlendDestOver
	BlendDestIn      BlendMode = core.BlendDestIn
	BlendDestOut     BlendMode = core.BlendDestOut
	BlendDestAtop    BlendMode = core.BlendDestAtop
	BlendXor         BlendMode = core.BlendXor
	BlendAdd         BlendMode = core.BlendAdd
	BlendSaturate    BlendMode = core.BlendSaturate
	BlendMultiply    BlendMode = core.BlendMultiply
	BlendScreen      BlendMode = core.BlendScreen
	BlendOverlay     BlendMode = core.BlendOverlay
	BlendDarken      BlendMode = core.BlendDarken
	BlendLighten     BlendMode = core.BlendLighten
	BlendColourDodge BlendMode = core.BlendColourDodge
	BlendColourBurn  BlendMode = core.BlendColourBurn
	BlendHardLight   BlendMode = core.BlendHardLight
	BlendSoftLight   BlendMode = core.BlendSoftLight
	BlendDifference  BlendMode = core.BlendDifference
	BlendExclusion   BlendMode = core.BlendExclusion
	BlendHue         BlendMode = core.BlendHue
	BlendSaturation  BlendMode = core.BlendSaturation
	BlendColour      BlendMode = core.BlendColour
	BlendLuminosity  BlendMode = core.BlendLuminosity
)

// CompositeOptions controls how an overlay image is composited over a base.
// Opacity is the overlay alpha multiplier; zero selects 1.0 (opaque).
type CompositeOptions = core.CompositeOptions

// TextOptions controls text image generation. Font is a Pango font
// description such as "sans 24"; an empty Font uses "sans 16". DPI zero uses
// 72. Color defaults to black when zero.
type TextOptions = core.TextOptions

// JoinOptions controls joining two images side by side or stacked.
type JoinOptions = core.JoinOptions

// Modulate adjusts brightness, saturation and hue in the LCh colour space.
type Modulate = core.Modulate

// Options controls decoding-independent transformations and encoding. Fields
// are grouped by concern; zero values select the documented defaults (quality
// 75, compression 6, sRGB output, input format retained). Use the With*
// methods for fluent construction or build the struct directly.
type Options struct {
	// Target geometry.
	Width      int
	Height     int
	AreaWidth  int
	AreaHeight int
	Top        int
	Left       int
	Zoom       int

	// Geometry strategy.
	Crop          bool
	SmartCrop     bool // Deprecated: use Gravity: GravitySmart.
	Enlarge       bool
	Embed         bool
	Flip          bool
	Flop          bool
	Force         bool
	Trim          bool
	Rotate        Angle
	RotateDegrees float64
	Extend        Extend
	Background    *Color
	Gravity       Gravity
	Interpolator  Interpolator

	// Orientation and colour pipeline.
	NoAutoRotate   bool
	NoProfile      bool
	StripMetadata  bool
	Interpretation Interpretation
	InputICC       string
	OutputICC      string

	// Effects.
	GaussianBlur GaussianBlur
	Sharpen      Sharpen
	Threshold    float64
	Gamma        float64
	Brightness   float64
	Contrast     float64
	Invert       bool
	Normalize    bool
	Equalize     bool
	Median       int
	Modulate     *Modulate

	// Encoding.
	Type        Format
	Quality     int
	Compression int
	// Speed selects encoder speed/effort where the format supports it:
	// higher is faster. PNG maps effort = clamp(10-Speed, 1, 10) and AVIF
	// maps effort = clamp(9-Speed, 0, 9) to preserve the legacy 0-8 range.
	// WebP and JXL use their own effort defaults when Speed is 0 and map
	// positive values as documented in the package README.
	Speed     int
	Interlace bool
	Lossless  bool
	Palette   bool
}

// Size is a pixel dimension pair.
type Size = core.Size

// ImageMetadata is the header metadata of an image.
type ImageMetadata = core.ImageMetadata

// EXIF contains the common EXIF fields parsed from the image.
type EXIF = core.EXIF

// MetadataReport is a structured header-only metadata report produced by
// ProbeMetadata and EditMetadata. Width and Height are derived from container
// headers and are zero when dimensions cannot be derived without decoding
// pixels. Warnings lists non-fatal observations, including EXIF descriptive
// values that differ from matching XMP fields; EXIF is never modified.
type MetadataReport = core.MetadataReport

// GPS holds decimal GPS coordinates parsed from EXIF. Present is true when GPS
// tags were present, including zero coordinates. Latitude and Longitude are
// signed decimal degrees (south/west are negative); Altitude is in metres.
type GPS = core.GPS

// IPTC holds common IPTC-IIM metadata fields.
type IPTC = core.IPTC

// XMP holds an embedded XMP packet (raw XML, bounded by the probe) and the
// descriptive fields parsed from its dc and xmp properties: Creator, Copyright,
// Title, Description, Keywords, DateCreated (xmp:CreateDate) and DateModified
// (xmp:ModifyDate). Parsed fields are empty when absent or when the packet
// cannot be parsed.
type XMP = core.XMP

// MetadataEdit describes bounded descriptive metadata edits for EditMetadata.
// Every field is optional: a nil pointer leaves the current value unchanged,
// while a non-nil pointer sets it. A pointer to an empty string clears the
// field; Keywords is a pointer to the complete replacement list, so a pointer
// to an empty slice clears all keywords.
//
// Creator maps to XMP dc:creator and (in JPEG) IPTC Byline 2:80; Copyright to
// dc:rights and IPTC Copyright Notice 2:116; Title to dc:title and IPTC Object
// Name 2:05; Description to dc:description and IPTC Caption/Abstract 2:120;
// Keywords to dc:subject and repeated IPTC Keywords 2:25; DateCreated to
// xmp:CreateDate and IPTC Date Created 2:55 (CCYYMMDD); DateModified to
// xmp:ModifyDate. Date values must be ISO 8601 dates or date-times such as
// 2026-12-28 or 2026-12-28T10:00:00Z. EXIF, GPS, ICC and other metadata are
// preserved untouched.
type MetadataEdit = core.MetadataEdit

// ICC describes an embedded ICC profile (presence, size and description).
type ICC = core.ICC

// TextEntry is a PNG text chunk (tEXt, zTXt or iTXt) other than XMP.
type TextEntry = core.TextEntry

// MetadataKind identifies a class of embedded container metadata. Values are
// bit flags and can be combined in ScrubReport.RemovedKinds.
type MetadataKind = core.MetadataKind

const (
	// MetadataEXIF is an EXIF block, including its GPS IFD and thumbnail.
	MetadataEXIF MetadataKind = core.MetadataEXIF
	// MetadataGPS is GPS data inside an EXIF block.
	MetadataGPS MetadataKind = core.MetadataGPS
	// MetadataXMP is an embedded XMP packet.
	MetadataXMP MetadataKind = core.MetadataXMP
	// MetadataIPTC is an IPTC-IIM block in a JPEG APP13 Photoshop block.
	MetadataIPTC MetadataKind = core.MetadataIPTC
	// MetadataComments is a JPEG COM comment or PNG text chunk other than XMP.
	MetadataComments MetadataKind = core.MetadataComments
	// MetadataICC is an embedded ICC colour profile.
	MetadataICC MetadataKind = core.MetadataICC
	// MetadataOrientation is the EXIF Orientation tag.
	MetadataOrientation MetadataKind = core.MetadataOrientation
)

// ScrubOptions controls which metadata ScrubMetadata removes and preserves.
//
// The zero value removes identifying metadata while keeping colour and
// orientation data: EXIF blocks (including GPS and thumbnails), XMP packets,
// IPTC-IIM blocks and comments/text are removed; embedded ICC colour profiles
// are preserved; and the EXIF Orientation tag is preserved. When EXIF is
// removed and the source orientation is non-default (2-8), a minimal EXIF block
// containing only Orientation is written so viewers still rotate correctly.
//
// Fields:
//   - KeepEXIF: keep EXIF blocks (including GPS and thumbnails) instead of
//     removing them; orientation still follows DropOrientation.
//   - KeepXMP: keep embedded XMP packets.
//   - KeepIPTC: keep IPTC-IIM blocks (the whole JPEG APP13 Photoshop block).
//   - KeepComments: keep JPEG COM comments and PNG tEXt/zTXt/iTXt chunks other
//     than XMP.
//   - StripICC: also remove embedded ICC colour profiles (kept by default).
//   - DropOrientation: remove the EXIF Orientation tag; when EXIF is kept the
//     tag is removed from IFD0, and when EXIF is removed no minimal orientation
//     block is written.
type ScrubOptions = core.ScrubOptions

// ScrubReport describes the container-level metadata changes made by
// ScrubMetadata. Format is the detected container format; RemovedKinds is a
// bitmask of MetadataKind values removed; RemovedBlocks counts metadata
// segments/chunks removed or rewritten; RemovedBytes is len(input)-len(output);
// and Before/After are header-only metadata probes of the input and output.
type ScrubReport = core.ScrubReport

// CompareOptions controls thresholding, alpha compositing and diff image
// generation for Image.Compare and Compare. The zero value compares RGB
// channels after compositing alpha over white, counts any differing channel as
// a changed pixel (Threshold 0) and does not allocate a diff image.
//
// Fields:
//   - Threshold: largest per-channel absolute difference (0-255) still treated
//     as equal. A pixel is changed when any compared RGB channel differs by more
//     than Threshold. Values outside 0-255 return ErrInvalidOption.
//   - ComputeDiff: build an RGBA diff image in CompareResult.Diff. When false,
//     Diff is nil.
//   - AlphaBackground: colour transparent pixels are composited over before
//     comparison. Nil defaults to white (255, 255, 255).
//   - DiffColor: RGB colour of changed pixels in the diff image. Nil defaults
//     to red (255, 0, 0); changed pixels are always opaque.
//   - DiffBackground: RGB colour of unchanged pixels in the diff image. Nil
//     leaves unchanged pixels fully transparent (0, 0, 0, 0).
type CompareOptions = core.CompareOptions

// MemoryInfo reports memory usage statistics.
type MemoryInfo = core.MemoryInfo

// Config controls process-global engine tuning.
type Config = core.Config

// LoadOptions tunes how a buffer/file is loaded. Use the With* helpers.
type LoadOptions = core.LoadOptions

// LoadOption customises loading.
type LoadOption = core.LoadOption
