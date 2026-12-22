// Package native owns every CGo call to libvips. It exposes opaque handles and
// plain Go values so the rest of the library never touches C types directly.
package native

/*
#cgo pkg-config: vips
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"math"
	"strings"
	"unsafe"

	"github.com/IvanDec0/go-vips/internal/core"
)

// Image is an opaque handle to a libvips VipsImage. Each handle owns one
// reference; use Ref to take an additional reference and Unref to release one.
type Image struct {
	ptr *C.VipsImage
}

func newImage(ptr *C.VipsImage) *Image {
	if ptr == nil {
		return nil
	}
	return &Image{ptr: ptr}
}

func lastError(op string) error {
	raw := C.GoString(C.vipsx_error_buffer())
	C.vipsx_error_clear()
	msg := strings.TrimSpace(raw)
	if msg == "" {
		msg = "libvips operation failed"
	}
	return core.NewError(op, msg, nil)
}

func clearError() {
	C.vipsx_error_clear()
}

func boolInt(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

func allocCString(value string) *C.char {
	if value == "" {
		return nil
	}
	return C.CString(value)
}

func freeCString(ptr *C.char) {
	if ptr != nil {
		C.free(unsafe.Pointer(ptr))
	}
}

// Init starts libvips for the current process.
func Init(argv0 string) error {
	cArgv0 := C.CString(argv0)
	defer freeCString(cArgv0)
	if code := C.vipsx_init(cArgv0); code != 0 {
		return lastError("initialize")
	}
	return nil
}

// VersionString returns the linked libvips version string.
func VersionString() string { return C.GoString(C.vipsx_version_string()) }

// VersionMajor returns the linked libvips major version.
func VersionMajor() int { return int(C.vipsx_version_major()) }

// VersionMinor returns the linked libvips minor version.
func VersionMinor() int { return int(C.vipsx_version_minor()) }

// VersionMicro returns the linked libvips micro version.
func VersionMicro() int { return int(C.vipsx_version_micro()) }

// Concurrency returns the current libvips worker concurrency.
func Concurrency() int { return int(C.vipsx_concurrency_get()) }

// SetConcurrency sets libvips worker concurrency.
func SetConcurrency(value int) { C.vipsx_set_concurrency(C.int(value)) }

// SetCacheMaxMem sets the operation cache memory budget in bytes.
func SetCacheMaxMem(bytes int64) { C.vipsx_set_cache_max_mem(C.size_t(bytes)) }

// SetCacheMaxOps sets the operation cache entry budget.
func SetCacheMaxOps(ops int) { C.vipsx_set_cache_max_ops(C.int(ops)) }

// SetCacheTrace enables or disables operation cache tracing.
func SetCacheTrace(enabled bool) { C.vipsx_set_cache_trace(boolInt(enabled)) }

// SetVectorEnabled enables or disables SIMD vectorisation.
func SetVectorEnabled(enabled bool) { C.vipsx_set_vector_enabled(boolInt(enabled)) }

// TrackedMem returns libvips tracked allocation bytes.
func TrackedMem() int64 { return int64(C.vipsx_tracked_mem()) }

// TrackedMemHighwater returns the tracked allocation high-water mark.
func TrackedMemHighwater() int64 { return int64(C.vipsx_tracked_mem_highwater()) }

// TrackedAllocs returns libvips tracked allocation count.
func TrackedAllocs() int64 { return int64(C.vipsx_tracked_allocs()) }

// TypeFind reports whether a VipsOperation with nickname exists.
func TypeFind(basename, nickname string) bool {
	if basename == "" || nickname == "" {
		return false
	}
	cBase := C.CString(basename)
	defer freeCString(cBase)
	cName := C.CString(nickname)
	defer freeCString(cName)
	return C.vipsx_type_find(cBase, cName) != 0
}

// ForeignFindLoadBufferName returns the loader operation that accepts the
// encoded buffer, or "" when libvips has no matching loader.
func ForeignFindLoadBufferName(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	name := C.vipsx_foreign_find_load_buffer_name(unsafe.Pointer(&data[0]), C.size_t(len(data)))
	if name == nil {
		clearError()
		return ""
	}
	return C.GoString(name)
}

// InterpolatorWindowSize returns the sampling window width of an interpolator.
func InterpolatorWindowSize(name string) float64 {
	if name == "" {
		return 0
	}
	cName := C.CString(name)
	defer freeCString(cName)
	return float64(C.vipsx_interpolator_window_size(cName))
}

// InterpretationFromName resolves a libvips interpretation enum nickname.
func InterpretationFromName(name string) int {
	if name == "" {
		return -1
	}
	cName := C.CString(name)
	defer freeCString(cName)
	return int(C.vipsx_image_interpretation_from_name(cName))
}

// InterpretationNick returns the libvips nickname of an interpretation value.
func InterpretationNick(value int) string {
	nick := C.vipsx_image_interpretation_nick(C.int(value))
	if nick == nil {
		return ""
	}
	return C.GoString(nick)
}

// OpenBufferCopy copies the encoded bytes into native memory and opens a lazy
// loader image from them. The copy lives as long as the loader pipeline.
func OpenBufferCopy(data []byte, options string) (*Image, error) {
	if len(data) == 0 {
		return nil, core.NewError("open buffer", "", core.ErrEmptyInput)
	}
	cOptions := allocCString(options)
	defer freeCString(cOptions)
	ptr := C.vipsx_image_from_buffer_copy(unsafe.Pointer(&data[0]), C.size_t(len(data)), cOptions)
	if ptr == nil {
		return nil, lastError("open buffer")
	}
	return newImage(ptr), nil
}

// OpenFile opens a lazy loader image from a file path and libvips filename
// options (without brackets).
func OpenFile(path, options string) (*Image, error) {
	cPath := C.CString(path)
	defer freeCString(cPath)
	cOptions := allocCString(options)
	defer freeCString(cOptions)
	ptr := C.vipsx_image_from_file(cPath, cOptions)
	if ptr == nil {
		return nil, lastError("open file")
	}
	return newImage(ptr), nil
}

// ThumbnailBuffer runs libvips' thumbnail operation over an encoded buffer.
func ThumbnailBuffer(data []byte, width, height, size, crop int, noRotate bool, options string) (*Image, error) {
	if len(data) == 0 {
		return nil, core.NewError("thumbnail", "", core.ErrEmptyInput)
	}
	cOptions := allocCString(options)
	defer freeCString(cOptions)
	var out *C.VipsImage
	code := C.vipsx_thumbnail_buffer(unsafe.Pointer(&data[0]), C.size_t(len(data)), &out,
		C.int(width), C.int(height), C.int(size), C.int(crop), boolInt(noRotate), cOptions)
	if code != 0 {
		return nil, lastError("thumbnail")
	}
	if out == nil {
		return nil, core.NewError("thumbnail", "libvips returned no image", nil)
	}
	return newImage(out), nil
}

// ThumbnailImage runs libvips' thumbnail operation over an existing image.
func (i *Image) ThumbnailImage(width, height, size, crop int, noRotate bool) (*Image, error) {
	in, err := i.raw("thumbnail")
	if err != nil {
		return nil, err
	}
	var out *C.VipsImage
	code := C.vipsx_thumbnail_image(in, &out, C.int(width), C.int(height), C.int(size),
		C.int(crop), boolInt(noRotate))
	if code != 0 {
		return nil, lastError("thumbnail")
	}
	if out == nil {
		return nil, core.NewError("thumbnail", "libvips returned no image", nil)
	}
	return newImage(out), nil
}

// Ref returns a new handle owning an additional reference to the image.
func (i *Image) Ref() *Image {
	if i == nil || i.ptr == nil {
		return nil
	}
	return newImage(C.vipsx_ref(i.ptr))
}

// Unref releases this handle's reference. It is safe to call more than once on
// the same Go wrapper.
func (i *Image) Unref() {
	if i == nil || i.ptr == nil {
		return
	}
	ptr := i.ptr
	i.ptr = nil
	C.vipsx_unref(ptr)
}

func (i *Image) raw(op string) (*C.VipsImage, error) {
	if i == nil || i.ptr == nil {
		return nil, core.NewError(op, "", core.ErrClosed)
	}
	return i.ptr, nil
}

func (i *Image) apply(op string, fn func(in *C.VipsImage, out **C.VipsImage) C.int) (*Image, error) {
	in, err := i.raw(op)
	if err != nil {
		return nil, err
	}
	var out *C.VipsImage
	if code := fn(in, &out); code != 0 {
		return nil, lastError(op)
	}
	if out == nil {
		return nil, core.NewError(op, "libvips returned no image", nil)
	}
	return newImage(out), nil
}

// LoaderName returns the loader operation recorded on the image metadata.
func (i *Image) LoaderName() string {
	in, err := i.raw("loader name")
	if err != nil {
		return ""
	}
	var name *C.char
	if C.vipsx_image_loader_name(in, &name) != 0 || name == nil {
		clearError()
		return ""
	}
	return C.GoString(name)
}

// Width returns the stored image width.
func (i *Image) Width() int {
	in, err := i.raw("width")
	if err != nil {
		return 0
	}
	return int(C.vips_image_get_width(in))
}

// Height returns the stored image height.
func (i *Image) Height() int {
	in, err := i.raw("height")
	if err != nil {
		return 0
	}
	return int(C.vips_image_get_height(in))
}

// HasSourceBuffer reports whether the image is a loader that owns a retained
// source buffer suitable for shrink-on-load reloading.
func (i *Image) HasSourceBuffer() bool {
	in, err := i.raw("source buffer")
	if err != nil {
		return false
	}
	return C.vipsx_has_source_buffer(in) != 0
}

// ReloadBuffer creates a new loader over the retained source buffer using the
// given loader options.
func (i *Image) ReloadBuffer(options string) (*Image, error) {
	in, err := i.raw("reload buffer")
	if err != nil {
		return nil, err
	}
	cOptions := allocCString(options)
	defer freeCString(cOptions)
	ptr := C.vipsx_reload_buffer(in, cOptions)
	if ptr == nil {
		return nil, lastError("shrink on load")
	}
	return newImage(ptr), nil
}

// Bands returns the channel count.
func (i *Image) Bands() int {
	in, err := i.raw("bands")
	if err != nil {
		return 0
	}
	return int(C.vipsx_image_get_bands(in))
}

// Interpretation returns the raw VipsInterpretation enum value.
func (i *Image) Interpretation() int {
	in, err := i.raw("interpretation")
	if err != nil {
		return 0
	}
	return int(C.vipsx_image_get_interpretation(in))
}

// OrientationMeta returns the libvips orientation metadata value.
func (i *Image) OrientationMeta() int {
	in, err := i.raw("orientation")
	if err != nil {
		return 0
	}
	return int(C.vipsx_image_get_orientation_meta(in))
}

// PageHeight returns the page height metadata.
func (i *Image) PageHeight() int {
	in, err := i.raw("page height")
	if err != nil {
		return 0
	}
	return int(C.vipsx_image_get_page_height(in))
}

// Pages returns the page count metadata.
func (i *Image) Pages() int {
	in, err := i.raw("page count")
	if err != nil {
		return 0
	}
	return int(C.vipsx_image_get_n_pages(in))
}

// DensityX returns the horizontal resolution metadata.
func (i *Image) DensityX() float64 {
	in, err := i.raw("density x")
	if err != nil {
		return 0
	}
	return float64(C.vipsx_image_get_xres(in))
}

// DensityY returns the vertical resolution metadata.
func (i *Image) DensityY() float64 {
	in, err := i.raw("density y")
	if err != nil {
		return 0
	}
	return float64(C.vipsx_image_get_yres(in))
}

// HasProfile reports whether an ICC profile is embedded.
func (i *Image) HasProfile() bool {
	in, err := i.raw("profile")
	if err != nil {
		return false
	}
	return C.vipsx_image_has_profile(in) != 0
}

// HasAlpha reports whether the image carries an alpha channel.
func (i *Image) HasAlpha() bool {
	in, err := i.raw("alpha")
	if err != nil {
		return false
	}
	return C.vipsx_image_has_alpha(in) != 0
}

// FlexibleInt reads an integer metadata field, accepting numeric strings.
func (i *Image) FlexibleInt(name string) (int, bool) {
	in, err := i.raw("read int metadata")
	if err != nil {
		return 0, false
	}
	cName := C.CString(name)
	defer freeCString(cName)
	var value C.int
	code := C.vipsx_image_get_int_flexible(in, cName, &value)
	if code == 0 {
		return int(value), true
	}
	clearError()
	return 0, false
}

// FlexibleString reads a string metadata field.
func (i *Image) FlexibleString(name string) (string, bool) {
	in, err := i.raw("read string metadata")
	if err != nil {
		return "", false
	}
	cName := C.CString(name)
	defer freeCString(cName)
	var raw *C.char
	code := C.vipsx_image_get_string_flexible(in, cName, &raw)
	if code != 0 || raw == nil {
		clearError()
		return "", false
	}
	return C.GoString(raw), true
}

// RemoveField removes a metadata field.
func (i *Image) RemoveField(name string) {
	in, err := i.raw("remove metadata")
	if err != nil {
		return
	}
	cName := C.CString(name)
	defer freeCString(cName)
	C.vipsx_image_remove_field(in, cName)
}

// RemoveProfile removes the embedded ICC profile.
func (i *Image) RemoveProfile() {
	if in, err := i.raw("remove profile"); err == nil {
		C.vipsx_image_remove_profile(in)
	}
}

// Fields returns the image metadata field names.
func (i *Image) Fields() ([]string, error) {
	in, err := i.raw("fields")
	if err != nil {
		return nil, err
	}
	raw := C.vipsx_image_get_fields(in)
	if raw == nil {
		return nil, nil
	}
	defer C.vipsx_free_string_array(raw)
	var fields []string
	for index := 0; ; index++ {
		entry := *(**C.char)(unsafe.Pointer(uintptr(unsafe.Pointer(raw)) + uintptr(index)*unsafe.Sizeof(raw)))
		if entry == nil {
			break
		}
		fields = append(fields, C.GoString(entry))
	}
	return fields, nil
}

// HasField reports whether a metadata field exists.
func (i *Image) HasField(name string) bool {
	in, err := i.raw("has field")
	if err != nil || name == "" {
		return false
	}
	cName := C.CString(name)
	defer freeCString(cName)
	return C.vipsx_has_field(in, cName) != 0
}

// SetStringField sets a string metadata field.
func (i *Image) SetStringField(name, value string) error {
	in, err := i.raw("set string field")
	if err != nil {
		return err
	}
	if name == "" {
		return core.NewError("set string field", "field name is empty", core.ErrInvalidOption)
	}
	cName := C.CString(name)
	defer freeCString(cName)
	cValue := C.CString(value)
	defer freeCString(cValue)
	C.vipsx_image_set_string(in, cName, cValue)
	return nil
}

// SetIntField sets an integer metadata field.
func (i *Image) SetIntField(name string, value int) error {
	in, err := i.raw("set int field")
	if err != nil {
		return err
	}
	if name == "" {
		return core.NewError("set int field", "field name is empty", core.ErrInvalidOption)
	}
	cName := C.CString(name)
	defer freeCString(cName)
	C.vipsx_image_set_int(in, cName, C.int(value))
	return nil
}

// SetDoubleField sets a double metadata field.
func (i *Image) SetDoubleField(name string, value float64) error {
	in, err := i.raw("set double field")
	if err != nil {
		return err
	}
	if name == "" {
		return core.NewError("set double field", "field name is empty", core.ErrInvalidOption)
	}
	cName := C.CString(name)
	defer freeCString(cName)
	C.vipsx_image_set_double(in, cName, C.double(value))
	return nil
}

// IntField reads an integer metadata field.
func (i *Image) IntField(name string) (int, bool) {
	in, err := i.raw("read int field")
	if err != nil || name == "" {
		return 0, false
	}
	cName := C.CString(name)
	defer freeCString(cName)
	var value C.int
	if code := C.vipsx_image_get_int(in, cName, &value); code != 0 {
		clearError()
		return 0, false
	}
	return int(value), true
}

// DoubleField reads a double metadata field.
func (i *Image) DoubleField(name string) (float64, bool) {
	in, err := i.raw("read double field")
	if err != nil || name == "" {
		return 0, false
	}
	cName := C.CString(name)
	defer freeCString(cName)
	var value C.double
	if code := C.vipsx_image_get_double(in, cName, &value); code != 0 {
		clearError()
		return 0, false
	}
	return float64(value), true
}

// StringField reads a string metadata field.
func (i *Image) StringField(name string) (string, bool) {
	in, err := i.raw("read string field")
	if err != nil || name == "" {
		return "", false
	}
	cName := C.CString(name)
	defer freeCString(cName)
	var raw *C.char
	if code := C.vipsx_image_get_string(in, cName, &raw); code != 0 || raw == nil {
		clearError()
		return "", false
	}
	return C.GoString(raw), true
}

// BandFormat returns the raw VipsBandFormat enum value.
func (i *Image) BandFormat() int {
	in, err := i.raw("band format")
	if err != nil {
		return -1
	}
	return int(C.vipsx_image_get_format(in))
}

// Copy creates a lazy metadata-only copy of the image pipeline.
func (i *Image) Copy() (*Image, error) {
	return i.apply("copy", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_copy_image(in, out)
	})
}

// Rotate rotates by a multiple of 90 degrees.
func (i *Image) Rotate(angle int) (*Image, error) {
	return i.apply("rotate", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_rot(in, out, C.int(angle))
	})
}

// RotateDegrees rotates by an arbitrary angle, expanding the canvas.
func (i *Image) RotateDegrees(degrees float64) (*Image, error) {
	return i.apply("rotate degrees", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_rotate(in, out, C.double(degrees))
	})
}

// Flip mirrors horizontally (direction 0) or vertically (direction 1).
func (i *Image) Flip(direction int) (*Image, error) {
	return i.apply("flip", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_flip(in, out, C.int(direction))
	})
}

// Shrink performs an integral box shrink.
func (i *Image) Shrink(hshrink, vshrink float64) (*Image, error) {
	return i.apply("shrink", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_shrink(in, out, C.double(hshrink), C.double(vshrink))
	})
}

// Reduce performs a high-quality reduction by the given shrink factors.
func (i *Image) Reduce(hshrink, vshrink float64) (*Image, error) {
	return i.apply("reduce", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_reduce(in, out, C.double(hshrink), C.double(vshrink))
	})
}

// Affine scales the image with the given interpolator and extend mode.
func (i *Image) Affine(sx, sy float64, extend int, interpolator string) (*Image, error) {
	cInterp := C.CString(interpolator)
	defer freeCString(cInterp)
	return i.apply("affine", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_affine(in, out, C.double(sx), 0, 0, C.double(sy), C.int(extend), cInterp)
	})
}

// Zoom replicates pixels by an integral factor.
func (i *Image) Zoom(factor int) (*Image, error) {
	return i.apply("zoom", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_zoom(in, out, C.int(factor), C.int(factor))
	})
}

// ExtractArea crops a rectangle.
func (i *Image) ExtractArea(left, top, width, height int) (*Image, error) {
	return i.apply("extract area", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_extract_area(in, out, C.int(left), C.int(top), C.int(width), C.int(height))
	})
}

// SmartCrop crops to the requested size using libvips attention heuristics.
func (i *Image) SmartCrop(width, height int) (*Image, error) {
	return i.apply("smartcrop", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_smartcrop(in, out, C.int(width), C.int(height), -1)
	})
}

// Embed pads the image into a width x height canvas.
func (i *Image) Embed(left, top, width, height, extend, alpha int, r, g, b float64) (*Image, error) {
	return i.apply("embed", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_embed(in, out, C.int(left), C.int(top), C.int(width), C.int(height),
			C.int(extend), C.int(alpha), C.double(r), C.double(g), C.double(b))
	})
}

// TrimBounds measures the background trim rectangle.
func (i *Image) TrimBounds(r, g, b, threshold float64) (left, top, width, height int, err error) {
	in, rawErr := i.raw("find trim")
	if rawErr != nil {
		return 0, 0, 0, 0, rawErr
	}
	var cLeft, cTop, cWidth, cHeight C.int
	if code := C.vipsx_find_trim(in, &cLeft, &cTop, &cWidth, &cHeight,
		C.double(r), C.double(g), C.double(b), C.double(threshold)); code != 0 {
		return 0, 0, 0, 0, lastError("find trim")
	}
	return int(cLeft), int(cTop), int(cWidth), int(cHeight), nil
}

// Flatten composites alpha onto the given RGB background.
func (i *Image) Flatten(r, g, b float64) (*Image, error) {
	return i.apply("flatten", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_flatten(in, out, C.double(r), C.double(g), C.double(b))
	})
}

// GaussBlur applies a Gaussian blur.
func (i *Image) GaussBlur(sigma, minAmpl float64) (*Image, error) {
	return i.apply("gaussian blur", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_gaussblur(in, out, C.double(sigma), C.double(minAmpl))
	})
}

// Sharpen applies the libvips sharpening filter.
func (i *Image) Sharpen(radius int, x1, y2, y3, m1, m2 float64) (*Image, error) {
	return i.apply("sharpen", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_sharpen(in, out, C.int(radius),
			C.double(x1), C.double(y2), C.double(y3), C.double(m1), C.double(m2))
	})
}

// Gamma applies gamma correction using the user-facing exponent.
func (i *Image) Gamma(exponent float64) (*Image, error) {
	return i.apply("gamma", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_gamma(in, out, C.double(exponent))
	})
}

// Linear1 applies out = in*a + b.
func (i *Image) Linear1(a, b float64) (*Image, error) {
	return i.apply("linear", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_linear1(in, out, C.double(a), C.double(b))
	})
}

// Linear applies out = in*a + b per band. The coefficient slices must have
// the same length and at least one element.
func (i *Image) Linear(a, b []float64) (*Image, error) {
	if len(a) == 0 || len(a) != len(b) {
		return nil, core.NewError("linear", "coefficient arrays must have the same positive length", core.ErrInvalidOption)
	}
	in, err := i.raw("linear")
	if err != nil {
		return nil, err
	}
	size := C.size_t(len(a)) * C.size_t(unsafe.Sizeof(C.double(0)))
	cA := (*C.double)(C.malloc(size))
	if cA == nil {
		return nil, core.NewError("linear", "out of memory allocating coefficients", nil)
	}
	defer C.free(unsafe.Pointer(cA))
	cB := (*C.double)(C.malloc(size))
	if cB == nil {
		return nil, core.NewError("linear", "out of memory allocating coefficients", nil)
	}
	defer C.free(unsafe.Pointer(cB))
	goA := unsafe.Slice((*float64)(unsafe.Pointer(cA)), len(a))
	goB := unsafe.Slice((*float64)(unsafe.Pointer(cB)), len(b))
	copy(goA, a)
	copy(goB, b)
	var out *C.VipsImage
	if code := C.vipsx_linear(in, &out, cA, cB, C.int(len(a))); code != 0 {
		return nil, lastError("linear")
	}
	if out == nil {
		return nil, core.NewError("linear", "libvips returned no image", nil)
	}
	return newImage(out), nil
}

// Invert inverts pixel values.
func (i *Image) Invert() (*Image, error) {
	return i.apply("invert", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_invert(in, out)
	})
}

// HistNorm normalises the image histogram.
func (i *Image) HistNorm() (*Image, error) {
	return i.apply("normalize", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_hist_norm(in, out)
	})
}

// HistEqual applies histogram equalisation.
func (i *Image) HistEqual() (*Image, error) {
	return i.apply("equalize", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_hist_equal(in, out)
	})
}

// Median applies a median filter with the given window size.
func (i *Image) Median(size int) (*Image, error) {
	if size <= 0 {
		return nil, core.NewError("median", "window size must be positive", core.ErrInvalidOption)
	}
	return i.apply("median", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_median(in, out, C.int(size))
	})
}

// AddAlpha appends an opaque alpha channel.
func (i *Image) AddAlpha() (*Image, error) {
	return i.apply("add alpha", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_addalpha(in, out)
	})
}

// Composite composites overlay over the receiver at x, y using mode.
func (i *Image) Composite(overlay *Image, x, y, mode int) (*Image, error) {
	in, err := i.raw("composite")
	if err != nil {
		return nil, err
	}
	over, err := overlay.raw("composite")
	if err != nil {
		return nil, err
	}
	var out *C.VipsImage
	if code := C.vipsx_composite2(in, over, &out, C.int(x), C.int(y), C.int(mode)); code != 0 {
		return nil, lastError("composite")
	}
	if out == nil {
		return nil, core.NewError("composite", "libvips returned no image", nil)
	}
	return newImage(out), nil
}

// Join joins two images horizontally or vertically.
func (i *Image) Join(other *Image, direction, expand, shim, align int, r, g, b float64, alpha bool) (*Image, error) {
	in, err := i.raw("join")
	if err != nil {
		return nil, err
	}
	second, err := other.raw("join")
	if err != nil {
		return nil, err
	}
	var out *C.VipsImage
	code := C.vipsx_join(in, second, &out, C.int(direction), C.int(expand), C.int(shim),
		C.int(align), C.double(r), C.double(g), C.double(b), boolInt(alpha))
	if code != 0 {
		return nil, lastError("join")
	}
	if out == nil {
		return nil, core.NewError("join", "libvips returned no image", nil)
	}
	return newImage(out), nil
}

// Text renders a text image.
func Text(text, font string, width, height, align, justify, dpi, spacing int, rgba bool, wrap int) (*Image, error) {
	cText := C.CString(text)
	defer freeCString(cText)
	cFont := allocCString(font)
	defer freeCString(cFont)
	var out *C.VipsImage
	code := C.vipsx_text(&out, cText, cFont,
		C.int(width), C.int(height), C.int(align), C.int(justify),
		C.int(dpi), C.int(spacing), boolInt(rgba), C.int(wrap))
	if code != 0 {
		return nil, lastError("text")
	}
	if out == nil {
		return nil, core.NewError("text", "libvips returned no image", nil)
	}
	return newImage(out), nil
}

// ColourspaceSupported reports whether libvips can convert the image colour
// space.
func (i *Image) ColourspaceSupported() bool {
	in, err := i.raw("colourspace support")
	if err != nil {
		return false
	}
	return C.vipsx_colourspace_supported(in) != 0
}

// Colourspace converts the image to the raw VipsInterpretation enum value.
func (i *Image) Colourspace(interpretation int) (*Image, error) {
	return i.apply("colourspace", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_colourspace(in, out, C.int(interpretation))
	})
}

// IccTransformExplicit transforms from an explicit input ICC profile to an
// output ICC profile.
func (i *Image) IccTransformExplicit(outputProfile, inputProfile string) (*Image, error) {
	cOutput := C.CString(outputProfile)
	defer freeCString(cOutput)
	cInput := C.CString(inputProfile)
	defer freeCString(cInput)
	return i.apply("icc transform", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_icc_transform_explicit(in, out, cOutput, cInput)
	})
}

// IccTransformEmbedded transforms from the embedded ICC profile to the output
// profile.
func (i *Image) IccTransformEmbedded(outputProfile string) (*Image, error) {
	cOutput := C.CString(outputProfile)
	defer freeCString(cOutput)
	return i.apply("icc transform", func(in *C.VipsImage, out **C.VipsImage) C.int {
		return C.vipsx_icc_transform_embedded(in, out, cOutput)
	})
}

func keepFlag(stripMetadata bool) C.int {
	if stripMetadata {
		return C.vipsx_keep_none()
	}
	return C.vipsx_keep_all()
}

func finishSave(ptr unsafe.Pointer, length C.size_t, code C.int, op string) ([]byte, error) {
	if ptr != nil {
		defer C.vipsx_free(ptr)
	}
	if code != 0 {
		return nil, lastError(op)
	}
	if ptr == nil || length == 0 {
		return nil, core.NewError(op, "libvips returned empty output", nil)
	}
	if length > C.size_t(math.MaxInt32) {
		return nil, core.NewError(op, "encoded image is too large for Go memory", nil)
	}
	return C.GoBytes(ptr, C.int(length)), nil
}

// SaveJPEG encodes the image as JPEG.
func (i *Image) SaveJPEG(quality int, interlace, strip bool) ([]byte, error) {
	in, err := i.raw("encode jpeg")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_jpeg(in, &ptr, &length, keepFlag(strip), C.int(quality), boolInt(interlace), 1)
	return finishSave(ptr, length, code, "encode jpeg")
}

// SavePNG encodes the image as PNG.
func (i *Image) SavePNG(compression, quality int, interlace, palette, strip bool, effort int) ([]byte, error) {
	in, err := i.raw("encode png")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_png(in, &ptr, &length, keepFlag(strip), C.int(compression), C.int(quality),
		boolInt(interlace), boolInt(palette), C.int(effort))
	return finishSave(ptr, length, code, "encode png")
}

// SaveWebP encodes the image as WebP.
func (i *Image) SaveWebP(quality int, lossless, strip bool, effort int) ([]byte, error) {
	in, err := i.raw("encode webp")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_webp(in, &ptr, &length, keepFlag(strip), C.int(quality), boolInt(lossless), C.int(effort))
	return finishSave(ptr, length, code, "encode webp")
}

// SaveTIFF encodes the image as TIFF.
func (i *Image) SaveTIFF(quality int, strip bool) ([]byte, error) {
	in, err := i.raw("encode tiff")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_tiff(in, &ptr, &length, keepFlag(strip), C.int(quality))
	return finishSave(ptr, length, code, "encode tiff")
}

// SaveGIF encodes the image as GIF.
func (i *Image) SaveGIF(strip bool) ([]byte, error) {
	in, err := i.raw("encode gif")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_gif(in, &ptr, &length, keepFlag(strip))
	return finishSave(ptr, length, code, "encode gif")
}

// SaveHEIF encodes the image as HEIF using libheif's default encoder.
func (i *Image) SaveHEIF(quality int, lossless, strip bool) ([]byte, error) {
	in, err := i.raw("encode heif")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_heif(in, &ptr, &length, keepFlag(strip), C.int(quality), boolInt(lossless))
	return finishSave(ptr, length, code, "encode heif")
}

// SaveAVIF encodes the image as AVIF (AV1 inside libheif).
func (i *Image) SaveAVIF(quality int, lossless, strip bool, effort int) ([]byte, error) {
	in, err := i.raw("encode avif")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_avif(in, &ptr, &length, keepFlag(strip), C.int(quality), boolInt(lossless), C.int(effort))
	return finishSave(ptr, length, code, "encode avif")
}

// SaveJXL encodes the image as JPEG XL.
func (i *Image) SaveJXL(quality int, lossless, strip bool, effort int) ([]byte, error) {
	in, err := i.raw("encode jxl")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_jxl(in, &ptr, &length, keepFlag(strip), C.int(quality), boolInt(lossless), C.int(effort))
	return finishSave(ptr, length, code, "encode jxl")
}

// SaveQOI encodes the image as QOI (libvips 8.19+).
func (i *Image) SaveQOI(strip bool) ([]byte, error) {
	in, err := i.raw("encode qoi")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_qoi(in, &ptr, &length, keepFlag(strip))
	return finishSave(ptr, length, code, "encode qoi")
}

// SavePPM encodes the image as a portable pixmap.
func (i *Image) SavePPM(strip bool) ([]byte, error) {
	in, err := i.raw("encode ppm")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_ppm(in, &ptr, &length, keepFlag(strip))
	return finishSave(ptr, length, code, "encode ppm")
}

// SaveJP2K encodes the image as JPEG 2000.
func (i *Image) SaveJP2K(quality int, lossless, strip bool) ([]byte, error) {
	in, err := i.raw("encode jp2")
	if err != nil {
		return nil, err
	}
	var ptr unsafe.Pointer
	var length C.size_t
	code := C.vipsx_save_jp2k(in, &ptr, &length, keepFlag(strip), C.int(quality), boolInt(lossless))
	return finishSave(ptr, length, code, "encode jp2")
}

// ImageFromRGBA creates an image from packed non-premultiplied RGBA bytes.
func ImageFromRGBA(data []byte, width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("image from rgba", "width and height must be positive", core.ErrInvalidOption)
	}
	expected := width * height * 4
	if len(data) < expected {
		return nil, core.NewError("image from rgba", "RGBA buffer is too small", core.ErrInvalidOption)
	}
	ptr := C.vipsx_image_from_rgba(unsafe.Pointer(&data[0]), C.size_t(expected), C.int(width), C.int(height))
	if ptr == nil {
		return nil, lastError("image from rgba")
	}
	return newImage(ptr), nil
}

// WriteMemory returns the raw pixels of the image as stored in libvips.
func (i *Image) WriteMemory() ([]byte, error) {
	in, err := i.raw("write memory")
	if err != nil {
		return nil, err
	}
	var length C.size_t
	ptr := C.vipsx_image_write_to_memory(in, &length)
	if ptr == nil {
		return nil, lastError("write memory")
	}
	defer C.vipsx_free(ptr)
	if length == 0 {
		return nil, core.NewError("write memory", "libvips returned empty pixels", nil)
	}
	if length > C.size_t(math.MaxInt32) {
		return nil, core.NewError("write memory", "image is too large for Go memory", nil)
	}
	return C.GoBytes(ptr, C.int(length)), nil
}
