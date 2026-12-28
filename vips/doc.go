// Package vips is a pure-Go image processing library inspired by libvips.
//
// It has no CGo, no libvips dependency and no external Go module
// dependencies. It loads images from buffers, files, readers and Go
// image.Image values; reads EXIF and metadata fields; runs resize,
// orientation, crop, effect, colour, compositing, text and join pipelines;
// and encodes JPEG, PNG, WebP (lossless VP8L), GIF, BMP, PPM/PGM/PBM/PAM, QOI
// and baseline TIFF. SVG documents are rendered to raster images on load.
// Formats that are detected but not implemented (lossy VP8 WebP, AVIF, HEIF,
// JXL, JPEG 2000, PDF, ImageMagick) return ErrUnsupportedLoad or
// ErrUnsupportedSave instead of crashing.
//
// The package is layered as core (domain model) <- raster (pure-Go pixel
// operations) <- codec (decode/encode/EXIF) <- engine (orchestration) <- vips
// (public facade). The repository root contains no Go files; the import path
// is:
//
//	import "github.com/IvanDec0/go-vips/vips"
//
// Input buffers passed to OpenBuffer are decoded into Go-owned pixel buffers,
// so the caller may reuse or mutate its slice immediately. Handles are safe to
// close multiple times and release memory through Close or a finalizer.
//
// Typical one-shot usage:
//
//	out, err := vips.Transform(input, vips.Options{
//		Width:   1280,
//		Crop:    true,
//		Type:    vips.FormatPNG,
//		Quality: 82,
//	})
//
// For metadata-only inspection:
//
//	meta, err := vips.ReadMetadata(input)
//	size := meta.Size
//
// For lossless metadata removal from JPEG, PNG or WebP containers:
//
//	out, report, err := vips.ScrubMetadata(input, vips.ScrubOptions{})
//	if err != nil { return err }
//	_ = report.RemovedKinds
//
// For bounded descriptive metadata editing (XMP, plus IPTC-IIM in JPEG):
//
//	title := "Sunset"
//	out, report, err := vips.EditMetadata(input, vips.MetadataEdit{Title: &title})
//	if err != nil { return err }
//	_ = report.XMP.Title
//
// For image comparison metrics and an optional diff image:
//
//	result, err := first.Compare(second, vips.CompareOptions{ComputeDiff: true})
//	if err != nil { return err } // ErrCompareSizeMismatch on dimension mismatch
//	fmt.Println(result.MAE, result.RMSE, result.PSNR, result.SSIM)
//	if result.Diff != nil { defer result.Diff.Close() }
//
// For repeated outputs from the same decoded source, keep a handle:
//
//	img, err := vips.OpenBuffer(input)
//	if err != nil { return err }
//	defer img.Close()
//	small, err := img.Encode(vips.Options{Width: 320, Type: vips.FormatJPEG})
//
// For a fluent chain with delayed errors, use a Pipeline:
//
//	out, err := vips.NewPipeline(input).
//		Resize(320, 0).
//		Blur(1.5).
//		Modulate(1.1, 0.9, 10).
//		Encode(vips.Options{Type: vips.FormatJPEG, Quality: 80})
//
// Probe capabilities with IsLoadSupported, IsSaveSupported, TrySaveSupport and
// IsOperationSupported instead of assuming a format or operation exists.
package vips
