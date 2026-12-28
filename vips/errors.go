package vips

import "github.com/IvanDec0/go-vips/internal/core"

// Sentinel errors returned by the library. Use errors.Is to test them.
var (
	ErrClosed               = core.ErrClosed
	ErrEmptyInput           = core.ErrEmptyInput
	ErrUnsupportedFormat    = core.ErrUnsupportedFormat
	ErrUnsupportedSave      = core.ErrUnsupportedSave
	ErrUnsupportedLoad      = core.ErrUnsupportedLoad
	ErrInvalidOption        = core.ErrInvalidOption
	ErrDimensionTooLarge    = core.ErrDimensionTooLarge
	ErrCGORequired          = core.ErrCGORequired
	ErrUnsupportedOperation = core.ErrUnsupportedOperation
	// ErrCompareSizeMismatch reports that two images compared with Compare have
	// different dimensions.
	ErrCompareSizeMismatch = core.ErrCompareSizeMismatch
	// ErrMetadataTooLarge reports that a metadata value or block exceeds a
	// format-specific limit (for example a JPEG APP1 XMP segment, a PNG chunk
	// or the probe XMP size cap).
	ErrMetadataTooLarge = core.ErrMetadataTooLarge
)

// Error wraps an operation failure with the operation name and optional cause.
type Error = core.Error
