// Package raster implements the pure-Go pixel buffer and image operations
// used by the engine. It has no CGo and no external dependencies.
package raster

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// Image is an 8-bit interleaved pixel buffer. Bands is 1 (gray), 2 (gray +
// alpha), 3 (RGB) or 4 (RGBA). Alpha is unassociated, matching Go's
// image.NRGBA and libvips' default convention.
type Image struct {
	Width  int
	Height int
	Bands  int
	Pix    []uint8
}

// New allocates a zeroed image with the given dimensions and band count.
func New(width, height, bands int) *Image {
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	if bands < 1 {
		bands = 1
	}
	if bands > 4 {
		bands = 4
	}
	return &Image{Width: width, Height: height, Bands: bands, Pix: make([]uint8, width*height*bands)}
}

// Clone returns a deep copy of the image.
func (im *Image) Clone() *Image {
	if im == nil {
		return nil
	}
	out := &Image{Width: im.Width, Height: im.Height, Bands: im.Bands, Pix: make([]uint8, len(im.Pix))}
	copy(out.Pix, im.Pix)
	return out
}

// Bounds returns the image rectangle.
func (im *Image) Bounds() image.Rectangle {
	if im == nil {
		return image.Rectangle{}
	}
	return image.Rect(0, 0, im.Width, im.Height)
}

// HasAlpha reports whether the image has an alpha band.
func (im *Image) HasAlpha() bool {
	return im != nil && (im.Bands == 2 || im.Bands == 4)
}

// IsGray reports whether the image uses one colour band.
func (im *Image) IsGray() bool {
	return im != nil && (im.Bands == 1 || im.Bands == 2)
}

// AlphaIndex returns the alpha band index or -1 when absent.
func (im *Image) AlphaIndex() int {
	if !im.HasAlpha() {
		return -1
	}
	return im.Bands - 1
}

// ColorBands returns the number of colour bands (1 or 3).
func (im *Image) ColorBands() int {
	if im.IsGray() {
		return 1
	}
	return 3
}

// Offset returns the pixel offset for x, y.
func (im *Image) Offset(x, y int) int {
	return (y*im.Width + x) * im.Bands
}

// At returns the pixel slice at x, y. The slice aliases the image buffer.
func (im *Image) At(x, y int) []uint8 {
	offset := im.Offset(x, y)
	return im.Pix[offset : offset+im.Bands]
}

// InBounds reports whether x, y is inside the image.
func (im *Image) InBounds(x, y int) bool {
	return im != nil && x >= 0 && y >= 0 && x < im.Width && y < im.Height
}

// Fill sets every pixel to the given colour (alpha is used when present).
func (im *Image) Fill(c color.NRGBA) {
	if im == nil {
		return
	}
	for offset := 0; offset < len(im.Pix); offset += im.Bands {
		switch im.Bands {
		case 1:
			im.Pix[offset] = uint8((uint16(c.R) + uint16(c.G) + uint16(c.B)) / 3)
		case 2:
			im.Pix[offset] = uint8((uint16(c.R) + uint16(c.G) + uint16(c.B)) / 3)
			im.Pix[offset+1] = c.A
		case 3:
			im.Pix[offset] = c.R
			im.Pix[offset+1] = c.G
			im.Pix[offset+2] = c.B
		case 4:
			im.Pix[offset] = c.R
			im.Pix[offset+1] = c.G
			im.Pix[offset+2] = c.B
			im.Pix[offset+3] = c.A
		}
	}
}

