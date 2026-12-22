package engine

import (
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/native"
)

func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Transform applies the full decode-transform-encode pipeline to an opened
// image using opts and returns encoded bytes. The Image remains usable.
func (i *Image) Encode(opts core.Options) ([]byte, error) {
	source, err := i.native("encode")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	transformed, resolved, err := transformPipeline(source, i.format, opts)
	if err != nil {
		return nil, err
	}
	defer transformed.Unref()
	return encodeNative(transformed, i.format, resolved)
}

// Process is an alias for Encode kept for callers migrating from bimg.
func (i *Image) Process(opts core.Options) ([]byte, error) {
	return i.Encode(opts)
}

// Transform runs the decode/orientation/geometry/effects pipeline and returns
// a new lazily evaluated Image without encoding it.
func (i *Image) Transform(opts core.Options) (*Image, error) {
	source, err := i.native("transform")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	transformed, _, err := transformPipeline(source, i.format, opts)
	if err != nil {
		return nil, err
	}
	return newImage(transformed, i.format, i.loader), nil
}

type encoderFunc func(*native.Image, core.Options) ([]byte, error)

func encodingQuality(o core.Options) int {
	quality := o.Quality
	if quality < 1 {
		quality = defaultQuality
	}
	if quality > 100 {
		quality = 100
	}
	return quality
}

func encodingCompression(o core.Options) int {
	return clampInt(o.Compression, 0, 9)
}

func pngEffort(speed int) int {
	return clampInt(10-speed, 1, 10)
}

func webpEffort(speed int) int {
	if speed <= 0 {
		return -1
	}
	return clampInt(7-speed, 0, 6)
}

func avifEffort(speed int) int {
	// Preserve bimg's deprecated libvips "speed" mapping: speed 0 is the
	// slowest/highest-effort encode and speed 8 is the fastest.
	return clampInt(9-speed, 0, 9)
}

func jxlEffort(speed int) int {
	if speed <= 0 {
		return -1
	}
	return clampInt(11-speed, 1, 10)
}

// encoders is the format strategy registry. Each entry owns only the
// encoder-specific option mapping; pipeline preparation and capability checks
// stay in encodeNative.
var encoders = map[core.Format]encoderFunc{
	core.FormatJPEG: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveJPEG(encodingQuality(o), o.Interlace, o.StripMetadata)
	},
	core.FormatPNG: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SavePNG(encodingCompression(o), encodingQuality(o), o.Interlace, o.Palette, o.StripMetadata, pngEffort(o.Speed))
	},
	core.FormatWebP: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveWebP(encodingQuality(o), o.Lossless, o.StripMetadata, webpEffort(o.Speed))
	},
	core.FormatTIFF: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveTIFF(encodingQuality(o), o.StripMetadata)
	},
	core.FormatGIF: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveGIF(o.StripMetadata)
	},
	core.FormatHEIF: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveHEIF(encodingQuality(o), o.Lossless, o.StripMetadata)
	},
	core.FormatAVIF: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveAVIF(encodingQuality(o), o.Lossless, o.StripMetadata, avifEffort(o.Speed))
	},
	core.FormatJXL: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveJXL(encodingQuality(o), o.Lossless, o.StripMetadata, jxlEffort(o.Speed))
	},
	core.FormatQOI: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveQOI(o.StripMetadata)
	},
	core.FormatPPM: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SavePPM(o.StripMetadata)
	},
	core.FormatJP2: func(cur *native.Image, o core.Options) ([]byte, error) {
		return cur.SaveJP2K(encodingQuality(o), o.Lossless, o.StripMetadata)
	},
}

func encodeNative(img *native.Image, format core.Format, o core.Options) ([]byte, error) {
	o = applyDefaultOptions(o, format)
	if o.Type == core.FormatUnknown {
		return nil, core.NewError("encode", "output format is unknown", core.ErrUnsupportedSave)
	}
	if !IsSaveSupported(o.Type) {
		return nil, core.NewError("encode", "format "+o.Type.String()+" cannot be saved by this libvips build", core.ErrUnsupportedSave)
	}
	encoder, ok := encoders[o.Type]
	if !ok {
		return nil, core.NewError("encode", "format "+o.Type.String()+" cannot be saved by this libvips build", core.ErrUnsupportedSave)
	}
	if img == nil {
		return nil, core.NewError("encode", "", core.ErrClosed)
	}
	cur := img.Ref()
	if cur == nil {
		return nil, core.NewError("encode", "", core.ErrClosed)
	}
	defer func() { cur.Unref() }()
	swap := func(next *native.Image) {
		cur.Unref()
		cur = next
	}

	// Remove the ICC profile when requested, on a copy so the opened Image is
	// not mutated for later encodes.
	if o.NoProfile {
		copied, err := cur.Copy()
		if err != nil {
			return nil, err
		}
		swap(copied)
		cur.RemoveProfile()
	}

	// Convert to the requested interpretation when libvips supports it.
	if cur.ColourspaceSupported() {
		nativeInterp := interpretationToNative(o.Interpretation)
		if nativeInterp >= 0 {
			next, err := cur.Colourspace(nativeInterp)
			if err != nil {
				return nil, err
			}
			swap(next)
		}
	}

	if o.OutputICC != "" && o.InputICC != "" {
		next, err := cur.IccTransformExplicit(o.OutputICC, o.InputICC)
		if err != nil {
			return nil, err
		}
		swap(next)
	} else if o.OutputICC != "" && cur.HasProfile() {
		next, err := cur.IccTransformEmbedded(o.OutputICC)
		if err != nil {
			return nil, err
		}
		swap(next)
	}

	data, err := encoder(cur, o)
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "unsupported") || strings.Contains(msg, "not supported") {
			return nil, core.NewError("encode "+o.Type.String(), err.Error(), core.ErrUnsupportedSave)
		}
		return nil, err
	}
	if len(data) == 0 {
		return nil, core.NewError("encode "+o.Type.String(), "libvips returned empty output", nil)
	}
	return data, nil
}
