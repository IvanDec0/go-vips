# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [v0.4.0] - 2026-12-29

### Added

- Metadata editing API: `EditMetadata`, `EditMetadataFile`, `MetadataEdit` and
  `ErrMetadataTooLarge`. It sets or clears bounded descriptive fields
  (Creator, Copyright, Title, Description, Keywords, DateCreated, DateModified)
  for JPEG, PNG and WebP without decoding or re-encoding pixels. XMP is written
  to each format's standard slot as deterministic, XML-escaped RDF/XML
  (JPEG APP1, PNG `iTXt` `XML:com.adobe.xmp`, WebP `XMP ` with VP8X flag), and
  JPEG also merges IPTC-IIM in APP13 resource 0x0404 while preserving other
  Photoshop resources and unedited IPTC datasets. EXIF/GPS, ICC profiles,
  comments, PNG text chunks, other segments/chunks and compressed image
  payloads stay byte-identical; conflicting EXIF values are reported through
  `MetadataReport.Warnings`. `MetadataReport.XMP` now also exposes parsed
  Creator, Copyright, Title, Description, Keywords, DateCreated and
  DateModified fields from probes. Tests cover round-trips, clearing, XML
  escaping, payload/pixel identity, existing XMP/IPTC replacement and resource
  merging, validation/bounds, malformed inputs, a fuzz target
  (`FuzzEditMetadata`), benchmarks and `examples/edit`.
- Image comparison API: `Image.Compare` and the `Compare` bytes helper return a
  `CompareResult` with `MAE`, `RMSE`, `PSNR`, single-scale luma `SSIM`,
  `DiffPixels`, `DiffRatio`, differing-pixel `DiffBounds` and an optional RGBA
  `Diff` image. `CompareOptions` supports per-channel `Threshold` (0-255),
  `ComputeDiff`, `AlphaBackground` and diff colours. Images are compared in
  canonical 8-bit RGB after grayscale expansion and alpha compositing (white
  background by default); `PSNR` is `+Inf` for identical images, and
  mismatched dimensions return `ErrCompareSizeMismatch` without cropping or
  padding. Metrics stream in a single pass without per-pixel allocations;
  inputs are not mutated and comparisons are safe for concurrent reads. Tests,
  examples and 1024x1024 RGB benchmarks cover identical, threshold, inverted,
  noisy and gray/RGB/RGBA cases.
- Header-only metadata probe API: `ProbeMetadata`, `ProbeMetadataFile` and the
  structured `MetadataReport` (plus `GPS`, `IPTC`, `XMP`, `ICC` and `TextEntry`
  types). It inspects JPEG, PNG, WebP (including lossy VP8), baseline TIFF and
  GIF headers without decoding pixel payloads, reporting dimensions, EXIF
  fields, decimal GPS coordinates, IPTC-IIM fields, XMP presence/raw XML, ICC
  presence/size/description, comments, PNG text chunks, orientation, thumbnail
  presence and WebP VP8X flags. Metadata blocks, IFD entries, chunk counts and
  compressed text are bounded; truncated pixel data after valid headers still
  yields a partial report.
- Lossless container-level metadata scrub API: `ScrubMetadata`,
  `ScrubMetadataFile`, `ScrubOptions`, `ScrubReport` and `MetadataKind`. It
  removes EXIF/GPS, XMP, IPTC-IIM (whole JPEG APP13 Photoshop blocks), JPEG COM
  comments and PNG text chunks from JPEG, PNG and WebP without decoding or
  re-encoding pixel data, leaving compressed image payloads byte-identical.
  The zero value keeps ICC profiles and EXIF orientation (writing a minimal
  orientation-only EXIF block when EXIF is removed and orientation is 2-8);
  `StripICC`, `DropOrientation` and per-kind `Keep*` options select other
  policies. PNG CRCs for rewritten chunks and WebP RIFF size/VP8X metadata
  flags are updated, while unsupported formats return `ErrUnsupportedOperation`
  and malformed/truncated containers fail without output. Tests, pixel-equality
  and payload-identity checks, a fuzz target (`FuzzScrubMetadata`) and
  benchmarks cover JPEG, PNG and WebP.
