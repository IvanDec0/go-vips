package vips

import (
	"image"
	"io"

	"github.com/IvanDec0/go-vips/internal/core"
)

// Pipeline is a fluent image processing chain with delayed errors. Each
// operation returns the same Pipeline; the first failure is retained and
// returned by Err, Encode or any terminal call. Pipeline owns its current
// Image, replaces it as operations run and releases it with Close. A Pipeline
// is not safe for concurrent use.
type Pipeline struct {
	img *Image
	err error
}

// NewPipeline opens an image from an encoded buffer and returns a Pipeline.
func NewPipeline(data []byte, opts ...LoadOption) *Pipeline {
	img, err := OpenBuffer(data, opts...)
	return &Pipeline{img: img, err: err}
}

// NewPipelineFromFile opens a lazy image from path and returns a Pipeline.
func NewPipelineFromFile(path string, opts ...LoadOption) *Pipeline {
	img, err := OpenFile(path, opts...)
	return &Pipeline{img: img, err: err}
}

// NewPipelineFromReader reads r into memory and returns a Pipeline.
func NewPipelineFromReader(r io.Reader, opts ...LoadOption) *Pipeline {
	img, err := OpenReader(r, opts...)
	return &Pipeline{img: img, err: err}
}

// NewPipelineFromGoImage converts a Go image.Image and returns a Pipeline.
func NewPipelineFromGoImage(source image.Image) *Pipeline {
	img, err := OpenGoImage(source)
	return &Pipeline{img: img, err: err}
}

// NewPipelineFromImage wraps an existing Image in a Pipeline. The pipeline
// takes ownership of img and closes it on Close or when an operation replaces
// it; do not close img separately while the pipeline is alive.
func NewPipelineFromImage(img *Image) *Pipeline {
	if img == nil {
		return &Pipeline{err: core.NewError("pipeline", "", core.ErrClosed)}
	}
	return &Pipeline{img: img}
}

func (p *Pipeline) apply(next *Image, err error) *Pipeline {
	if p == nil {
		return nil
	}
	if p.err != nil {
		if next != nil {
			_ = next.Close()
		}
		return p
	}
	if err != nil {
		p.err = err
		if next != nil {
			_ = next.Close()
		}
		if p.img != nil {
			_ = p.img.Close()
			p.img = nil
		}
		return p
	}
	if p.img != nil {
		_ = p.img.Close()
	}
	p.img = next
	if p.img == nil {
		p.err = core.NewError("pipeline", "operation returned no image", nil)
	}
	return p
}

// Err returns the first error recorded by the pipeline.
func (p *Pipeline) Err() error {
	if p == nil {
		return core.NewError("pipeline", "pipeline is nil", core.ErrInvalidOption)
	}
	return p.err
}

// Image returns the current image handle, or nil after an error or Close. The
// returned image is owned by the pipeline; do not close it separately.
func (p *Pipeline) Image() *Image {
	if p == nil {
		return nil
	}
	return p.img
}

// Close releases the current image handle. It is safe to call more than once.
func (p *Pipeline) Close() error {
	if p == nil {
		return nil
	}
	var err error
	if p.img != nil {
		err = p.img.Close()
		p.img = nil
	}
	return err
}

// Clone returns an independent pipeline sharing the current image pixels.
func (p *Pipeline) Clone() *Pipeline {
	if p == nil {
		return nil
	}
	if p.err != nil {
		return &Pipeline{err: p.err}
	}
	if p.img == nil {
		return &Pipeline{err: core.NewError("pipeline", "", core.ErrClosed)}
	}
	cloned, err := p.img.Clone()
	return &Pipeline{img: cloned, err: err}
}

// Transform applies the full Options pipeline and replaces the current image.
func (p *Pipeline) Transform(opts Options) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.Transform(opts)
	return p.apply(next, err)
}

// Resize scales the image to fit width x height while preserving aspect ratio.
func (p *Pipeline) Resize(width, height int) *Pipeline {
	return p.Transform(Options{Width: width, Height: height})
}

// Crop extracts a rectangle from the image.
func (p *Pipeline) Crop(left, top, width, height int) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.ExtractArea(left, top, width, height)
	return p.apply(next, err)
}

// SmartCrop crops the image to width x height using a gradient-energy
// saliency map.
func (p *Pipeline) SmartCrop(width, height int) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.SmartCrop(width, height)
	return p.apply(next, err)
}

