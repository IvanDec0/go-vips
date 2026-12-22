# go-vips

[![Go Reference](https://pkg.go.dev/badge/github.com/IvanDec0/go-vips/vips.svg)](https://pkg.go.dev/github.com/IvanDec0/go-vips/vips)
[![CI](https://github.com/IvanDec0/go-vips/actions/workflows/ci.yml/badge.svg)](https://github.com/IvanDec0/go-vips/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8)

A standalone Go wrapper around modern libvips (8.18+) through a small CGo
bridge. It exposes a typed, layered API for loading images from buffers,
files, readers and Go `image.Image` values; reading and writing metadata;
running resize, orientation, crop, effect, colour, compositing and text
pipelines; and encoding JPEG, PNG, WebP, TIFF, GIF, AVIF, HEIF, JXL, QOI,
PPM and JPEG 2000 images.

It has no external Go module dependencies and no dependency on FileForge or
any other application package.

## Install

```sh
go get github.com/IvanDec0/go-vips/vips
```

```go
import "github.com/IvanDec0/go-vips/vips"
```

Requirements:

- Go 1.22 or newer with CGo enabled.
- libvips 8.18 or newer development headers and library discoverable through
  `pkg-config vips`. Developed and tested against libvips 8.18.7 (Windows
  cross-build) and 8.19.0 (Linux).
- Optional build features: text rendering requires pango support; QOI requires
  libvips 8.19+; JXL, AVIF, HEIF, JP2 and PPM depend on the codecs and modules
  compiled into libvips. Probe them at runtime with `IsSaveSupported`,
  `TrySaveSupport` and `IsOperationSupported`.

```sh
# Debian/Ubuntu
sudo apt-get install -y libvips-dev pkg-config

# macOS
brew install vips pkg-config
```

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
		Width:   1280,
		Type:    vips.FormatWebP,
		Quality: 82,
		StripMetadata: true,
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("output.webp", out, 0o644); err != nil {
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
| **Loading** | Buffers (`OpenBuffer`, copied so the caller can reuse the slice), lazy files (`OpenFile`), readers (`OpenReader`), Go images (`OpenGoImage`), and one-shot `Transform`, `TransformFile`, `TransformReader`, `Convert`, `ConvertFile`, `AutoOrient`, `Extract`, `Thumbnail`, `ThumbnailFile`, `ThumbnailReader`, `Resize`. Per-call `LoadOption`s: `WithAccess`, `WithFailOn`, `WithShrinkOnLoad`, `WithPage`, `WithLoaderOptions`. |
| **Metadata** | `ReadMetadata`, `ReadMetadataFile`, `ReadMetadataReader`, `ReadSize`, `ReadSizeFile`, `ReadSizeReader`, `Image.Metadata`, full EXIF fields, `Image.Pages`, `Image.PageHeight`, `Image.Bands`, `Image.DensityX/Y`, `Image.HasAlpha`, `Image.HasProfile`, `Image.Orientation`, `Image.Interpretation`, `Image.ColourspaceSupported`, `Image.Loader`, `Image.Format`. Arbitrary fields: `Image.Fields`, `HasField`, `StringField`, `IntField`, `DoubleField`, `SetStringField`, `SetIntField`, `SetDoubleField`, `RemoveField`. |
| **Geometry** | Width/height (single axis or forced box), aspect-aware contain/cover, crop with gravity (`Center`/`North`/`East`/`South`/`West`/`Smart`), embed with extend modes and background colour, manual and automatic EXIF orientation (mirrored orientations 2–8), flips/flops, trim, zoom, arbitrary rotation, smart crop, extract area, thumbnail pipelines with shrink-on-load and shrink cache. Handle helpers: `Image.Resize`, `Image.Rotate`, `Image.RotateDegrees`, `Image.Flip`, `Image.SmartCrop`, `Image.ExtractArea`, `Image.Thumbnail`, `Image.AutoOrient`, `Image.Transform`. |
| **Effects & colour** | Gaussian blur, sharpen, gamma, brightness, contrast, invert, histogram normalization, histogram equalisation, median filter, LCh modulation (`Brightness`/`Saturation`/`Hue`), grayscale/sRGB interpretation conversion, ICC input/output transforms, alpha flattening. |
| **Compositing & text** | `Image.Composite` and `Image.CompositeGravity` with all libvips blend modes, opacity and automatic alpha handling; `TextImage` and `Image.DrawText` with Pango font description, width/height wrapping, alignment, justification, spacing and colour; `Image.Join`/`JoinOptions` with direction, shim, alignment, expansion, background and band normalization. |
| **Encoding** | JPEG, PNG (compression, palette quantisation, effort), WebP (lossy/lossless, effort), TIFF, GIF, HEIF, AVIF (AV1), JXL, QOI, PPM/PGM/PBM and JPEG 2000. Formats absent from the installed libvips report an error instead of crashing. Encode to bytes (`Encode`/`Process`), `io.Writer` (`EncodeTo`) or file (`SaveFile`). |
| **Go interop** | `OpenGoImage`, `EncodeGoImage`, `Decode` and `Image.ToGoImage`. 8-bit images take a raw-memory fast path; other bit depths fall back through PNG. |
| **Pipeline builder** | Fluent `Pipeline` with delayed errors: `NewPipeline`, `NewPipelineFromFile`, `NewPipelineFromReader`, `NewPipelineFromGoImage`, `NewPipelineFromImage`; chain `Resize`, `Crop`, `SmartCrop`, `Rotate`, `RotateDegrees`, `Flip`, `Blur`, `Sharpen`, `Modulate`, `Equalize`, `Median`, `Composite`, `CompositeGravity`, `Join`, `DrawText`, `Transform`; finish with `Encode`, `EncodeTo`, `SaveFile`, `ToGoImage`, `Clone` and `Close`. |
| **Options** | `Options` is a value type with fluent `With*` helpers (`WithWidth`, `WithSize`, `WithCrop`, `WithGravity`, `WithBackground`, `WithRotate`, `WithModulate`, `WithEqualize`, `WithMedian`, `WithType`, `WithQuality`, `WithCompression`, `WithSpeed`, `WithLossless`, and more) in addition to struct literals. |
| **Probing & config** | `FormatCapabilities`, `IsLoadSupported`, `IsSaveSupported`, `TrySaveSupport`, `SupportedFormats`, `IsOperationSupported`; `Configure`, `Configuration`, `DefaultConfig`, `SetMaxDimension`, `EffectiveConcurrency`, `MemoryStats`, `Version`, `MajorVersion`, `MinorVersion`, `MicroVersion`. |
| **Formats & errors** | `DetectFormat`, `DetectFormatName`, `FormatFromExtension`, `FormatFromLoaderName`, `ParseFormat`, `IsSVG`, `AllFormats`; format metadata (`String`, `Extension`, `MIME`). Typed `*Error` with `Op`/`Message`/`Cause` and sentinel errors compatible with `errors.Is`/`errors.As`: `ErrClosed`, `ErrEmptyInput`, `ErrUnsupportedFormat`, `ErrUnsupportedLoad`, `ErrUnsupportedSave`, `ErrUnsupportedOperation`, `ErrInvalidOption`, `ErrDimensionTooLarge`, `ErrCGORequired`. |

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

`OpenBuffer` copies the bytes once into libvips-owned memory, so the input
slice may be reused or modified immediately. `OpenFile` is lazy, matching
libvips: the file is read when pixels are evaluated. `Image.Encode` is also
available as `Image.Process` for callers migrating from bimg.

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
	Encode(vips.Options{Type: vips.FormatWebP, Quality: 80})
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
	WithType(vips.FormatWebP).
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

`ToGoImage`/`Decode` return an 8-bit sRGB `image.Image`. 8-bit inputs avoid an
encode round-trip; other bit depths and uncommon colour spaces fall back to a
PNG encode/decode.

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

`OpenReader` reads the reader into memory; use `OpenFile` when lazy disk
loading matters. `TransformFile`, `ConvertFile`, `ThumbnailFile`,
`ReadMetadataReader` and `ReadSizeReader` cover the same paths for files and
readers.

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
pixels and removes the stale orientation fields, so the output is never
rotated twice by viewers.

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

`CompositeOptions.BlendMode` defaults to `BlendOver` (zero value). All libvips
blend modes are exposed (`BlendMultiply`, `BlendScreen`, `BlendOverlay`,
`BlendDarken`, `BlendLighten`, `BlendDifference`, …). Missing alpha channels
are added automatically when needed; opacity is the overlay alpha multiplier.
`TextImage` returns a transparent RGBA text image when you want to place or
reuse it yourself. Text rendering needs a libvips build with pango; check
`vips.IsOperationSupported("text")` when the build is unknown.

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

`Thumbnail` uses libvips' thumbnail pipeline (shrink-on-load, shrink cache)
and fits inside the box preserving aspect ratio unless `Crop` is set (or
`Gravity: GravitySmart`), in which case it fills the box.

### Capability probes and configuration

```go
if vips.IsSaveSupported(vips.FormatAVIF) && vips.TrySaveSupport(vips.FormatAVIF) {
	// AV1 encoder exists in this libvips build
}
if vips.IsOperationSupported("text") {
	// pango text rendering is available
}
for _, format := range vips.SupportedFormats() {
	fmt.Println(format, format.Extension(), format.MIME())
}

err := vips.Configure(vips.Config{
	Concurrency: 4,
	CacheMaxMem: 128 << 20,
	CacheMaxOps: 200,
})
```

`Configure` is process-global and intended for startup. `SetMaxDimension` adds
an optional library-side cap for requested output/area dimensions. Probe
results are cached for the process lifetime.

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

`Speed` maps to encoder effort where supported. The legacy `bimg` ranges are
preserved: PNG uses `effort = clamp(10 - Speed, 1, 10)`, AVIF uses
`effort = clamp(9 - Speed, 0, 9)` (so AVIF speed 4 means
effort 5), WebP uses effort `7 - Speed` when `Speed > 0` (0 leaves libvips'
default), and JXL uses effort `11 - Speed` when `Speed > 0`. Higher `Speed`
means faster/less effort for all formats.

## Formats

| Format | Detection | Loader | Saver | Notes |
| --- | --- | --- | --- | --- |
| JPEG | `FF D8 FF` | `jpegload` | `jpegsave` | Baseline/progressive, EXIF, ICC, interlaced. |
| PNG | PNG signature | `pngload` | `pngsave` | Palette, effort, interlaced, 16-bit. |
| WebP | `RIFF....WEBP` | `webpload` | `webpsave` | Lossy/lossless, effort. |
| TIFF | `II*\0` / `MM\0*` | `tiffload` | `tiffsave` | Multi-page metadata. |
| GIF | `GIF87a`/`GIF89a` | `gifload` | `gifsave` | First frame by default; use `WithPage`. |
| PDF | `%PDF-` | `pdfload` | — | Input only (needs poppler module). |
| SVG | textual `<svg>` | `svgload` | — | Input only (needs librsvg). |
| HEIF/AVIF | ISO `ftyp` brands | `heifload` | `heifsave` | Codecs depend on libheif build. |
| JXL | codestream / container | `jxlload` | `jxlsave` | Codec depends on libvips build. |
| QOI | `qoif` | `qoiload` | `qoisave` | Requires libvips 8.19+. |
| BMP | `BM` | `magickload` | — | Requires ImageMagick module. |
| PPM/PGM/PBM/PNM | `P1`–`P7` | `ppmload` | `ppmsave` | Built into libvips. |
| JPEG 2000 | JP2 signature | `jp2kload` | `jp2ksave` | Built into libvips with OpenJPEG. |
| Magick | — | `magickload` | `magicksave` | ImageMagick module. |

`FormatCapabilities` probes the linked build; `SupportedFormats` returns the
loadable set. A format missing from libvips returns an error instead of
crashing.

## Architecture

The module is a thin public facade over one-way internal packages:

```text
vips/                      public package (api, image, pipeline, options, types, errors, format, doc)
  └── internal/engine      loading, transform pipeline, operations, encoders, metadata, probes
        └── internal/native  the only CGo package; bridge.h/bridge.c and opaque image handles
              └── internal/core  pure Go domain model: enums, options, EXIF, errors, format sniffing
```

The repository root only holds module metadata, documentation, CI and
examples; there are no Go files at the module root.

- `internal/core` has no dependency on the other internal packages and no CGo.
- `internal/native` owns every libvips call and returns plain Go values; it
  knows nothing about pipeline policy.
- `internal/engine` orchestrates config, capability probes, loaders, the
  transform pipeline, compositing/text/join, metadata, interop and encoder
  dispatch.
- `vips/` re-exports types, constants, options and constructors as a compact
  public API.

Design patterns used deliberately:

- **Facade:** the public package hides CGo, refcounting and libvips operation
  details behind small functions, handles and options.
- **Layered architecture:** `core <- native <- engine <- vips` with no upward
  imports.
- **Functional options:** `LoadOption` customises loading without constructor
  explosion; `Options` is a value type with fluent `With*` helpers.
- **Builder with delayed errors:** `Pipeline` chains operations, keeps the
  first error and owns its intermediate images.
- **Strategy registry:** `engine.encoders` maps each `Format` to its encoder
  option mapping; `loaderOperationNames`/`saverOperationNames` drive capability
  probing.
- **Adapter:** `OpenGoImage`/`ToGoImage`/`Decode`/`EncodeGoImage` bridge Go's
  `image.Image` and libvips with a fast path for 8-bit pixels.
- **Resource ownership:** handles are finalizer-backed and idempotent;
  `Pipeline` and every operation release intermediate native references.

## Lifecycle and concurrency

- `Image` handles are safe for concurrent reads and encodes; `Close` is
  idempotent and a finalizer releases leaked handles.
- `Pipeline` is a mutable builder and is not safe for concurrent use; create
  one per goroutine.
- `Configure` changes process-global libvips settings; call it once at startup
  before concurrent work.
- Operations return new handles; they do not mutate the source image. Encode
  options that need to remove profiles copy the native image first.
- `OpenBuffer` copies the input bytes; the caller may reuse the slice
  immediately. `OpenReader` also reads into memory.

## Compatibility and known limits

- Requires CGo and a C compiler; cross-compiling needs a libvips toolchain for
  the target platform.
- Minimum libvips is 8.18; the bridge guards QOI for 8.19+. Some features
  depend on how libvips was built: text rendering (pango), AVIF/HEIF (libheif
  encoders), JXL, JP2 (OpenJPEG), PDF (poppler), SVG (librsvg) and ImageMagick
  formats. Probe before use.
- `OpenReader` and `ThumbnailReader` buffer the reader into memory; use
  `OpenFile`/`OpenFile`-based helpers for lazy disk loading. True streaming
  sources/targets are not exposed yet.
- `Modulate` works in LCh (like govips) rather than HSL, so equal numeric
  parameters do not guarantee pixel-identical results to sharp or ImageMagick.
- `Join` normalizes mismatched band counts by converting to sRGB and adding
  alpha where needed; `Expand` defaults to `false`, matching libvips.
- `Composite` adds alpha to the overlay only when needed; a zero
  `CompositeOptions` composites with `BlendOver` at full opacity.
- `ToGoImage` returns 8-bit sRGB pixels; 16-bit and uncommon colour spaces go
  through a PNG round-trip. Alpha is unassociated (`image.NRGBA`).
- Text rendering requires pango in the libvips build; `TextImage` returns
  `ErrUnsupportedOperation` when the operation is missing.
- PPM/JP2 encoding depends on libvips build features; PPM alpha is written
  according to libvips' PPM saver behavior.
- The library does not implement drawing primitives (lines/rectangles), PDF
  output, or video handling.

## Development

```sh
gofmt -l .                      # must print nothing
go vet ./...                    # must pass
go test ./... -count=1
go test -race ./...
go test ./... -bench . -run '^$'
go test -fuzz=FuzzDetectFormat -fuzztime=10s ./vips
go run ./examples/basic /tmp/out.webp
```

Runnable examples live in [`examples/`](examples):

- `examples/basic` — generate a gradient PNG, read its metadata and convert it
  to WebP.
- `examples/pipeline` — fluent `Pipeline`: resize, blur, modulate, draw text
  and encode JPEG.
- `examples/composite` — composite a translucent badge and text, then join a
  second panel.
- `examples/read` — print metadata and capabilities for an image file (or a
  generated sample).

## Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md)
for development guidelines and [CHANGELOG.md](CHANGELOG.md) for release
history.

## License

MIT — see [LICENSE](LICENSE).