- EXIF fields for image description, artist, copyright and interoperability
  (R98/version) are now parsed, and a new `ProbeMetadata` test suite, fuzz
  target and benchmarks cover generated fixtures for every supported format.

### Fixed

- EXIF GPS latitude/longitude are now parsed as RATIONAL[3] values instead of
  raw bytes, `GPSAltitudeRef` is parsed from its BYTE value, and
  `ReadMetadata` exposes the corrected rational strings while
  `MetadataReport.GPS` provides signed decimal degrees, refs and altitude.

## [v0.3.1] - 2026-12-22

### Fixed

- JPEG encoding now flattens transparent pixels onto black by default, matching
  libvips' historical JPEG behavior; an explicit `Options.Background` still
  controls flattening.
- JPEG encoding writes the EXIF orientation tag back when `StripMetadata` is
  false and the orientation is still valid. Auto-orientation and explicit
  rotation/flip clear the stale tag.

### Added

- `internal/codec.EncodeWithFields` (internal) and a regression test covering
  JPEG orientation preservation, stripping and auto-orient clearing.

## [v0.3.0] - 2026-12-22

### Changed

- **Pure-Go rewrite.** Removed the CGo bridge and the libvips dependency
  entirely. The module now uses only the Go standard library and builds with
  `CGO_ENABLED=0`.
- Architecture is now `core <- raster <- codec <- engine <- vips`:
  `internal/raster` owns pixel algorithms, `internal/codec` owns decoders,
  encoders, EXIF and metadata, and `internal/engine` orchestrates handles,
  pipelines and operations.
- `OpenFile` and `OpenReader` read the input into memory instead of lazy
  decoding; `Image.Clone` now deep-copies pixels and metadata.
- `Version` returns the pure-Go engine version; `MajorVersion`,
  `MinorVersion` and `MicroVersion` return 0.
- `Configure` retains the public configuration API; concurrency is reported
  by `EffectiveConcurrency` and cache settings are stored for compatibility.
- `OpenReader` and `TransformReader` are fully supported without libvips.
- Encoders dispatch through the pure-Go codec registry.

### Added

- Pure-Go codecs with load and save support for JPEG, PNG, GIF, BMP,
  PPM/PGM/PBM/PNM/PAM, QOI and baseline TIFF.
- Own pure-Go WebP lossless (VP8L) decoder and encoder with alpha support
  (lossy VP8 decoding returns `ErrUnsupportedLoad`; the writer always emits
  lossless VP8L).
- Own pure-Go SVG rasterizer (load-only) supporting shapes, paths, gradients,
  transforms, groups, inline style attributes and `use`, plus `scale`/`dpi`
  loader options. Text, filters, scripts and animation are not rendered.
- Pure-Go EXIF parsing for JPEG APP1, PNG `eXIf` chunks and TIFF orientation.
- Pure-Go raster operations: separable resampling (nearest, bilinear, bicubic,
  Lanczos2/3, nohalo/LBB fallback), shrink/reduce/zoom, extract, embed with
  extend modes, flip/flop, 90° and arbitrary rotation, trim, saliency
  smartcrop, join, flatten, add alpha, linear, gamma, invert, normalize,
  histogram equalisation, median filter, Gaussian blur, unsharp-mask sharpen
  and LCh modulation.
- Pure-Go compositing with all Porter-Duff and blend modes, opacity and
  automatic alpha handling.
- Built-in 5x7 bitmap text renderer for `TextImage` and `DrawText`.
- Go `image.Image` interop (`OpenGoImage`, `EncodeGoImage`, `Decode`,
  `ToGoImage`) backed directly by the raster buffer.
- Pure-Go format capability probes (`FormatCapabilities`,
  `IsLoadSupported`, `IsSaveSupported`, `TrySaveSupport`, `SupportedFormats`,
  `IsOperationSupported`).

### Removed

- `internal/native` CGo bridge, `bridge.c`, `bridge.h`, `native.go` and the
  `pkg-config vips` build requirement.
