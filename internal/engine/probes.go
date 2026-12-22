package engine

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

// FormatCapabilities reports whether the pure-Go codecs can load and save the
// format.
func FormatCapabilities(f core.Format) (load bool, save bool) {
	return codec.IsLoadSupported(f), codec.IsSaveSupported(f)
}

// IsLoadSupported reports whether the pure-Go codec can decode the format.
func IsLoadSupported(f core.Format) bool { return codec.IsLoadSupported(f) }

// IsSaveSupported reports whether the pure-Go codec can encode the format.
func IsSaveSupported(f core.Format) bool { return codec.IsSaveSupported(f) }

// SupportedFormats returns formats loadable by the pure-Go engine.
func SupportedFormats() []core.Format { return codec.SupportedFormats() }

var supportedOperations = map[string]bool{
	"autorot":      true,
	"resize":       true,
	"thumbnail":    true,
	"smartcrop":    true,
	"rot":          true,
	"rotate":       true,
	"flip":         true,
	"extract_area": true,
	"embed":        true,
	"find_trim":    true,
	"flatten":      true,
	"gaussblur":    true,
	"sharpen":      true,
	"gamma":        true,
	"linear":       true,
	"invert":       true,
	"hist_norm":    true,
	"hist_equal":   true,
	"rank":         true,
	"composite2":   true,
	"join":         true,
	"text":         true,
	"colourspace":  true,
}

// IsOperationSupported reports whether the pure-Go engine implements the named
// operation.
func IsOperationSupported(nickname string) bool {
	return supportedOperations[nickname]
}

func tinyPNGImage() *raster.Image {
	canvas := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: 40, G: 120, B: 200, A: 255})
		}
	}
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, canvas)
	decoded, err := codec.Decode(buffer.Bytes())
	if err != nil || decoded == nil {
		return nil
	}
	return decoded.Image
}

// TrySaveSupport performs a tiny real encode to confirm the format works end
// to end.
func TrySaveSupport(f core.Format) bool {
	if !IsSaveSupported(f) {
		return false
	}
	img := tinyPNGImage()
	if img == nil {
		return false
	}
	data, err := codec.Encode(img, f, core.Options{Type: f, Quality: 50, Speed: 8, StripMetadata: true})
	return err == nil && len(data) > 0
}
