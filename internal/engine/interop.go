package engine

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/native"
)

const bandFormatUchar = 0

// OpenGoImage converts a Go image.Image into a libvips image. The pixel data
// is copied into native memory; PNG is the default output format when the
// resulting handle is encoded without an explicit Options.Type.
func OpenGoImage(source image.Image) (*Image, error) {
	if source == nil {
		return nil, core.NewError("open go image", "image is nil", core.ErrInvalidOption)
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, core.NewError("open go image", "image has empty bounds", core.ErrInvalidOption)
	}
	target := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(target, target.Bounds(), source, bounds.Min, draw.Src)
	nativeImg, err := native.ImageFromRGBA(target.Pix, width, height)
	if err != nil {
		return nil, err
	}
	return newImage(nativeImg, core.FormatPNG, "go-image"), nil
}

// EncodeGoImage converts a Go image.Image and encodes it with opts. When
// opts.Type is zero, PNG is used.
func EncodeGoImage(source image.Image, opts core.Options) ([]byte, error) {
	if opts.Type == core.FormatUnknown {
		opts.Type = core.FormatPNG
	}
	handle, err := OpenGoImage(source)
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	return handle.Encode(opts)
}

// Decode decodes bytes, applies the transform options and returns a Go
// image.Image in 8-bit sRGB space.
func Decode(data []byte, opts core.Options, loadOpts ...core.LoadOption) (image.Image, error) {
	handle, err := OpenBuffer(data, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	transformed, err := handle.Transform(opts)
	if err != nil {
		return nil, err
	}
	defer transformed.Close()
	return transformed.ToGoImage()
}

func goImageFallback(img *native.Image) (image.Image, error) {
	data, err := encodeNative(img, core.FormatPNG, core.Options{Type: core.FormatPNG})
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}

// ToGoImage converts the image into an 8-bit sRGB Go image.Image without an
// encode round-trip for 8-bit inputs. Other bit depths and uncommon colour
// spaces fall back to a PNG encode/decode.
func (i *Image) ToGoImage() (image.Image, error) {
	source, err := i.native("to go image")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	prepared := source.Ref()
	if prepared == nil {
		return nil, core.NewError("to go image", "", core.ErrClosed)
	}
	defer func() {
		if prepared != nil {
			prepared.Unref()
		}
	}()
	if prepared.BandFormat() != bandFormatUchar {
		return goImageFallback(prepared)
	}
	interpretation := interpretationFromNative(prepared.Interpretation())
	if interpretation != core.InterpretationSRGB && interpretation != core.InterpretationBW {
		if prepared.ColourspaceSupported() {
			srgb := native.InterpretationFromName("srgb")
			if srgb >= 0 {
				converted, convertErr := prepared.Colourspace(srgb)
				if convertErr == nil {
					swapNative(&prepared, converted)
					interpretation = core.InterpretationSRGB
				}
			}
		}
	}
	if prepared.BandFormat() != bandFormatUchar {
		return goImageFallback(prepared)
	}
	if interpretation != core.InterpretationSRGB && interpretation != core.InterpretationBW {
		return goImageFallback(prepared)
	}
	bands := prepared.Bands()
	if bands < 1 || bands > 4 {
		return goImageFallback(prepared)
	}
	width, height := prepared.Width(), prepared.Height()
	if width <= 0 || height <= 0 {
		return nil, core.NewError("to go image", "image has empty dimensions", nil)
	}
	pixels, err := prepared.WriteMemory()
	if err != nil {
		return nil, err
	}
	if len(pixels) < width*height*bands {
		return nil, core.NewError("to go image", "pixel buffer is smaller than expected", nil)
	}
	switch bands {
	case 1:
		out := image.NewGray(image.Rect(0, 0, width, height))
		copy(out.Pix, pixels[:width*height])
		return out, nil
	case 2:
		out := image.NewNRGBA(image.Rect(0, 0, width, height))
		for index := 0; index < width*height; index++ {
			gray := pixels[index*2]
			alpha := pixels[index*2+1]
			offset := index * 4
			out.Pix[offset] = gray
			out.Pix[offset+1] = gray
			out.Pix[offset+2] = gray
			out.Pix[offset+3] = alpha
		}
		return out, nil
	case 3:
		out := image.NewRGBA(image.Rect(0, 0, width, height))
		for index := 0; index < width*height; index++ {
			sourceOffset := index * 3
			targetOffset := index * 4
			out.Pix[targetOffset] = pixels[sourceOffset]
			out.Pix[targetOffset+1] = pixels[sourceOffset+1]
			out.Pix[targetOffset+2] = pixels[sourceOffset+2]
			out.Pix[targetOffset+3] = 255
		}
		return out, nil
	default:
		out := image.NewNRGBA(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			copy(out.Pix[y*out.Stride:y*out.Stride+width*4], pixels[y*width*4:(y+1)*width*4])
		}
		return out, nil
	}
}