// FromGoImage converts any Go image.Image into a raster image. Gray sources
// stay single-band; other sources keep an alpha band only when a pixel is
// transparent.
func FromGoImage(source image.Image) *Image {
	if source == nil {
		return nil
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil
	}
	switch typed := source.(type) {
	case *image.Gray:
		out := New(width, height, 1)
		for y := 0; y < height; y++ {
			sourceRow := typed.Pix[(bounds.Min.Y+y-typed.Rect.Min.Y)*typed.Stride+(bounds.Min.X-typed.Rect.Min.X):]
			copy(out.Pix[y*width:(y+1)*width], sourceRow[:width])
		}
		return out
	case *image.Gray16:
		out := New(width, height, 1)
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				value := typed.Gray16At(bounds.Min.X+x, bounds.Min.Y+y).Y
				out.Pix[y*width+x] = uint8(value >> 8)
			}
		}
		return out
	}
	target := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(target, target.Bounds(), source, bounds.Min, draw.Src)
	hasAlpha := false
	for index := 3; index < len(target.Pix); index += 4 {
		if target.Pix[index] != 255 {
			hasAlpha = true
			break
		}
	}
	bands := 3
	if hasAlpha {
		bands = 4
	}
	out := New(width, height, bands)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sourceOffset := y*target.Stride + x*4
			targetOffset := y*width*bands + x*bands
			out.Pix[targetOffset] = target.Pix[sourceOffset]
			out.Pix[targetOffset+1] = target.Pix[sourceOffset+1]
			out.Pix[targetOffset+2] = target.Pix[sourceOffset+2]
			if bands == 4 {
				out.Pix[targetOffset+3] = target.Pix[sourceOffset+3]
			}
		}
	}
	return out
}

// FromNRGBA converts packed non-premultiplied RGBA bytes.
func FromNRGBA(data []byte, width, height int) *Image {
	if width <= 0 || height <= 0 || len(data) < width*height*4 {
		return nil
	}
	out := New(width, height, 4)
	for y := 0; y < height; y++ {
		copy(out.Pix[y*width*4:(y+1)*width*4], data[y*width*4:(y+1)*width*4])
	}
	return out
}

// ToNRGBA expands the image to Go's *image.NRGBA.
func (im *Image) ToNRGBA() *image.NRGBA {
	if im == nil {
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, im.Width, im.Height))
	for y := 0; y < im.Height; y++ {
		for x := 0; x < im.Width; x++ {
			pixel := im.At(x, y)
			offset := y*out.Stride + x*4
			switch im.Bands {
			case 1:
				out.Pix[offset] = pixel[0]
				out.Pix[offset+1] = pixel[0]
				out.Pix[offset+2] = pixel[0]
				out.Pix[offset+3] = 255
			case 2:
				out.Pix[offset] = pixel[0]
				out.Pix[offset+1] = pixel[0]
				out.Pix[offset+2] = pixel[0]
				out.Pix[offset+3] = pixel[1]
			case 3:
				out.Pix[offset] = pixel[0]
				out.Pix[offset+1] = pixel[1]
				out.Pix[offset+2] = pixel[2]
				out.Pix[offset+3] = 255
			case 4:
				out.Pix[offset] = pixel[0]
				out.Pix[offset+1] = pixel[1]
				out.Pix[offset+2] = pixel[2]
				out.Pix[offset+3] = pixel[3]
			}
		}
	}
	return out
}

// ToGoImage returns a Go image.Image preserving gray images as *image.Gray
// and everything else as *image.NRGBA.
func (im *Image) ToGoImage() image.Image {
	if im == nil {
		return nil
	}
	if im.Bands == 1 {
		out := image.NewGray(image.Rect(0, 0, im.Width, im.Height))
		for y := 0; y < im.Height; y++ {
			copy(out.Pix[y*out.Stride:y*out.Stride+im.Width], im.Pix[y*im.Width:(y+1)*im.Width])
		}
		return out
	}
	return im.ToNRGBA()
}

// ToRGB returns a 3-band image, converting grayscale and dropping alpha.
func (im *Image) ToRGB() *Image {
	if im == nil {
		return nil
	}
	if im.Bands == 3 {
		return im.Clone()
	}
	out := New(im.Width, im.Height, 3)
	for y := 0; y < im.Height; y++ {
		for x := 0; x < im.Width; x++ {
			source := im.At(x, y)
			target := out.At(x, y)
			if im.Bands == 1 || im.Bands == 2 {
				target[0], target[1], target[2] = source[0], source[0], source[0]
			} else {
				target[0], target[1], target[2] = source[0], source[1], source[2]
			}
		}
	}
	return out
}

