# go-vips

[![Go Reference](https://pkg.go.dev/badge/github.com/IvanDec0/go-vips/vips.svg)](https://pkg.go.dev/github.com/IvanDec0/go-vips/vips)
[![CI](https://github.com/IvanDec0/go-vips/actions/workflows/ci.yml/badge.svg)](https://github.com/IvanDec0/go-vips/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8)

A pure-Go image processing library inspired by libvips. No CGo, no libvips
installation, no C compiler and no external Go module dependencies.

It exposes a typed, layered API for loading images from buffers, files,
readers and Go `image.Image` values; reading EXIF and metadata; running
resize, orientation, crop, effect, colour, compositing, text and join
pipelines; and encoding JPEG, PNG, WebP, GIF, BMP, PPM/PGM/PBM/PAM, QOI and
baseline TIFF images. SVG documents are rendered to raster images on load.

## Install

```sh
go get github.com/IvanDec0/go-vips/vips
```

```go
import "github.com/IvanDec0/go-vips/vips"
```

Requires Go 1.22 or newer. The module uses only the Go standard library.

## Quick start

```go
package main

import (
	"log"
	"os"

	"github.com/IvanDec0/go-vips/vips"
)

func main() {
	input, err := os.ReadFile("input.jpg")
	if err != nil {
		log.Fatal(err)
	}
	out, err := vips.Transform(input, vips.Options{
		Width:         1280,
		Type:          vips.FormatPNG,
		StripMetadata: true,
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("output.png", out, 0o644); err != nil {
		log.Fatal(err)
	}
}
```

`Transform` is the one-shot decode → orient → geometry → effects → encode
pipeline. For repeated outputs from one source, keep a handle:

```go
img, err := vips.OpenBuffer(input)
if err != nil {
	return err
}
defer img.Close()

small, err := img.Encode(vips.Options{Width: 480, Type: vips.FormatJPEG})
```

## Features

| Area | Highlights |
| --- | --- |
| **Loading** | Buffers (`OpenBuffer`), files (`OpenFile`), readers (`OpenReader`), Go images (`OpenGoImage`), SVG (`FormatSVG`), and one-shot `Transform`, `TransformFile`, `TransformReader`, `Convert`, `ConvertFile`, `AutoOrient`, `Extract`, `Thumbnail`, `ThumbnailFile`, `ThumbnailReader`, `Resize`. Per-call `LoadOption`s: `WithAccess`, `WithFailOn`, `WithShrinkOnLoad`, `WithPage`, `WithLoaderOptions` (`shrink`, `page`, `scale`, `dpi`). |
| **Metadata** | `ProbeMetadata`, `ProbeMetadataFile` (header-only, never decodes pixels; JPEG/PNG/WebP/TIFF/GIF), `MetadataReport` with EXIF, decimal GPS, IPTC-IIM, XMP (raw packet plus parsed Creator/Copyright/Title/Description/Keywords/DateCreated/DateModified), ICC presence/size/description, comments, PNG text chunks and thumbnail presence; `ScrubMetadata`, `ScrubMetadataFile` (lossless container-level metadata removal for JPEG/PNG/WebP with `ScrubOptions`, `ScrubReport` and `MetadataKind`, preserving ICC and orientation by default); `EditMetadata`, `EditMetadataFile` (lossless descriptive metadata editing for JPEG/PNG/WebP via canonical XMP and JPEG IPTC-IIM with `MetadataEdit` and `MetadataReport.Warnings`, preserving EXIF/GPS/ICC/pixels); `ReadMetadata`, `ReadMetadataFile`, `ReadMetadataReader`, `ReadSize`, `ReadSizeFile`, `ReadSizeReader`, `Image.Metadata`, EXIF parsing for JPEG/PNG/TIFF, `Image.Pages`, `Image.PageHeight`, `Image.Bands`, `Image.DensityX/Y`, `Image.HasAlpha`, `Image.HasProfile`, `Image.Orientation`, `Image.Interpretation`, `Image.ColourspaceSupported`, `Image.Loader`, `Image.Format`. Arbitrary fields: `Image.Fields`, `HasField`, `StringField`, `IntField`, `DoubleField`, `SetStringField`, `SetIntField`, `SetDoubleField`, `RemoveField`. |
| **Geometry** | Width/height (single axis or forced box), aspect-aware contain/cover, crop with gravity (`Center`/`North`/`East`/`South`/`West`/`Smart`), embed with extend modes and background colour, manual and automatic EXIF orientation (mirrored orientations 2–8), flips/flops, trim, zoom, arbitrary rotation, smart crop, extract area, thumbnail pipelines. Handle helpers: `Image.Resize`, `Image.Rotate`, `Image.RotateDegrees`, `Image.Flip`, `Image.SmartCrop`, `Image.ExtractArea`, `Image.Thumbnail`, `Image.AutoOrient`, `Image.Transform`. |
| **Effects & colour** | Gaussian blur, unsharp-mask sharpen, gamma, brightness, contrast, invert, histogram normalization, histogram equalisation, median filter, LCh modulation (`Brightness`/`Saturation`/`Hue`), grayscale/sRGB interpretation conversion and alpha flattening. |
| **Comparison** | `Image.Compare` and the `Compare` bytes helper return a `CompareResult` with `MAE`, `RMSE`, `PSNR`, single-scale luma `SSIM`, `DiffPixels`, `DiffRatio`, differing-pixel `DiffBounds` (`image.Rectangle`) and an optional RGBA `Diff` image. `CompareOptions`: `Threshold` (per-channel tolerance 0–255), `ComputeDiff`, `AlphaBackground`, `DiffColor`, `DiffBackground`. Same-sized images are compared in canonical RGB (gray expanded, alpha composited over a configurable background); dimension mismatches return `ErrCompareSizeMismatch`. |
| **Compositing & text** | `Image.Composite` and `Image.CompositeGravity` with all Porter-Duff and blend modes, opacity and automatic alpha handling; `TextImage` and `Image.DrawText` with a built-in 5x7 uppercase bitmap font, scaling, wrapping, alignment and colour; `Image.Join`/`JoinOptions` with direction, shim, alignment, expansion, background and band normalization. |
| **Encoding** | JPEG, PNG, WebP (lossless VP8L), GIF, BMP, PPM/PGM/PBM/PAM, QOI and baseline TIFF. SVG is load-only and rendered by the built-in pure-Go SVG rasterizer. Encode to bytes (`Encode`/`Process`), `io.Writer` (`EncodeTo`) or file (`SaveFile`). |
| **Go interop** | `OpenGoImage`, `EncodeGoImage`, `Decode` and `Image.ToGoImage`. |
| **Pipeline builder** | Fluent `Pipeline` with delayed errors: `NewPipeline`, `NewPipelineFromFile`, `NewPipelineFromReader`, `NewPipelineFromGoImage`, `NewPipelineFromImage`; chain `Resize`, `Crop`, `SmartCrop`, `Rotate`, `RotateDegrees`, `Flip`, `Blur`, `Sharpen`, `Modulate`, `Equalize`, `Median`, `Composite`, `CompositeGravity`, `Join`, `DrawText`, `Transform`; finish with `Encode`, `EncodeTo`, `SaveFile`, `ToGoImage`, `Clone` and `Close`. |
| **Options** | `Options` is a value type with fluent `With*` helpers (`WithWidth`, `WithSize`, `WithCrop`, `WithGravity`, `WithBackground`, `WithRotate`, `WithModulate`, `WithEqualize`, `WithMedian`, `WithType`, `WithQuality`, `WithCompression`, `WithSpeed`, `WithLossless`, and more) in addition to struct literals. |
| **Probing & config** | `FormatCapabilities`, `IsLoadSupported`, `IsSaveSupported`, `TrySaveSupport`, `SupportedFormats`, `IsOperationSupported`; `Configure`, `Configuration`, `DefaultConfig`, `SetMaxDimension`, `EffectiveConcurrency`, `MemoryStats`, `Version`, `MajorVersion`, `MinorVersion`, `MicroVersion`. |
| **Formats & errors** | `DetectFormat`, `DetectFormatName`, `FormatFromExtension`, `FormatFromLoaderName`, `ParseFormat`, `IsSVG`, `AllFormats`; format metadata (`String`, `Extension`, `MIME`). Typed `*Error` with `Op`/`Message`/`Cause` and sentinel errors compatible with `errors.Is`/`errors.As`: `ErrClosed`, `ErrEmptyInput`, `ErrUnsupportedFormat`, `ErrUnsupportedLoad`, `ErrUnsupportedSave`, `ErrUnsupportedOperation`, `ErrInvalidOption`, `ErrDimensionTooLarge`, `ErrCGORequired`, `ErrCompareSizeMismatch`, `ErrMetadataTooLarge`. |

## Recipes

### Handle API and multiple outputs

```go
img, err := vips.OpenFile("photo.jpg", vips.WithAccess(vips.AccessRandom))
if err != nil {
	return err
}
defer img.Close()

meta, _ := img.Metadata()
_ = meta.Size

small, err := img.Encode(vips.Options{Width: 480, Type: vips.FormatJPEG, Quality: 82})
cropped, err := img.ExtractArea(10, 20, 300, 200)
defer cropped.Close()
out, err := cropped.Encode(vips.Options{Type: vips.FormatPNG})
```

`OpenBuffer` decodes into a Go-owned pixel buffer, so the input slice may be
reused or modified immediately. `Image.Encode` is also available as
`Image.Process` for callers migrating from bimg.

### Fluent pipeline

```go
pipeline := vips.NewPipeline(input, vips.WithAccess(vips.AccessSequential))
defer pipeline.Close()

out, err := pipeline.
	Resize(640, 0).
	Blur(1.5).
	Modulate(1.1, 0.9, 15).
	DrawText("go-vips", 20, 20, vips.TextOptions{
		Font:  "sans Bold 24",
		Color: vips.ColorWhite,
	}).
	Encode(vips.Options{Type: vips.FormatJPEG, Quality: 80})
if err != nil {
	return err // also available as pipeline.Err()
}
```

The pipeline keeps the first error and skips later operations. It owns its
current image; `Close` releases it. `Clone` returns an independent pipeline
sharing the current pixels.

### Fluent options

```go
opts := vips.Options{}.
	WithWidth(1280).
	WithCrop(true).
	WithGravity(vips.GravitySmart).
	WithType(vips.FormatPNG).
	WithQuality(82).
	WithStripMetadata(true)
out, err := vips.Transform(input, opts)
```

`Options` remains a struct value, so struct literals and fluent helpers can be
mixed freely.

### Go image.Image interop

```go
source, _, _ := image.Decode(reader) // any image.Image

img, err := vips.OpenGoImage(source)
if err != nil {
	return err
}
defer img.Close()

out, err := img.Encode(vips.Options{Type: vips.FormatJPEG, Quality: 85})
```

```go
decoded, err := vips.Decode(input, vips.Options{Width: 320})
encoded, err := vips.EncodeGoImage(source, vips.Options{Type: vips.FormatPNG})
```

### Reader and writer I/O

```go
img, err := vips.OpenReader(reader)
if err != nil {
	return err
}
defer img.Close()
if err := img.EncodeTo(writer, vips.Options{Type: vips.FormatPNG}); err != nil {
	return err
}
if err := img.SaveFile("output.png", vips.Options{Type: vips.FormatPNG}); err != nil {
	return err
}
out, err := vips.TransformReader(reader, vips.Options{Width: 320, Type: vips.FormatJPEG})
```

`TransformFile`, `ConvertFile`, `ThumbnailFile`, `ReadMetadataReader` and
`ReadSizeReader` cover the same paths for files and readers.

### Metadata and EXIF

```go
meta, err := vips.ReadMetadata(input)
fmt.Println(meta.Format, meta.Size.Width, meta.Size.Height, meta.Alpha)
fmt.Println(meta.Orientation, meta.EXIF.Make, meta.EXIF.Model)

img, err := vips.OpenBuffer(input)
defer img.Close()
fields, _ := img.Fields()
_ = fields
value, ok := img.StringField("exif-ifd0-Make")
_ = value
_ = ok
if err := img.SetStringField("x-processor", "go-vips"); err != nil {
	return err
}
```

`Orientation` is `0` when the input has no EXIF orientation tag (or when
metadata has been stripped). Auto-orientation physically rotates/flips the
pixels and clears the stale orientation fields, so the output is never rotated
twice by viewers. EXIF is parsed from JPEG APP1, PNG `eXIf` chunks and TIFF
tags; the pure-Go encoders do not write EXIF back.

For a privacy inspector or scrubber that must not decode pixels, use the
header-only probe:

```go
report, err := vips.ProbeMetadata(input) // or vips.ProbeMetadataFile(path)
if err != nil {
	return err
}
fmt.Println(report.Format, report.Width, report.Height)
fmt.Println(report.GPS.Latitude, report.GPS.Longitude) // decimal degrees (S/W negative)
fmt.Println(report.EXIF.Make, report.IPTC.Caption, report.XMP.Present, report.ICC.Size)
```

`ProbeMetadata` only walks container headers, segments, chunks and IFDs; it
never decodes pixel payloads, so files with truncated pixel data after valid
headers still report their metadata. It supports JPEG (SOF dimensions, EXIF
including GPS decimals and IFD1 thumbnail presence, XMP, IPTC-IIM in APP13,
multi-segment ICC in APP2, COM comments), PNG (IHDR dimensions, `eXIf`, XMP and
other `tEXt`/`zTXt`/`iTXt` chunks, `iCCP`), WebP RIFF containers (VP8X/VP8/VP8L
dimensions, VP8X flags, EXIF, XMP, ICCP, including lossy VP8 files), baseline
TIFF (IFD0/ExifIFD/GPS, tags 700/33723/34675) and GIF (screen dimensions,
comment extensions and XMP application extensions). `ProbeMetadata` returns a
typed error for empty input, undetected formats, detected formats without a
header probe, or invalid/truncated essential headers; trailing truncation after
valid headers returns a bounded partial report. Metadata blocks, IFD entries,
chunk counts and compressed text are capped (for example XMP 1 MiB, PNG text
256 KiB, ICC 4 MiB, comments 64 KiB) and oversized data is truncated and
flagged rather than allocated without bound.

### Lossless metadata scrub

```go
out, report, err := vips.ScrubMetadata(input, vips.ScrubOptions{
	StripICC: true, // also drop the embedded ICC colour profile
})
if err != nil {
	return err
}
fmt.Println(report.RemovedKinds, report.RemovedBlocks, report.RemovedBytes)
fmt.Println(report.Before.GPS.Present, report.After.GPS.Present)
```

`ScrubMetadata` (and `ScrubMetadataFile`, which reads a file without modifying
it) removes metadata at the container level for JPEG, PNG and WebP without
decoding or re-encoding pixels. Compressed image payloads stay byte-identical:
JPEG scan data from SOS onward, PNG `IDAT` chunks and WebP image chunks
(`VP8 `, `VP8L`, `ALPH`, `ANIM`/`ANMF`). PNG CRCs are recomputed only for
rewritten or inserted chunks, and WebP RIFF size and VP8X metadata flags are
updated.

The zero-value `ScrubOptions` removes identifying metadata and preserves colour
profiles and orientation:

- Removed by default: JPEG APP1 EXIF/GPS, APP1 XMP (including extended XMP),
  APP13 Photoshop/IPTC blocks (the whole APP13 Photoshop block is removed) and
  COM comments; PNG `eXIf`, `tEXt`/`zTXt`/`iTXt` text chunks (XMP is the
  `XML:com.adobe.xmp` keyword) and WebP `EXIF`/`XMP ` chunks.
- Preserved by default: embedded ICC profiles (`StripICC: true` removes them,
  including all JPEG APP2 ICC chunks) and EXIF orientation. When EXIF is removed
  and the source orientation is non-default (2-8), a minimal EXIF block
  containing only Orientation is written so viewers still rotate the image;
  `DropOrientation: true` removes it instead.
- `KeepEXIF`, `KeepXMP`, `KeepIPTC` and `KeepComments` keep those kinds instead
  of removing them. With `KeepEXIF` and `DropOrientation`, the Orientation tag
  is removed from IFD0 while the remaining EXIF fields stay. `KeepComments`
  covers JPEG COM comments and PNG text chunks; PNG XMP stays governed by
  `KeepXMP`.
- Unrelated JPEG segments (JFIF APP0, unknown APPn, SOF/DQT/DHT), PNG ancillary
  chunks (`pHYs`, `tIME`, ...) and WebP image chunks are preserved. A WebP
  without a VP8X chunk is copied unchanged because it cannot carry metadata.

`ScrubReport` contains `RemovedKinds` (a `MetadataKind` bitmask), removed
block/byte counts, and header-only `Before`/`After` `MetadataReport` snapshots.
Empty input returns `ErrEmptyInput`, undetected bytes return
`ErrUnsupportedFormat`, and TIFF/GIF/BMP/PPM/QOI/SVG and other formats return
`ErrUnsupportedOperation`. Malformed or truncated containers return an error
and no output; PNG requires IHDR, IDAT and IEND, JPEG requires SOF, SOS and EOI,
and WebP requires a complete RIFF container with an image chunk.

### Metadata editing

```go
title := "Sunset over the bay"
creator := "Ada Lovelace"
copyright := "© 2026 Ada"
keywords := []string{"sunset", "landscape"}
created := "2026-12-28T10:00:00Z"

out, report, err := vips.EditMetadata(input, vips.MetadataEdit{
	Title:       &title,
	Creator:     &creator,
	Copyright:   &copyright,
	Keywords:    &keywords,
	DateCreated: &created,
})
if err != nil {
	return err
}
fmt.Println(report.XMP.Title, report.XMP.Creator, report.XMP.Keywords)
fmt.Println(report.IPTC.Title, report.IPTC.Byline) // JPEG also writes IPTC-IIM
fmt.Println(report.Warnings)                      // conflicting EXIF fields left untouched
```

`EditMetadata` and `EditMetadataFile` update bounded descriptive metadata at
the container level for JPEG, PNG and WebP without decoding or re-encoding
pixels. Each `MetadataEdit` field is optional: a nil pointer leaves the current
value unchanged, a non-nil pointer sets it, and a pointer to an empty string
clears it. `Keywords` points to the complete replacement list, so a pointer to
an empty slice clears keywords. An all-nil edit is a validated no-op returning
a copy of the input; applying the same edit twice produces identical bytes and
the returned `MetadataReport` is the re-probed output (plus any `Warnings`).

| Field | XMP | IPTC-IIM (JPEG only) | EXIF (untouched) |
| --- | --- | --- | --- |
| `Creator` | `dc:creator` | Byline 2:80 | Artist 0x013B |
| `Copyright` | `dc:rights` | Copyright Notice 2:116 | Copyright 0x8298 |
| `Title` | `dc:title` | Object Name 2:05 | — |
| `Description` | `dc:description` | Caption/Abstract 2:120 | ImageDescription 0x010E |
| `Keywords` | `dc:subject` (Bag) | Keywords 2:25 (repeated) | — |
| `DateCreated` | `xmp:CreateDate` | Date Created 2:55 (`CCYYMMDD`) | DateTimeOriginal 0x9003 / DateTime 0x0132 |
| `DateModified` | `xmp:ModifyDate` | — | — |

XMP is written to the standard slot for each format: JPEG APP1
(`http://ns.adobe.com/xap/1.0/`), PNG `iTXt` keyword `XML:com.adobe.xmp`, and
WebP `XMP ` plus the VP8X XMP feature flag (a VP8X chunk is created when absent
and dimensions/alpha can be derived). The generated packet is valid RDF/XML
with XML-escaped values, a fixed sorted field order and deterministic bytes.
An XMP edit rewrites the packet with the supported descriptive fields: fields
not mentioned in `MetadataEdit` are carried over when parseable from the old
packet, unknown XMP properties are not preserved, and when no supported fields
remain the XMP block is removed. In JPEG, IPTC-IIM is merged into Photoshop
resource 0x0404 in APP13, preserving other Photoshop 8BIM resources and all
unedited IPTC datasets (edited datasets are appended canonically). Date edits
must be ISO 8601 dates or date-times; dates are stored as supplied in XMP and
converted to `CCYYMMDD` for IPTC.

Compressed image payloads stay byte-identical: JPEG scan data from SOS onward,
PNG `IDAT` chunks and WebP image chunks (`VP8 `, `VP8L`, `ALPH`, `ANIM`/`ANMF`).
Existing EXIF/GPS, ICC profiles, JPEG COM comments, PNG text chunks other than
XMP, unrelated container segments/chunks and unknown Photoshop resources are
copied byte-for-byte; EXIF is not rewritten in this API, and conflicting EXIF
descriptive values are reported in `MetadataReport.Warnings`. PNG CRCs for
rewritten chunks, JPEG APP1/APP13 lengths and WebP RIFF size/padding are
recomputed. Empty input returns `ErrEmptyInput`, undetected bytes return
`ErrUnsupportedFormat`, unsupported formats (TIFF, GIF, BMP, PPM, QOI, SVG, …)
return `ErrUnsupportedOperation`, invalid values/dates return `ErrInvalidOption`,
and values or blocks exceeding format limits (field/keyword bounds, JPEG APP1
or APP13 segment limits, PNG/WebP XMP 1 MiB cap, RIFF size) return
`ErrMetadataTooLarge`. Malformed or truncated containers fail without output.

### Image comparison and diff

```go
first, err := vips.OpenFile("before.png")
if err != nil {
	return err
}
defer first.Close()
second, err := vips.OpenFile("after.png")
if err != nil {
	return err
}
defer second.Close()

result, err := first.Compare(second, vips.CompareOptions{
	Threshold:   8,    // per-channel tolerance, 0-255
	ComputeDiff: true, // allocate result.Diff
})
if err != nil {
	return err // ErrCompareSizeMismatch when the dimensions differ
}
if result.Diff != nil {
	defer result.Diff.Close()
	_ = result.Diff.SaveFile("diff.png", vips.Options{Type: vips.FormatPNG})
}
if result.DiffPixels > 0 {
	fmt.Println(result.MAE, result.RMSE, result.PSNR, result.SSIM)
	fmt.Println(result.DiffPixels, result.DiffRatio, result.DiffBounds)
}
```

`Compare` (encoded bytes, decoded with shared load options) and
`Image.Compare` compare same-sized images without cropping or padding;
different dimensions return `ErrCompareSizeMismatch`. Comparison is performed
in 8-bit sRGB RGB: grayscale is expanded to `R=G=B` and alpha is composited
over `AlphaBackground` (white when nil) with
`round((channel*alpha + background*(255-alpha))/255)`, so visually identical
composites compare equal and alpha is not scored as a separate channel. Inputs
are not mutated and comparisons are safe for concurrent reads.

- `MAE` and `RMSE` average absolute and squared differences over all
  `width*height*3` RGB channel samples, in 0–255 units.
- `PSNR` is `10*log10(255^2/MSE)` in dB; identical images report `+Inf`.
- `SSIM` is single-scale luma SSIM over `0.299R + 0.587G + 0.114B` with an
  11×11 normalized Gaussian window (sigma 1.5, border replication) and
  `C1 = (0.01*255)^2`, `C2 = (0.03*255)^2`; identical images report 1 and values
  stay in `[-1, 1]`.
- A pixel counts in `DiffPixels` when its largest absolute RGB channel
  difference is greater than `Threshold` (0 counts any difference);
  `DiffRatio` is `DiffPixels / (width*height)` and `DiffBounds` is an
  `image.Rectangle` around those pixels (empty when none).
- `ComputeDiff` builds `result.Diff`, an RGBA image with changed pixels opaque
  in `DiffColor` (red by default) and unchanged pixels in `DiffBackground`
  (transparent by default). The caller owns and `Close`s it; without
  `ComputeDiff`, `Diff` is nil and no diff buffer is allocated.

### Compositing and text

```go
base, _ := vips.OpenBuffer(baseData)
defer base.Close()
overlay, _ := vips.OpenBuffer(overlayData)
defer overlay.Close()

composited, err := base.CompositeGravity(overlay, vips.GravitySouth, vips.CompositeOptions{
	BlendMode: vips.BlendOver,
	Opacity:   0.85,
})
if err != nil {
	return err
}
defer composited.Close()

withText, err := composited.DrawText("Sample", 16, 16, vips.TextOptions{
	Font:  "sans Bold 24",
	DPI:   144,
	Color: vips.ColorWhite,
})
```

`CompositeOptions.BlendMode` defaults to `BlendOver` (zero value). All
Porter-Duff and blend modes are exposed (`BlendMultiply`, `BlendScreen`,
`BlendOverlay`, `BlendDarken`, `BlendLighten`, `BlendDifference`, …). Missing
alpha channels are added automatically when needed; opacity is the overlay
alpha multiplier. `TextImage` returns a transparent RGBA text image when you
want to place or reuse it yourself. Text uses a built-in 5x7 uppercase bitmap
font; lowercase is folded to uppercase and the font size is read from the last
numeric token in `TextOptions.Font` (default 16).

### Joining images

```go
joined, err := left.Join(right, vips.JoinOptions{
	Direction:  vips.DirectionHorizontal,
	Shim:       8,
	Align:      vips.AlignCentre,
	Expand:     true,
	Background: &vips.ColorWhite,
})
```

When the two inputs have different band counts, `Join` converts them to sRGB
and adds alpha to the one that lacks it. Set `Expand: true` when the images
have different sizes and the result must hold both completely.

### Colour and effects

```go
adjusted, err := img.Modulate(1.15, 0.85, 20) // LCh brightness, saturation, hue
equalized, err := img.Equalize()
medianed, err := img.Median(3)
out, err := vips.Transform(input, vips.Options{
	Modulate: &vips.Modulate{Brightness: 1.1, Saturation: 0.9, Hue: 15},
	Equalize: true,
	Median:   3,
	Type:     vips.FormatJPEG,
})
```

`Modulate` works in LCh: brightness and saturation are multipliers (1.0 leaves
the image unchanged), hue is an angle shift in degrees. The one-shot fields in
`Options` apply in this order: orientation, geometry, Gaussian blur, sharpen,
invert, normalize, equalize, median, modulate, flatten, gamma, brightness,
contrast.

### Thumbnail

```go
thumb, err := vips.Thumbnail(input, 320, 240, vips.Options{
	Type:    vips.FormatJPEG,
	Quality: 80,
	Crop:    true,
})
```

`Thumbnail` fits inside the box preserving aspect ratio unless `Crop` is set
(or `Gravity: GravitySmart`), in which case it fills the box.

### Capability probes and configuration

```go
if vips.IsSaveSupported(vips.FormatTIFF) && vips.TrySaveSupport(vips.FormatTIFF) {
	// baseline TIFF encoder is available
}
if vips.IsOperationSupported("text") {
	// bitmap text rendering is available
}
for _, format := range vips.SupportedFormats() {
	fmt.Println(format, format.Extension(), format.MIME())
}

err := vips.Configure(vips.Config{Concurrency: 4, MaxDimension: 12000})
```

`Configure` is process-global and intended for startup. `SetMaxDimension` adds
an optional library-side cap for requested output/area dimensions. `Concurrency`
is reported by `EffectiveConcurrency` and retained in `Configuration`.

## Option reference

- Geometry: `Width`, `Height`, `AreaWidth`, `AreaHeight`, `Top`, `Left`,
  `Zoom`, `Crop`, `Gravity`, `Enlarge`, `Embed`, `Trim`, `Threshold`,
  `Extend`, `Background *Color`, `Interpolator`, `Force`, `Flip` (left-right
  mirror), `Flop` (top-bottom mirror), `Rotate Angle` (multiples of 45°),
  `RotateDegrees float64`.
- Orientation/colour: `NoAutoRotate`, `NoProfile`, `StripMetadata`,
  `Interpretation`, `InputICC`, `OutputICC`.
- Effects: `GaussianBlur`, `Sharpen`, `Invert`, `Normalize`, `Equalize`,
  `Median`, `Modulate *Modulate`, `Gamma`, `Brightness`, `Contrast`.
- Encoding: `Type Format`, `Quality` (0 → default 75), `Compression` (PNG,
  0 → default 6), `Interlace`, `Lossless`, `Palette`, `Speed`.
- Comparison (`CompareOptions`): `Threshold` (per-channel tolerance 0–255),
  `ComputeDiff`, `AlphaBackground *Color`, `DiffColor *Color`,
  `DiffBackground *Color`.

`Speed`, `Interlace`, `Lossless` and `Palette` are accepted for API
compatibility; the standard-library encoders use the quality/compression
options they support.

## Formats

| Format | Detection | Load | Save | Notes |
| --- | --- | --- | --- | --- |
| JPEG | `FF D8 FF` | ✅ | ✅ | EXIF orientation parsing; quality option. |
| PNG | PNG signature | ✅ | ✅ | Compression level mapping; RGBA/gray. |
| GIF | `GIF87a`/`GIF89a` | ✅ | ✅ | Multi-frame decode with `WithPage`; single-frame encode. |
| BMP | `BM` | ✅ | ✅ | BI_RGB 1/4/8/24/32-bit decode; 24/32-bit encode. |
| PPM/PGM/PBM/PNM/PAM | `P1`–`P7` | ✅ | ✅ | ASCII/binary P1–P7 decode; P5/P6/P7 encode. |
| QOI | `qoif` | ✅ | ✅ | Lossless RGB/RGBA. |
| TIFF | `II*\0` / `MM\0*` | ✅ | ✅ | Baseline 8-bit uncompressed/PackBits strips; uncompressed encode. |
| WebP | `RIFF....WEBP` | ✅ | ✅ | Lossless VP8L load/save with alpha; lossy VP8 returns `ErrUnsupportedLoad`. |
| SVG | textual `<svg>` | ✅ | ❌ | Built-in pure-Go rasterizer: shapes, paths, gradients, transforms, groups and `use`; load-only. |
| AVIF/HEIF | ISO `ftyp` brands | ❌ | ❌ | Detected only. |
| JXL | codestream / container | ❌ | ❌ | Detected only. |
| JPEG 2000 | JP2 signature | ❌ | ❌ | Detected only. |
| PDF/Magick | magic/text | ❌ | ❌ | Detected only. |

`FormatCapabilities` reports the load/save support of the pure-Go codecs;
`SupportedFormats` returns the loadable set. A format detected but not
implemented returns `ErrUnsupportedLoad` or `ErrUnsupportedSave` instead of
crashing.

## Architecture

The module is a thin public facade over one-way internal packages:

```text
vips/                      public package (api, image, pipeline, options, types, errors, format, doc)
  └── internal/engine      handles, load/encode orchestration, transform pipeline, operations, probes
        ├── internal/codec     pure-Go codecs, EXIF/metadata parsing/scrub and format capabilities
        ├── internal/raster    pure-Go pixel buffer, resampling, geometry, effects, compositing, text
        └── internal/core      domain model: enums, options, EXIF, errors, format sniffing
```

The repository root only holds module metadata, documentation, CI and
examples; there are no Go files at the module root.

- `internal/core` has no dependency on the other internal packages.
- `internal/raster` owns pixel algorithms and depends only on `core`.
- `internal/codec` owns decoders, encoders, EXIF and metadata and depends on
  `core` and `raster`.
- `internal/engine` orchestrates handles, pipelines, operations and probes.
- `vips/` re-exports types, constants, options and constructors as a compact
  public API.

Design patterns used deliberately:

- **Facade:** the public package hides pixel buffers, codecs and metadata
  details behind small functions, handles and options.
- **Layered architecture:** `core <- raster <- codec <- engine <- vips` with no
  upward imports.
- **Functional options:** `LoadOption` customises loading without constructor
  explosion; `Options` is a value type with fluent `With*` helpers.
- **Builder with delayed errors:** `Pipeline` chains operations, keeps the
  first error and owns its intermediate images.
- **Strategy dispatch:** `codec` dispatches decode/encode by format and probes
  capabilities from a registry.
- **Adapter:** `OpenGoImage`/`ToGoImage`/`Decode`/`EncodeGoImage` bridge Go's
  `image.Image` and the internal raster representation.
- **Resource ownership:** handles are finalizer-backed and idempotent;
  `Pipeline` releases intermediate images as operations replace them.

## Lifecycle and concurrency

- `Image` handles are safe for concurrent reads and encodes; `Close` is
  idempotent and a finalizer releases leaked handles.
- `Pipeline` is a mutable builder and is not safe for concurrent use; create
  one per goroutine.
- `OpenBuffer` decodes into Go-owned pixels; the caller may reuse the input
  slice immediately. `OpenFile` and `OpenReader` read the full input into
  memory before decoding.
- Operations return new handles; they do not mutate the source image.

## Compatibility and known limits

- Pure Go, no CGo, no external modules. Cross-compilation needs no native
  toolchain.
- Codecs cover JPEG, PNG, WebP lossless (VP8L), GIF, BMP, PPM/PGM/PBM/PAM,
  QOI, baseline TIFF and SVG (load-only). Lossy VP8 WebP, AVIF, HEIF, JXL,
  JPEG 2000, PDF and ImageMagick formats are detected but unsupported.
- The WebP writer emits VP8L lossless images; `Options.Lossless`, `Quality` and
  `Speed` do not change the bitstream yet. The WebP decoder supports VP8L and
  rejects lossy VP8 with `ErrUnsupportedLoad`.
- SVG rendering supports shapes (`rect`, `circle`, `ellipse`, `line`,
  `polyline`, `polygon`, `path`), groups, transforms, linear/radial
  gradients, inline style attributes and `use`. Text, filters, scripts,
  animation and external images are not rendered. `WithLoaderOptions("scale=2")`
  and `dpi=...` scale the viewport.
- ICC profile transforms are not implemented; `HasProfile` reports false,
  `InputICC`/`OutputICC` return `ErrUnsupportedOperation` and `NoProfile` is a
  no-op.
- EXIF metadata is parsed for JPEG/PNG/TIFF, including GPS decimal conversion
  in `MetadataReport.GPS`, and `ProbeMetadata` reads IPTC-IIM, XMP (including
  parsed descriptive fields), ICC, comments, PNG text chunks and thumbnail
  presence from headers only. `ScrubMetadata` removes collected container
  metadata from JPEG, PNG and WebP without re-encoding pixels. `EditMetadata`
  writes descriptive XMP fields (and IPTC-IIM in JPEG) without touching pixels
  or EXIF/GPS/ICC, but EXIF editing and arbitrary XMP property preservation are
  not implemented; unknown XMP properties are dropped when XMP is rewritten,
  and TIFF/GIF metadata cannot be scrubbed or edited. The pure-Go encoders
  still do not write EXIF or arbitrary metadata back into encoded files
  (JPEG orientation is the exception).
- Text rendering uses a built-in 5x7 uppercase bitmap font instead of Pango;
  lowercase is folded to uppercase, bold/italic font names are ignored and
  only the numeric size in `TextOptions.Font` affects scaling.
- GIF encoding writes a single frame; multi-page GIF decoding supports
  `WithPage` and reports `Pages`/`PageHeight`.
- TIFF support is limited to baseline 8-bit uncompressed/PackBits strips with
  PlanarConfiguration 1; LZW, tiled and 16-bit TIFFs are unsupported.
- BMP support covers BI_RGB 1/4/8/24/32-bit input and 24/32-bit output; RLE and
  BITFIELDS compression are unsupported.
- PNG palette quantisation, JPEG progressive/interlaced encoding and encoder
  effort controls are not implemented by the standard-library encoders.
- Image comparison implements single-scale luma SSIM (11×11 Gaussian window,
  sigma 1.5, border replication) and RGB-only metrics after alpha compositing;
  it does not offer multi-scale SSIM or per-channel breakdowns.
- SmartCrop uses a gradient-energy saliency map rather than libvips' exact
  attention model.
- `Version` returns the pure-Go engine version; `MajorVersion`,
  `MinorVersion` and `MicroVersion` return 0 because there is no libvips
  version. `Configure` retains the API for compatibility; cache settings are
  stored but not used by the Go engine.

## Development

```sh
gofmt -l .                      # must print nothing
go vet ./...                    # must pass
go test ./... -count=1
go test -race ./...
go test ./... -bench . -run '^$'
go test -fuzz=FuzzDetectFormat -fuzztime=10s ./vips
go test -fuzz=FuzzProbeMetadata -fuzztime=10s ./vips
go test -fuzz=FuzzScrubMetadata -fuzztime=10s ./vips
go test -fuzz=FuzzEditMetadata -fuzztime=10s ./vips
CGO_ENABLED=0 go test ./... -count=1
go run ./examples/basic /tmp/out.png
```

Runnable examples live in [`examples/`](examples):

- `examples/basic` — generate a gradient PNG, read its metadata and convert it
  to PNG.
- `examples/pipeline` — fluent `Pipeline`: resize, blur, modulate, draw text
  and encode JPEG.
- `examples/composite` — composite a translucent badge and text, then join a
  second panel.
- `examples/read` — print metadata and capabilities for an image file (or a
  generated sample).
- `examples/edit` — generate a PNG, write descriptive metadata and print the
  re-probed XMP fields.

## Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md)
for development guidelines and [CHANGELOG.md](CHANGELOG.md) for release
history.

## License

MIT — see [LICENSE](LICENSE).
