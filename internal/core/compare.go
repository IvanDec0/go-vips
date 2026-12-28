package core

// CompareOptions controls pixel thresholding and the optional diff image
// produced by Compare.
//
// The zero value is usable: Threshold 0 counts any differing RGB channel as a
// changed pixel, ComputeDiff is false (no diff image is allocated) and all nil
// colour pointers select their documented defaults.
type CompareOptions struct {
	// Threshold is the largest per-channel absolute difference (0-255) still
	// treated as equal. A pixel is changed when any compared RGB channel differs
	// by more than Threshold. Values outside 0-255 return ErrInvalidOption.
	Threshold int
	// ComputeDiff requests an RGBA diff image in CompareResult.Diff.
	ComputeDiff bool
	// AlphaBackground is the colour transparent pixels are composited over
	// before comparison. Nil defaults to white (255, 255, 255).
	AlphaBackground *Color
	// DiffColor is the RGB colour used for changed pixels in the diff image.
	// Nil defaults to red (255, 0, 0); changed pixels are always opaque.
	DiffColor *Color
	// DiffBackground is the RGB colour used for unchanged pixels in the diff
	// image. Nil leaves unchanged pixels fully transparent.
	DiffBackground *Color
}