// ToRGBA returns a 4-band image with an opaque alpha channel added when
// needed.
func (im *Image) ToRGBA() *Image {
	if im == nil {
		return nil
	}
	if im.Bands == 4 {
		return im.Clone()
	}
	out := New(im.Width, im.Height, 4)
	for y := 0; y < im.Height; y++ {
		for x := 0; x < im.Width; x++ {
			source := im.At(x, y)
			target := out.At(x, y)
			switch im.Bands {
			case 1:
				target[0], target[1], target[2], target[3] = source[0], source[0], source[0], 255
			case 2:
				target[0], target[1], target[2], target[3] = source[0], source[0], source[0], source[1]
			case 3:
				target[0], target[1], target[2], target[3] = source[0], source[1], source[2], 255
			}
		}
	}
	return out
}

// ToColorBands returns 3 bands when opaque and 4 when alpha is present,
// expanding grayscale colour channels.
func (im *Image) ToColorBands() *Image {
	if im == nil {
		return nil
	}
	if im.Bands == 3 || im.Bands == 4 {
		return im.Clone()
	}
	bands := 3
	if im.HasAlpha() {
		bands = 4
	}
	out := New(im.Width, im.Height, bands)
	for y := 0; y < im.Height; y++ {
		for x := 0; x < im.Width; x++ {
			source := im.At(x, y)
			target := out.At(x, y)
			target[0], target[1], target[2] = source[0], source[0], source[0]
			if bands == 4 {
				target[3] = source[1]
			}
		}
	}
	return out
}

// AddAlpha appends an opaque alpha band when the image has none.
func (im *Image) AddAlpha() *Image {
	if im == nil {
		return nil
	}
	if im.HasAlpha() {
		return im.Clone()
	}
	out := New(im.Width, im.Height, im.Bands+1)
	for y := 0; y < im.Height; y++ {
		for x := 0; x < im.Width; x++ {
			source := im.At(x, y)
			target := out.At(x, y)
			copy(target, source)
			target[im.Bands] = 255
		}
	}
	return out
}

// Flatten composites alpha over the given background and returns a 3-band
// image (or 1-band for grayscale input).
func (im *Image) Flatten(background color.NRGBA) *Image {
	if im == nil || !im.HasAlpha() {
		return im.Clone()
	}
	if im.IsGray() {
		out := New(im.Width, im.Height, 1)
		bg := float64((uint16(background.R) + uint16(background.G) + uint16(background.B)) / 3)
		for y := 0; y < im.Height; y++ {
			for x := 0; x < im.Width; x++ {
				pixel := im.At(x, y)
				alpha := float64(pixel[1]) / 255
				out.Pix[y*out.Width+x] = clampByte(float64(pixel[0])*alpha + bg*(1-alpha))
			}
		}
		return out
	}
	out := New(im.Width, im.Height, 3)
	for y := 0; y < im.Height; y++ {
		for x := 0; x < im.Width; x++ {
			pixel := im.At(x, y)
			alpha := float64(pixel[3]) / 255
			target := out.At(x, y)
			target[0] = clampByte(float64(pixel[0])*alpha + float64(background.R)*(1-alpha))
			target[1] = clampByte(float64(pixel[1])*alpha + float64(background.G)*(1-alpha))
			target[2] = clampByte(float64(pixel[2])*alpha + float64(background.B)*(1-alpha))
		}
	}
	return out
}

// clampByte converts a float to a clamped uint8.
func clampByte(value float64) uint8 {
	if math.IsNaN(value) {
		return 0
	}
	if value <= 0 {
		return 0
	}
	if value >= 255 {
		return 255
	}
	return uint8(value + 0.5)
}

// clampInt bounds an integer.
func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

// clampFloat bounds a float.
func clampFloat(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
