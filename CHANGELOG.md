# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this
project adheres to [Semantic Versioning](https://semver.org/).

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
