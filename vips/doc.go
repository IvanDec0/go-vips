// Package vips is a standalone Go wrapper around modern libvips (8.18+).
//
// It exposes a typed API for loading images from buffers, files, readers and
// Go image.Image values; reading and writing metadata; running resize,
// orientation, crop, effect, colour, compositing and text pipelines; and
// encoding JPEG, PNG, WebP, TIFF, GIF, AVIF, HEIF, JXL, QOI, PPM and JPEG 2000
// images. Handles expose geometry, colour, compositing, text and join
// operations; Pipeline provides a fluent delayed-error chain; and helper
// functions cover io.Reader/io.Writer and Go image.Image interop. All CGo
// usage is isolated in internal/native; the public API has no dependency on
// any application package.
//
// The package is layered as core (domain model) <- native (CGo bridge) <-
// engine (pipeline orchestration) <- vips (public facade). The repository root
// contains no Go files; the import path is:
//
//	import "github.com/IvanDec0/go-vips/vips"
//
// Input buffers passed to OpenBuffer are copied into native memory, so the
// caller may reuse or mutate its slice immediately. Handles are safe to close
// multiple times and release native resources through Close or a finalizer.
// libvips itself is process-global; call Configure once at startup before
// launching concurrent work.
//
// Typical one-shot usage:
//
//	out, err := vips.Transform(input, vips.Options{
//		Width:   1280,
//		Crop:    true,
//		Type:    vips.FormatWebP,
//		Quality: 82,
//	})
//
// For metadata-only inspection:
//
//	meta, err := vips.ReadMetadata(input)
//	size := meta.Size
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
//		Encode(vips.Options{Type: vips.FormatWebP, Quality: 80})
//
// Optional operations (text rendering, compositing, extra codecs) depend on
// how the linked libvips build was compiled. Probe them with
// IsOperationSupported, IsLoadSupported, IsSaveSupported or TrySaveSupport
// instead of assuming a codec exists.
package vips
