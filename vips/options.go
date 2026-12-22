package vips

import "github.com/IvanDec0/go-vips/internal/core"

// WithAccess sets the loader access mode. It is accepted for API compatibility.
func WithAccess(mode AccessMode) LoadOption { return core.WithAccess(mode) }

// WithFailOn sets how strictly truncated or corrupt input is reported. It is accepted for API compatibility.
func WithFailOn(mode FailOn) LoadOption { return core.WithFailOn(mode) }

// WithShrinkOnLoad asks the decoder to shrink the image by the given factor.
func WithShrinkOnLoad(shrink int) LoadOption { return core.WithShrinkOnLoad(shrink) }

// WithPage loads a specific 1-based page of a multi-page document.
func WithPage(page int) LoadOption { return core.WithPage(page) }

// WithLoaderOptions passes a loader option string such as
// "shrink=2,page=1". The pure-Go loader understands shrink and page.
func WithLoaderOptions(optionString string) LoadOption {
	return core.WithLoaderOptions(optionString)
}

// WithWidth returns a copy of o with the target width set.
func (o Options) WithWidth(width int) Options { o.Width = width; return o }

// WithHeight returns a copy of o with the target height set.
func (o Options) WithHeight(height int) Options { o.Height = height; return o }

// WithSize returns a copy of o with the target width and height set.
func (o Options) WithSize(width, height int) Options {
	o.Width = width
	o.Height = height
	return o
}

// WithArea returns a copy of o with the extraction area set.
func (o Options) WithArea(left, top, width, height int) Options {
	o.Left = left
	o.Top = top
	o.AreaWidth = width
	o.AreaHeight = height
	return o
}

// WithCrop returns a copy of o with cover cropping enabled or disabled.
func (o Options) WithCrop(crop bool) Options { o.Crop = crop; return o }

// WithGravity returns a copy of o with the crop gravity set.
func (o Options) WithGravity(gravity Gravity) Options { o.Gravity = gravity; return o }

// WithEnlarge returns a copy of o with upscaling enabled or disabled.
func (o Options) WithEnlarge(enlarge bool) Options { o.Enlarge = enlarge; return o }

// WithEmbed returns a copy of o with embed enabled or disabled.
func (o Options) WithEmbed(embed bool) Options { o.Embed = embed; return o }

// WithExtend returns a copy of o with the extend mode set.
func (o Options) WithExtend(extend Extend) Options { o.Extend = extend; return o }

// WithBackground returns a copy of o with the background colour set.
func (o Options) WithBackground(color Color) Options {
	o.Background = &color
	return o
}

// WithTrim returns a copy of o with background trimming enabled or disabled.
func (o Options) WithTrim(trim bool) Options { o.Trim = trim; return o }

// WithThreshold returns a copy of o with the trim threshold set.
func (o Options) WithThreshold(threshold float64) Options { o.Threshold = threshold; return o }

// WithFlip returns a copy of o with left-right mirroring toggled.
func (o Options) WithFlip(flip bool) Options { o.Flip = flip; return o }

// WithFlop returns a copy of o with top-bottom mirroring toggled.
func (o Options) WithFlop(flop bool) Options { o.Flop = flop; return o }

// WithRotate returns a copy of o with the rotation angle set.
func (o Options) WithRotate(angle Angle) Options { o.Rotate = angle; return o }

// WithRotateDegrees returns a copy of o with the arbitrary rotation set.
func (o Options) WithRotateDegrees(degrees float64) Options {
	o.RotateDegrees = degrees
	return o
}

// WithInterpolator returns a copy of o with the resampling kernel set.
func (o Options) WithInterpolator(interpolator Interpolator) Options {
	o.Interpolator = interpolator
	return o
}

// WithForce returns a copy of o with forced exact dimensions toggled.
func (o Options) WithForce(force bool) Options { o.Force = force; return o }

// WithNoAutoRotate returns a copy of o with EXIF auto-rotation disabled.
func (o Options) WithNoAutoRotate(disabled bool) Options {
	o.NoAutoRotate = disabled
	return o
}

// WithNoProfile returns a copy of o with ICC profile removal toggled.
func (o Options) WithNoProfile(remove bool) Options { o.NoProfile = remove; return o }

// WithStripMetadata returns a copy of o with metadata stripping toggled.
func (o Options) WithStripMetadata(strip bool) Options {
	o.StripMetadata = strip
	return o
}

// WithInterpretation returns a copy of o with the output colour
// interpretation set.
func (o Options) WithInterpretation(interpretation Interpretation) Options {
	o.Interpretation = interpretation
	return o
}

// WithICCProfiles returns a copy of o with explicit input/output ICC profile
// paths set.
func (o Options) WithICCProfiles(input, output string) Options {
	o.InputICC = input
	o.OutputICC = output
	return o
}

// WithGaussianBlur returns a copy of o with Gaussian blur settings applied.
func (o Options) WithGaussianBlur(blur GaussianBlur) Options {
	o.GaussianBlur = blur
	return o
}

// WithSharpen returns a copy of o with sharpen settings applied.
func (o Options) WithSharpen(sharpen Sharpen) Options { o.Sharpen = sharpen; return o }

// WithGamma returns a copy of o with gamma correction set.
func (o Options) WithGamma(exponent float64) Options { o.Gamma = exponent; return o }

// WithBrightness returns a copy of o with linear brightness offset set.
func (o Options) WithBrightness(offset float64) Options { o.Brightness = offset; return o }

// WithContrast returns a copy of o with contrast multiplier set.
func (o Options) WithContrast(contrast float64) Options { o.Contrast = contrast; return o }

// WithInvert returns a copy of o with inversion toggled.
func (o Options) WithInvert(invert bool) Options { o.Invert = invert; return o }

// WithNormalize returns a copy of o with histogram normalization toggled.
func (o Options) WithNormalize(normalize bool) Options { o.Normalize = normalize; return o }

// WithEqualize returns a copy of o with histogram equalisation toggled.
func (o Options) WithEqualize(equalize bool) Options { o.Equalize = equalize; return o }

// WithMedian returns a copy of o with median filter window size set.
func (o Options) WithMedian(size int) Options { o.Median = size; return o }

// WithModulate returns a copy of o with LCh modulation applied.
func (o Options) WithModulate(modulate Modulate) Options {
	o.Modulate = &modulate
	return o
}

// WithType returns a copy of o with the output format set.
func (o Options) WithType(format Format) Options { o.Type = format; return o }

// WithQuality returns a copy of o with the encoder quality set.
func (o Options) WithQuality(quality int) Options { o.Quality = quality; return o }

// WithCompression returns a copy of o with the encoder compression set.
func (o Options) WithCompression(compression int) Options {
	o.Compression = compression
	return o
}

// WithSpeed returns a copy of o with the encoder speed/effort set.
func (o Options) WithSpeed(speed int) Options { o.Speed = speed; return o }

// WithInterlace returns a copy of o with encoder interlacing toggled.
func (o Options) WithInterlace(interlace bool) Options { o.Interlace = interlace; return o }

// WithLossless returns a copy of o with lossless encoding toggled.
func (o Options) WithLossless(lossless bool) Options { o.Lossless = lossless; return o }

// WithPalette returns a copy of o with palette quantisation toggled.
func (o Options) WithPalette(palette bool) Options { o.Palette = palette; return o }
