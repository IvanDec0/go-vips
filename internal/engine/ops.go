package engine

import (
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/native"
)

func swapNative(current **native.Image, next *native.Image) {
	if *current != nil {
		(*current).Unref()
	}
	*current = next
}

func applyModulate(img *native.Image, brightness, saturation, hue float64) (*native.Image, error) {
	if brightness < 0 || saturation < 0 {
		return nil, core.NewError("modulate", "brightness and saturation cannot be negative", core.ErrInvalidOption)
	}
	if img == nil {
		return nil, core.NewError("modulate", "", core.ErrClosed)
	}
	if brightness == 1 && saturation == 1 && hue == 0 {
		return img.Ref(), nil
	}
	cur := img.Ref()
	if cur == nil {
		return nil, core.NewError("modulate", "", core.ErrClosed)
	}
	defer func() {
		if cur != nil {
			cur.Unref()
		}
	}()
	original := interpretationFromNative(cur.Interpretation())
	lch := native.InterpretationFromName("lch")
	if lch < 0 || !cur.ColourspaceSupported() {
		return nil, core.NewError("modulate", "LCh colourspace conversion is unavailable", core.ErrUnsupportedOperation)
	}
	converted, err := cur.Colourspace(lch)
	if err != nil {
		return nil, err
	}
	swapNative(&cur, converted)
	bands := cur.Bands()
	if bands < 3 {
		return nil, core.NewError("modulate", "LCh conversion produced fewer than three bands", nil)
	}
	a := make([]float64, bands)
	b := make([]float64, bands)
	for index := range a {
		a[index] = 1
	}
	a[0] = brightness
	a[1] = saturation
	b[2] = hue
	linear, err := cur.Linear(a, b)
	if err != nil {
		return nil, err
	}
	swapNative(&cur, linear)
	target := original
	if target == core.InterpretationUnspecified || target == core.InterpretationError ||
		target == core.InterpretationLCH || target == core.InterpretationRGB {
		target = core.InterpretationSRGB
	}
	targetNative := native.InterpretationFromName(target.String())
	if targetNative >= 0 && cur.ColourspaceSupported() {
		if restored, restoreErr := cur.Colourspace(targetNative); restoreErr == nil {
			swapNative(&cur, restored)
		} else if target != core.InterpretationSRGB {
			srgb := native.InterpretationFromName("srgb")
			if restored, srgbErr := cur.Colourspace(srgb); srgbErr == nil {
				swapNative(&cur, restored)
			} else {
				return nil, restoreErr
			}
		} else {
			return nil, restoreErr
		}
	}
	result := cur
	cur = nil
	return result, nil
}

// Modulate adjusts brightness, saturation and hue in the LCh colour space.
func (i *Image) Modulate(brightness, saturation, hue float64) (*Image, error) {
	source, err := i.native("modulate")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	out, err := applyModulate(source, brightness, saturation, hue)
	if err != nil {
		return nil, err
	}
	return newImage(out, i.format, i.loader), nil
}

// Equalize applies histogram equalisation.
func (i *Image) Equalize() (*Image, error) {
	source, err := i.native("equalize")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	out, err := source.HistEqual()
	if err != nil {
		return nil, err
	}
	return newImage(out, i.format, i.loader), nil
}

// Median applies a median filter with the given window size.
func (i *Image) Median(size int) (*Image, error) {
	if size <= 0 {
		return nil, core.NewError("median", "window size must be positive", core.ErrInvalidOption)
	}
	source, err := i.native("median")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	out, err := source.Median(size)
	if err != nil {
		return nil, err
	}
	return newImage(out, i.format, i.loader), nil
}

func blendModeToNative(mode core.BlendMode) (int, error) {
	switch mode {
	case core.BlendClear:
		return 0, nil
	case core.BlendSource:
		return 1, nil
	case core.BlendOver:
		return 2, nil
	case core.BlendIn:
		return 3, nil
	case core.BlendOut:
		return 4, nil
	case core.BlendAtop:
		return 5, nil
	case core.BlendDest:
		return 6, nil
	case core.BlendDestOver:
		return 7, nil
	case core.BlendDestIn:
		return 8, nil
	case core.BlendDestOut:
		return 9, nil
	case core.BlendDestAtop:
		return 10, nil
	case core.BlendXor:
		return 11, nil
	case core.BlendAdd:
		return 12, nil
	case core.BlendSaturate:
		return 13, nil
	case core.BlendMultiply:
		return 14, nil
	case core.BlendScreen:
		return 15, nil
	case core.BlendOverlay:
		return 16, nil
	case core.BlendDarken:
		return 17, nil
	case core.BlendLighten:
		return 18, nil
	case core.BlendColourDodge:
		return 19, nil
	case core.BlendColourBurn:
		return 20, nil
	case core.BlendHardLight:
		return 21, nil
	case core.BlendSoftLight:
		return 22, nil
	case core.BlendDifference:
		return 23, nil
	case core.BlendExclusion:
		return 24, nil
	case core.BlendHue:
		return 25, nil
	case core.BlendSaturation:
		return 26, nil
	case core.BlendColour:
		return 27, nil
	case core.BlendLuminosity:
		return 28, nil
	default:
		return 0, core.NewError("composite", "invalid blend mode", core.ErrInvalidOption)
	}
}

