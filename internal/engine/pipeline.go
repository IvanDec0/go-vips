package engine

import (
	"image/color"
	"math"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

const (
	defaultQuality     = 75
	defaultCompression = 6
)

func validateOptions(o core.Options) error {
	if o.Width < 0 || o.Height < 0 || o.AreaWidth < 0 || o.AreaHeight < 0 {
		return core.NewError("validate options", "dimensions cannot be negative", core.ErrInvalidOption)
	}
	if o.Quality < 0 || o.Quality > 100 {
		return core.NewError("validate options", "quality must be between 0 and 100", core.ErrInvalidOption)
	}
	if o.Compression < 0 || o.Compression > 9 {
		return core.NewError("validate options", "compression must be between 0 and 9", core.ErrInvalidOption)
	}
	if o.RotateDegrees < -360 || o.RotateDegrees > 360 {
		return core.NewError("validate options", "rotate degrees must be between -360 and 360", core.ErrInvalidOption)
	}
	if o.Rotate != 0 {
		normalized := int(o.Rotate) % 360
		if normalized < 0 {
			normalized += 360
		}
		if normalized%45 != 0 {
			return core.NewError("validate options", "rotate must be a multiple of 45 degrees", core.ErrInvalidOption)
		}
	}
	if o.Median < 0 {
		return core.NewError("validate options", "median size cannot be negative", core.ErrInvalidOption)
	}
	if o.Modulate != nil && (o.Modulate.Brightness < 0 || o.Modulate.Saturation < 0) {
		return core.NewError("validate options", "modulate brightness and saturation cannot be negative", core.ErrInvalidOption)
	}
	limit := maxDimensionLimit()
	if limit > 0 {
		for name, value := range map[string]int{
			"width": o.Width, "height": o.Height,
			"areaWidth": o.AreaWidth, "areaHeight": o.AreaHeight,
		} {
			if value > limit {
				return core.NewError("validate options", name+" exceeds configured maximum dimension", core.ErrDimensionTooLarge)
			}
		}
	}
	return nil
}

func applyDefaultOptions(o core.Options, format core.Format) core.Options {
	if o.Quality == 0 {
		o.Quality = defaultQuality
	}
	if o.Compression == 0 {
		o.Compression = defaultCompression
	}
	if o.Type == core.FormatUnknown {
		o.Type = format
	}
	if o.Interpretation == core.InterpretationUnspecified {
		o.Interpretation = core.InterpretationSRGB
	}
	if o.Palette && o.Speed == 0 {
		o.Speed = 3
	}
	return o
}

func rotationForOrientation(orientation int) (rotate int, flip bool) {
	switch orientation {
	case 2:
		return 0, true
	case 3:
		return 180, false
	case 4:
		return 180, true
	case 5:
		return 90, true
	case 6:
		return 90, false
	case 7:
		return 270, true
	case 8:
		return 270, false
	default:
		return 0, false
	}
}

func roundFloat(value float64) int {
	if value < 0 {
		return int(math.Ceil(value - 0.5))
	}
	return int(math.Floor(value + 0.5))
}

func cropOffsets(inWidth, inHeight, outWidth, outHeight int, gravity core.Gravity) (int, int) {
	left, top := 0, 0
	switch gravity {
	case core.GravityNorth:
		left = (inWidth - outWidth + 1) / 2
	case core.GravityEast:
		left = inWidth - outWidth
		top = (inHeight - outHeight + 1) / 2
	case core.GravitySouth:
		left = (inWidth - outWidth + 1) / 2
		top = inHeight - outHeight
	case core.GravityWest:
		top = (inHeight - outHeight + 1) / 2
	default:
		left = (inWidth - outWidth + 1) / 2
		top = (inHeight - outHeight + 1) / 2
	}
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	return left, top
}

func targetSize(inWidth, inHeight int, o core.Options) (int, int) {
	width, height := o.Width, o.Height
	if o.Force {
		if width <= 0 && height > 0 {
			width = roundFloat(float64(inWidth) * float64(height) / float64(inHeight))
		}
		if height <= 0 && width > 0 {
			height = roundFloat(float64(inHeight) * float64(width) / float64(inWidth))
		}
		if width <= 0 {
			width = inWidth
		}
		if height <= 0 {
			height = inHeight
		}
		return maxInt(width, 1), maxInt(height, 1)
	}
	if width > 0 && height > 0 {
		scale := math.Min(float64(width)/float64(inWidth), float64(height)/float64(inHeight))
		if !o.Enlarge && scale > 1 {
			scale = 1
		}
		return maxInt(roundFloat(float64(inWidth)*scale), 1), maxInt(roundFloat(float64(inHeight)*scale), 1)
	}
	if width > 0 {
		scale := float64(width) / float64(inWidth)
		if !o.Enlarge && scale > 1 {
			scale = 1
		}
		return maxInt(roundFloat(float64(inWidth)*scale), 1), maxInt(roundFloat(float64(inHeight)*scale), 1)
	}
	if height > 0 {
		scale := float64(height) / float64(inHeight)
		if !o.Enlarge && scale > 1 {
			scale = 1
		}
		return maxInt(roundFloat(float64(inWidth)*scale), 1), maxInt(roundFloat(float64(inHeight)*scale), 1)
	}
	return inWidth, inHeight
}

func applyGeometry(img *raster.Image, o core.Options) (*raster.Image, error) {
	if img == nil {
		return nil, core.NewError("geometry", "", core.ErrClosed)
	}
	background := core.ColorBlack
	if o.Background != nil {
		background = *o.Background
	}
	bgColor := colorFromCore(background)
	if o.Trim {
		left, top, width, height := raster.TrimBounds(img, bgColor, o.Threshold)
		if width <= 0 || height <= 0 {
			return nil, core.NewError("trim", "trimmed area is empty", core.ErrInvalidOption)
		}
		img = raster.ExtractArea(img, left, top, width, height)
		if img == nil {
			return nil, core.NewError("trim", "trimmed area is empty", core.ErrInvalidOption)
		}
	}
	if o.Top != 0 || o.Left != 0 || o.AreaWidth != 0 || o.AreaHeight != 0 {
		width := o.AreaWidth
		height := o.AreaHeight
		if width == 0 {
			width = o.Width
		}
		if height == 0 {
			height = o.Height
		}
		if width <= 0 || height <= 0 {
			return nil, core.NewError("extract area", "extract area width/height params are required", core.ErrInvalidOption)
		}
		extracted := raster.ExtractArea(img, o.Left, o.Top, width, height)
		if extracted == nil {
			return nil, core.NewError("extract area", "extract area is empty", core.ErrInvalidOption)
		}
		return extracted, nil
	}
	if o.Zoom != 0 {
		zoomed := raster.Zoom(img, o.Zoom+1)
		if zoomed == nil {
			return nil, core.NewError("zoom", "zoom factor must be positive", core.ErrInvalidOption)
		}
		img = zoomed
	}
	if (o.Gravity == core.GravitySmart || o.SmartCrop) && o.Width > 0 && o.Height > 0 {
		if img.Width >= o.Width && img.Height >= o.Height {
			return raster.SmartCrop(img, o.Width, o.Height), nil
		}
		return raster.Resize(img, o.Width, o.Height, o.Interpolator), nil
	}
	if o.Width <= 0 && o.Height <= 0 {
		return img, nil
	}
	if o.Crop && o.Width > 0 && o.Height > 0 {
		if !o.Enlarge && img.Width <= o.Width && img.Height <= o.Height {
			return img, nil
		}
		scale := math.Max(float64(o.Width)/float64(img.Width), float64(o.Height)/float64(img.Height))
		if !o.Enlarge && scale > 1 {
			scale = 1
		}
		resizedWidth := maxInt(roundFloat(float64(img.Width)*scale), 1)
		resizedHeight := maxInt(roundFloat(float64(img.Height)*scale), 1)
		resized := raster.Resize(img, resizedWidth, resizedHeight, o.Interpolator)
		left, top := cropOffsets(resized.Width, resized.Height, o.Width, o.Height, o.Gravity)
		cropped := raster.ExtractArea(resized, left, top, minInt(o.Width, resized.Width), minInt(o.Height, resized.Height))
		if cropped == nil {
			return nil, core.NewError("crop", "crop area is empty", core.ErrInvalidOption)
		}
		return cropped, nil
	}
	if o.Embed && o.Width > 0 && o.Height > 0 {
		scale := math.Min(float64(o.Width)/float64(img.Width), float64(o.Height)/float64(img.Height))
		if !o.Enlarge && scale > 1 {
			scale = 1
		}
		resizedWidth := maxInt(roundFloat(float64(img.Width)*scale), 1)
		resizedHeight := maxInt(roundFloat(float64(img.Height)*scale), 1)
		resized := img
		if resizedWidth != img.Width || resizedHeight != img.Height {
			resized = raster.Resize(img, resizedWidth, resizedHeight, o.Interpolator)
		}
		left := (o.Width - resized.Width) / 2
		top := (o.Height - resized.Height) / 2
		embedded := raster.Embed(resized, left, top, o.Width, o.Height, o.Extend, bgColor)
		if embedded == nil {
			return nil, core.NewError("embed", "embed failed", core.ErrInvalidOption)
		}
		return embedded, nil
	}
	width, height := targetSize(img.Width, img.Height, o)
	if width == img.Width && height == img.Height {
		return img, nil
	}
	return raster.Resize(img, width, height, o.Interpolator), nil
}

func colorFromCore(value core.Color) color.NRGBA {
	return color.NRGBA{R: value.R, G: value.G, B: value.B, A: 255}
}

func applyEffects(img *raster.Image, o core.Options) (*raster.Image, error) {
	if o.GaussianBlur.Sigma > 0 || o.GaussianBlur.MinAmpl > 0 {
		sigma := o.GaussianBlur.Sigma
		if sigma <= 0 {
			sigma = 1
		}
		img = raster.GaussBlur(img, sigma, o.GaussianBlur.MinAmpl)
	}
	if (o.Sharpen.Radius > 0 && o.Sharpen.Y2 > 0) || o.Sharpen.Y3 > 0 {
		img = raster.Sharpen(img, o.Sharpen)
	}
	if o.Invert {
		img = raster.Invert(img)
	}
	if o.Normalize {
		img = raster.Normalize(img)
	}
	if o.Equalize {
		img = raster.Equalize(img)
	}
	if o.Median > 0 {
		medianed := raster.Median(img, o.Median)
		if medianed == nil {
			return nil, core.NewError("median", "median filter failed", core.ErrInvalidOption)
		}
		img = medianed
	}
	if o.Modulate != nil {
		img = raster.Modulate(img, o.Modulate.Brightness, o.Modulate.Saturation, o.Modulate.Hue)
	}
	if o.Background != nil && img.HasAlpha() {
		img = img.Flatten(colorFromCore(*o.Background))
	}
	if o.Gamma > 0 {
		img = raster.Gamma(img, o.Gamma)
	}
	if o.Brightness != 0 {
		img = raster.Linear(img, []float64{1}, []float64{o.Brightness})
	}
	if o.Contrast > 0 && o.Contrast != 1 {
		img = raster.Linear(img, []float64{o.Contrast}, []float64{0})
	}
	if o.Interpretation != core.InterpretationUnspecified && o.Interpretation != core.InterpretationSRGB && o.Interpretation != core.InterpretationRGB {
		converted := raster.Colourspace(img, o.Interpretation)
		if converted == nil {
			return nil, core.NewError("colourspace", "interpretation conversion is not supported", core.ErrUnsupportedOperation)
		}
		img = converted
	}
	return img, nil
}

// transformPipeline runs the orientation/geometry/effects pipeline and returns
// a new raster image. The source is never mutated.
func transformPipeline(source *raster.Image, orientation int, format core.Format, opts core.Options) (*raster.Image, core.Options, error) {
	if err := validateOptions(opts); err != nil {
		return nil, opts, err
	}
	o := applyDefaultOptions(opts, format)
	if source == nil {
		return nil, o, core.NewError("transform", "", core.ErrClosed)
	}
	if o.InputICC != "" || o.OutputICC != "" {
		return nil, o, core.NewError("transform", "ICC transforms are not supported by the pure-Go engine", core.ErrUnsupportedOperation)
	}
	img := source.Clone()
	rotate := int(o.Rotate)
	flip := o.Flip
	flop := o.Flop
	if !o.NoAutoRotate && rotate == 0 && o.RotateDegrees == 0 {
		autoRotate, autoFlip := rotationForOrientation(orientation)
		if autoFlip {
			flip = true
		}
		if autoRotate > 0 {
			rotate = autoRotate
		}
	}
	if rotate != 0 {
		img = raster.Rotate(img, rotate)
	}
	if o.RotateDegrees != 0 {
		img = raster.RotateDegrees(img, o.RotateDegrees)
	}
	if flip {
		img = raster.Flip(img, core.DirectionHorizontal)
	}
	if flop {
		img = raster.Flip(img, core.DirectionVertical)
	}
	var err error
	img, err = applyGeometry(img, o)
	if err != nil {
		return nil, o, err
	}
	img, err = applyEffects(img, o)
	if err != nil {
		return nil, o, err
	}
	if o.Interpretation != core.InterpretationUnspecified {
		o.Interpretation = core.InterpretationUnspecified
	}
	return img, o, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