// Rotate rotates the image by a multiple of 45 degrees.
func (p *Pipeline) Rotate(angle Angle) *Pipeline {
	return p.Transform(Options{Rotate: angle})
}

// RotateDegrees rotates the image by an arbitrary angle.
func (p *Pipeline) RotateDegrees(degrees float64) *Pipeline {
	return p.Transform(Options{RotateDegrees: degrees})
}

// Flip mirrors the image horizontally or vertically.
func (p *Pipeline) Flip(direction Direction) *Pipeline {
	if direction == DirectionVertical {
		return p.Transform(Options{Flop: true})
	}
	return p.Transform(Options{Flip: true})
}

// Blur applies a Gaussian blur with the given sigma.
func (p *Pipeline) Blur(sigma float64) *Pipeline {
	return p.Transform(Options{GaussianBlur: GaussianBlur{Sigma: sigma}})
}

// Sharpen applies the configured sharpening filter.
func (p *Pipeline) Sharpen(sharpen Sharpen) *Pipeline {
	return p.Transform(Options{Sharpen: sharpen})
}

// Modulate adjusts brightness, saturation and hue in the LCh colour space.
func (p *Pipeline) Modulate(brightness, saturation, hue float64) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.Modulate(brightness, saturation, hue)
	return p.apply(next, err)
}

// Equalize applies histogram equalisation.
func (p *Pipeline) Equalize() *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.Equalize()
	return p.apply(next, err)
}

// Median applies a median filter with the given window size.
func (p *Pipeline) Median(size int) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.Median(size)
	return p.apply(next, err)
}

// Composite composites overlay over the current image at x, y.
func (p *Pipeline) Composite(overlay *Image, x, y int, opts CompositeOptions) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.Composite(overlay, x, y, opts)
	return p.apply(next, err)
}

// CompositeGravity composites overlay over the current image using a gravity
// position.
func (p *Pipeline) CompositeGravity(overlay *Image, gravity Gravity, opts CompositeOptions) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.CompositeGravity(overlay, gravity, opts)
	return p.apply(next, err)
}

// Join joins other to the current image horizontally or vertically.
func (p *Pipeline) Join(other *Image, opts JoinOptions) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.Join(other, opts)
	return p.apply(next, err)
}

// DrawText renders text and composites it over the current image at x, y.
func (p *Pipeline) DrawText(text string, x, y int, opts TextOptions) *Pipeline {
	if p == nil || p.err != nil || p.img == nil {
		return p
	}
	next, err := p.img.DrawText(text, x, y, opts)
	return p.apply(next, err)
}

// Encode encodes the current image with opts.
func (p *Pipeline) Encode(opts Options) ([]byte, error) {
	if p == nil {
		return nil, core.NewError("pipeline", "pipeline is nil", core.ErrInvalidOption)
	}
	if p.err != nil {
		return nil, p.err
	}
	if p.img == nil {
		return nil, core.NewError("pipeline", "", core.ErrClosed)
	}
	return p.img.Encode(opts)
}

// EncodeTo encodes the current image with opts and writes it to w.
func (p *Pipeline) EncodeTo(w io.Writer, opts Options) error {
	if p == nil {
		return core.NewError("pipeline", "pipeline is nil", core.ErrInvalidOption)
	}
	if p.err != nil {
		return p.err
	}
	if p.img == nil {
		return core.NewError("pipeline", "", core.ErrClosed)
	}
	return p.img.EncodeTo(w, opts)
}

// SaveFile encodes the current image with opts and writes it to path.
func (p *Pipeline) SaveFile(path string, opts Options) error {
	if p == nil {
		return core.NewError("pipeline", "pipeline is nil", core.ErrInvalidOption)
	}
	if p.err != nil {
		return p.err
	}
	if p.img == nil {
		return core.NewError("pipeline", "", core.ErrClosed)
	}
	return p.img.SaveFile(path, opts)
}

// ToGoImage converts the current image into an 8-bit sRGB Go image.Image.
func (p *Pipeline) ToGoImage() (image.Image, error) {
	if p == nil {
		return nil, core.NewError("pipeline", "pipeline is nil", core.ErrInvalidOption)
	}
	if p.err != nil {
		return nil, p.err
	}
	if p.img == nil {
		return nil, core.NewError("pipeline", "", core.ErrClosed)
	}
	return p.img.ToGoImage()
}