func normalizeOpacity(opacity float64) (float64, error) {
	if opacity == 0 {
		return 1, nil
	}
	if opacity < 0 || opacity > 1 {
		return 0, core.NewError("composite", "opacity must be between 0 and 1", core.ErrInvalidOption)
	}
	return opacity, nil
}

// Composite composites overlay over the receiver at x, y.
func (i *Image) Composite(overlay *Image, x, y int, opts core.CompositeOptions) (*Image, error) {
	opacity, err := normalizeOpacity(opts.Opacity)
	if err != nil {
		return nil, err
	}
	mode, err := blendModeToNative(opts.BlendMode)
	if err != nil {
		return nil, err
	}
	base, err := i.native("composite")
	if err != nil {
		return nil, err
	}
	defer base.Unref()
	over, err := overlay.native("composite")
	if err != nil {
		return nil, err
	}
	defer over.Unref()
	prepared := over.Ref()
	if prepared == nil {
		return nil, core.NewError("composite", "", core.ErrClosed)
	}
	defer func() {
		if prepared != nil {
			prepared.Unref()
		}
	}()
	needAlpha := prepared.HasAlpha() || base.HasAlpha() || opacity < 1
	if needAlpha && !prepared.HasAlpha() {
		added, addErr := prepared.AddAlpha()
		if addErr != nil {
			return nil, addErr
		}
		swapNative(&prepared, added)
	}
	if opacity < 1 {
		bands := prepared.Bands()
		if bands < 1 {
			return nil, core.NewError("composite", "overlay has no bands", core.ErrInvalidOption)
		}
		a := make([]float64, bands)
		b := make([]float64, bands)
		for index := range a {
			a[index] = 1
		}
		a[bands-1] = opacity
		scaled, scaleErr := prepared.Linear(a, b)
		if scaleErr != nil {
			return nil, scaleErr
		}
		swapNative(&prepared, scaled)
	}
	out, err := base.Composite(prepared, x, y, mode)
	if err != nil {
		return nil, err
	}
	return newImage(out, i.format, i.loader), nil
}

// CompositeGravity composites overlay over the receiver using a gravity
// position. GravitySmart is treated as centre placement.
func (i *Image) CompositeGravity(overlay *Image, gravity core.Gravity, opts core.CompositeOptions) (*Image, error) {
	baseWidth, baseHeight := i.Width(), i.Height()
	overlayWidth, overlayHeight := overlay.Width(), overlay.Height()
	x, y := 0, 0
	switch gravity {
	case core.GravityNorth:
		x = (baseWidth - overlayWidth) / 2
	case core.GravityEast:
		x = baseWidth - overlayWidth
		y = (baseHeight - overlayHeight) / 2
	case core.GravitySouth:
		x = (baseWidth - overlayWidth) / 2
		y = baseHeight - overlayHeight
	case core.GravityWest:
		y = (baseHeight - overlayHeight) / 2
	default:
		x = (baseWidth - overlayWidth) / 2
		y = (baseHeight - overlayHeight) / 2
	}
	return i.Composite(overlay, x, y, opts)
}

