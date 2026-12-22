package engine

import (
	"runtime"
	"sync"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

// Image is a handle to an immutable pixel buffer plus metadata. It is safe
// for concurrent reads and encodes; Close is idempotent and a finalizer
// releases leaked handles.
type Image struct {
	mu     sync.RWMutex
	img    *raster.Image
	format core.Format
	loader string
	meta   core.ImageMetadata
	fields map[string]codec.Field
}

func newImage(rasterImg *raster.Image, format core.Format, loader string, meta core.ImageMetadata, fields map[string]codec.Field) *Image {
	if fields == nil {
		fields = map[string]codec.Field{}
	}
	img := &Image{
		img:    rasterImg,
		format: format,
		loader: loader,
		meta:   meta,
		fields: fields,
	}
	runtime.SetFinalizer(img, (*Image).finalize)
	return img
}

func (i *Image) finalize() {
	_ = i.Close()
}

// Close releases the handle. It is safe to call multiple times.
func (i *Image) Close() error {
	if i == nil {
		return nil
	}
	i.mu.Lock()
	i.img = nil
	i.mu.Unlock()
	return nil
}

func (i *Image) snapshot(op string) (*raster.Image, error) {
	if i == nil {
		return nil, core.NewError(op, "", core.ErrClosed)
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return nil, core.NewError(op, "", core.ErrClosed)
	}
	return i.img, nil
}

func (i *Image) metadataSnapshot() (core.ImageMetadata, core.Format, string, error) {
	if i == nil {
		return core.ImageMetadata{}, core.FormatUnknown, "", core.NewError("metadata", "", core.ErrClosed)
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return core.ImageMetadata{}, core.FormatUnknown, "", core.NewError("metadata", "", core.ErrClosed)
	}
	return i.meta, i.format, i.loader, nil
}

func (i *Image) replaceFrom(rasterImg *raster.Image, meta core.ImageMetadata, fields map[string]codec.Field) *Image {
	if i == nil {
		return nil
	}
	meta.Size = core.Size{Width: rasterImg.Width, Height: rasterImg.Height}
	meta.Channels = rasterImg.Bands
	meta.Alpha = rasterImg.HasAlpha()
	return newImage(rasterImg, i.format, i.loader, meta, fields)
}

// Closed reports whether the handle has been released.
func (i *Image) Closed() bool {
	if i == nil {
		return true
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.img == nil
}

// Format returns the container format detected when the image was opened.
func (i *Image) Format() core.Format {
	if i == nil {
		return core.FormatUnknown
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.format
}

// Loader returns the loader name that accepted the input.
func (i *Image) Loader() string {
	if i == nil {
		return ""
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.loader
}

// Width returns the pixel width.
func (i *Image) Width() int {
	img, err := i.snapshot("width")
	if err != nil {
		return 0
	}
	return img.Width
}

// Height returns the pixel height.
func (i *Image) Height() int {
	img, err := i.snapshot("height")
	if err != nil {
		return 0
	}
	return img.Height
}

// Size returns the pixel dimensions.
func (i *Image) Size() core.Size {
	img, err := i.snapshot("size")
	if err != nil {
		return core.Size{}
	}
	return core.Size{Width: img.Width, Height: img.Height}
}

// Clone returns an independent copy of the image, pixels and metadata.
func (i *Image) Clone() (*Image, error) {
	img, err := i.snapshot("clone")
	if err != nil {
		return nil, err
	}
	meta, format, loader, err := i.metadataSnapshot()
	if err != nil {
		return nil, err
	}
	i.mu.RLock()
	fields := make(map[string]codec.Field, len(i.fields))
	for key, value := range i.fields {
		fields[key] = value
	}
	i.mu.RUnlock()
	return newImage(img.Clone(), format, loader, meta, fields), nil
}