- Lossy VP8 WebP, AVIF, HEIF, JXL, JPEG 2000, PDF and ImageMagick codecs.
  These formats are still recognized by `DetectFormat`/`ParseFormat` but
  return `ErrUnsupportedLoad` or `ErrUnsupportedSave`.
- ICC profile transforms (`InputICC`/`OutputICC` return
  `ErrUnsupportedOperation`; `HasProfile` is false).

## [v0.2.0] - 2026-12-22

### Changed

- The public package now lives in `vips/`; the import path is
  `github.com/IvanDec0/go-vips/vips`. The repository root contains no Go
  files, only module metadata, documentation, CI and examples.
- `Options` is now a defined type over the internal options struct, enabling
  fluent `With*` helpers while keeping the same field layout.
- `BlendOver` is the zero `BlendMode`, so a zero `CompositeOptions`
  composites the overlay over the base.
- Encoders are dispatched through a format strategy registry instead of a
  switch, and the public API is split into focused facade files.

### Added

- MIT `LICENSE`, `CONTRIBUTING.md`, CI (gofmt/vet/race on Go 1.22 and
  stable), rewritten README and godoc package documentation.
- Runnable examples under `examples/` (`basic`, `pipeline`, `composite`,
  `read`) and GoDoc examples in `vips/example_test.go`.
- I/O helpers: `OpenReader`, `TransformReader`, `TransformFile`,
  `ConvertFile`, `ThumbnailReader`, `ThumbnailFile`, `ReadMetadataReader`,
  `ReadSizeReader`, `Image.EncodeTo` and `Image.SaveFile`.
- Go `image.Image` interoperability: `OpenGoImage`, `EncodeGoImage`,
  `Decode` and `Image.ToGoImage` (fast raw path for 8-bit images, PNG fallback
  for other bit depths).
- Compositing and layout: `Image.Composite`, `Image.CompositeGravity`,
  `CompositeOptions`, `BlendMode` (all libvips blend modes),
  `Image.Join`/`JoinOptions` with band normalization, `TextImage` and
  `Image.DrawText` with Pango font options, alignment, wrapping, spacing and
  colour.
- Colour and effects: `Image.Modulate` (LCh brightness/saturation/hue),
  `Image.Equalize`, `Image.Median`, `Image.Resize`, `Image.Rotate`,
  `Image.RotateDegrees`, `Image.Flip`, `Image.Blur`, `Image.Sharpen`,
  `Image.SmartCrop`; `Options.Modulate`, `Options.Equalize` and
  `Options.Median`.
- Fluent `Pipeline` builder with delayed errors: `NewPipeline`,
  `NewPipelineFromFile`, `NewPipelineFromReader`, `NewPipelineFromGoImage`,
  `NewPipelineFromImage`, chained operations, `Clone`, `Encode`, `EncodeTo`,
  `SaveFile`, `ToGoImage` and `Close`.
- Fluent `Options` helpers (`WithWidth`, `WithSize`, `WithType`,
  `WithQuality`, `WithModulate`, `WithEqualize`, `WithMedian`, and more).
- Metadata field access: `Image.Fields`, `Image.HasField`,
  `Image.StringField`, `Image.IntField`, `Image.DoubleField`,
  `Image.SetStringField`, `Image.SetIntField`, `Image.SetDoubleField` and
  `Image.RemoveField`.
- Handle metadata queries: `Image.Pages`, `Image.PageHeight`, `Image.Bands`,
  `Image.DensityX` and `Image.DensityY`.
- `IsOperationSupported` for probing optional libvips operations and
  `ErrUnsupportedOperation`.
- New formats: PPM/PGM/PBM/PNM (`FormatPPM`) and JPEG 2000 (`FormatJP2`) with
  magic-byte detection, extension/name parsing, capability probing and
  encoding. New interpretations: histogram, LCh, HSV, Oklab and Oklch.
- Fuzz target for pure-Go format sniffing.

## [v0.1.0] - 2026-12-17

### Added

- Initial standalone module: modern libvips wrapper with a CGo bridge,
  typed errors, EXIF metadata, orientation-aware transform pipeline,
  geometry, effects, fast thumbnails, capability probes, configuration,
  tests, benchmarks and README.