func normalizeJoinBands(base, other *native.Image) (*native.Image, *native.Image, error) {
	baseRef := base.Ref()
	otherRef := other.Ref()
	if baseRef == nil || otherRef == nil {
		if baseRef != nil {
			baseRef.Unref()
		}
		if otherRef != nil {
			otherRef.Unref()
		}
		return nil, nil, core.NewError("join", "", core.ErrClosed)
	}
	if baseRef.Bands() == otherRef.Bands() {
		return baseRef, otherRef, nil
	}
	convert := func(img *native.Image) (*native.Image, error) {
		if !img.ColourspaceSupported() {
			return img.Ref(), nil
		}
		srgb := native.InterpretationFromName("srgb")
		if srgb < 0 {
			return img.Ref(), nil
		}
		converted, err := img.Colourspace(srgb)
		if err != nil {
			return nil, err
		}
		return converted, nil
	}
	convertedBase, err := convert(baseRef)
	if err != nil {
		baseRef.Unref()
		otherRef.Unref()
		return nil, nil, err
	}
	swapNative(&baseRef, convertedBase)
	convertedOther, err := convert(otherRef)
	if err != nil {
		baseRef.Unref()
		otherRef.Unref()
		return nil, nil, err
	}
	swapNative(&otherRef, convertedOther)
	if baseRef.Bands() == otherRef.Bands() {
		return baseRef, otherRef, nil
	}
	if baseRef.Bands() == 3 && otherRef.Bands() == 4 {
		added, addErr := baseRef.AddAlpha()
		if addErr != nil {
			baseRef.Unref()
			otherRef.Unref()
			return nil, nil, addErr
		}
		swapNative(&baseRef, added)
	} else if baseRef.Bands() == 4 && otherRef.Bands() == 3 {
		added, addErr := otherRef.AddAlpha()
		if addErr != nil {
			baseRef.Unref()
			otherRef.Unref()
			return nil, nil, addErr
		}
		swapNative(&otherRef, added)
	}
	if baseRef.Bands() != otherRef.Bands() {
		baseRef.Unref()
		otherRef.Unref()
		return nil, nil, core.NewError("join", "images must have matching band counts after colourspace conversion", core.ErrInvalidOption)
	}
	return baseRef, otherRef, nil
}

// Join joins other to the receiver using opts.
func (i *Image) Join(other *Image, opts core.JoinOptions) (*Image, error) {
	if opts.Shim < 0 {
		return nil, core.NewError("join", "shim cannot be negative", core.ErrInvalidOption)
	}
	base, err := i.native("join")
	if err != nil {
		return nil, err
	}
	defer base.Unref()
	second, err := other.native("join")
	if err != nil {
		return nil, err
	}
	defer second.Unref()
	baseRef, otherRef, err := normalizeJoinBands(base, second)
	if err != nil {
		return nil, err
	}
	defer baseRef.Unref()
	defer otherRef.Unref()
	r, g, b := 0.0, 0.0, 0.0
	if opts.Background != nil {
		r, g, b = float64(opts.Background.R), float64(opts.Background.G), float64(opts.Background.B)
	}
	alpha := baseRef.HasAlpha() || otherRef.HasAlpha()
	out, err := baseRef.Join(otherRef, int(opts.Direction), boolToInt(opts.Expand), opts.Shim,
		int(opts.Align), r, g, b, alpha)
	if err != nil {
		return nil, err
	}
	return newImage(out, i.format, i.loader), nil
}

// TextImage renders text into a transparent RGBA image with the requested
// colour applied.
func TextImage(text string, opts core.TextOptions) (*Image, error) {
	if strings.TrimSpace(text) == "" {
		return nil, core.NewError("text", "text is empty", core.ErrInvalidOption)
	}
	if opts.Width < 0 || opts.Height < 0 || opts.DPI < 0 || opts.Spacing < 0 {
		return nil, core.NewError("text", "text dimensions, DPI and spacing cannot be negative", core.ErrInvalidOption)
	}
	if opts.Align < core.AlignLow || opts.Align > core.AlignHigh {
		return nil, core.NewError("text", "invalid align value", core.ErrInvalidOption)
	}
	if opts.Wrap < core.TextWrapWord || opts.Wrap > core.TextWrapNone {
		return nil, core.NewError("text", "invalid wrap value", core.ErrInvalidOption)
	}
	if !IsOperationSupported("text") {
		return nil, core.NewError("text", "text operation is not available in this libvips build", core.ErrUnsupportedOperation)
	}
	font := strings.TrimSpace(opts.Font)
	if font == "" {
		font = "sans 16"
	}
	dpi := opts.DPI
	if dpi == 0 {
		dpi = 72
	}
	nativeImg, err := native.Text(text, font, opts.Width, opts.Height, int(opts.Align),
		boolToInt(opts.Justify), dpi, opts.Spacing, true, int(opts.Wrap))
	if err != nil {
		return nil, err
	}
	if nativeImg.Bands() == 4 {
		a := []float64{0, 0, 0, 1}
		b := []float64{float64(opts.Color.R), float64(opts.Color.G), float64(opts.Color.B), 0}
		colored, colorErr := nativeImg.Linear(a, b)
		if colorErr != nil {
			nativeImg.Unref()
			return nil, colorErr
		}
		nativeImg.Unref()
		nativeImg = colored
	}
	return newImage(nativeImg, core.FormatPNG, "text"), nil
}

// DrawText renders text and composites it over the receiver at x, y.
func (i *Image) DrawText(text string, x, y int, opts core.TextOptions) (*Image, error) {
	textImage, err := TextImage(text, opts)
	if err != nil {
		return nil, err
	}
	defer textImage.Close()
	return i.Composite(textImage, x, y, core.CompositeOptions{BlendMode: core.BlendOver})
}
