package vips

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func solidPNG(t *testing.T, width, height int, c color.NRGBA) []byte {
	t.Helper()
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, c)
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func TestReaderWriterAndFileHelpers(t *testing.T) {
	source := encodeTestPNG(t, 32, 16, false)
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "input.png")
	if err := os.WriteFile(inputPath, source, 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if size, err := ReadSizeReader(bytes.NewReader(source)); err != nil || size.Width != 32 || size.Height != 16 {
		t.Fatalf("ReadSizeReader = %+v err=%v", size, err)
	}
	if meta, err := ReadMetadataReader(bytes.NewReader(source)); err != nil || meta.Format != FormatPNG {
		t.Fatalf("ReadMetadataReader = %+v err=%v", meta, err)
	}
	out, err := TransformReader(bytes.NewReader(source), Options{Width: 16, Type: FormatJPEG, Quality: 80})
	if err != nil {
		t.Fatalf("TransformReader: %v", err)
	}
	if size, _ := ReadSize(out); size.Width != 16 || size.Height != 8 {
		t.Fatalf("TransformReader size = %+v", size)
	}
	fileOut, err := TransformFile(inputPath, Options{Width: 8, Type: FormatPNG})
	if err != nil {
		t.Fatalf("TransformFile: %v", err)
	}
	if size, _ := ReadSize(fileOut); size.Width != 8 || size.Height != 4 {
		t.Fatalf("TransformFile size = %+v", size)
	}
	if converted, err := ConvertFile(inputPath, FormatJPEG); err != nil || DetectFormat(converted) != FormatJPEG {
		t.Fatalf("ConvertFile err=%v format=%s", err, DetectFormat(converted))
	}
	if thumb, err := ThumbnailFile(inputPath, 16, 16, Options{Type: FormatPNG}); err != nil {
		t.Fatalf("ThumbnailFile: %v", err)
	} else if size, _ := ReadSize(thumb); size.Width != 16 || size.Height != 8 {
		t.Fatalf("ThumbnailFile size = %+v", size)
	}
	if thumb, err := ThumbnailReader(bytes.NewReader(source), 16, 16, Options{Type: FormatPNG}); err != nil {
		t.Fatalf("ThumbnailReader: %v", err)
	} else if size, _ := ReadSize(thumb); size.Width != 16 || size.Height != 8 {
		t.Fatalf("ThumbnailReader size = %+v", size)
	}
	img, err := OpenReader(bytes.NewReader(source))
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer img.Close()
	var encoded bytes.Buffer
	if err := img.EncodeTo(&encoded, Options{Type: FormatPNG}); err != nil {
		t.Fatalf("EncodeTo: %v", err)
	}
	if DetectFormat(encoded.Bytes()) != FormatPNG {
		t.Fatalf("EncodeTo format = %s", DetectFormat(encoded.Bytes()))
	}
	outputPath := filepath.Join(dir, "output.png")
	if err := img.SaveFile(outputPath, Options{Type: FormatPNG}); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	if data, err := os.ReadFile(outputPath); err != nil || DetectFormat(data) != FormatPNG {
		t.Fatalf("SaveFile err=%v format=%s", err, DetectFormat(data))
	}
	if _, err := OpenReader(nil); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("nil reader error = %v", err)
	}
	if err := img.EncodeTo(nil, Options{}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("nil writer error = %v", err)
	}
}

func TestGoImageInterop(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 40), G: uint8(y * 60), B: 90, A: 128})
		}
	}
	img, err := OpenGoImage(source)
	if err != nil {
		t.Fatalf("OpenGoImage: %v", err)
	}
	defer img.Close()
	if img.Format() != FormatPNG || img.Size() != (Size{Width: 4, Height: 3}) {
		t.Fatalf("OpenGoImage format=%s size=%+v", img.Format(), img.Size())
	}
	back, err := img.ToGoImage()
	if err != nil {
		t.Fatalf("ToGoImage: %v", err)
	}
	got := color.NRGBAModel.Convert(back.At(2, 1)).(color.NRGBA)
	want := source.NRGBAAt(2, 1)
	if got != want {
		t.Fatalf("pixel = %+v, want %+v", got, want)
	}
	encoded, err := EncodeGoImage(source, Options{})
	if err != nil {
		t.Fatalf("EncodeGoImage: %v", err)
	}
	if DetectFormat(encoded) != FormatPNG {
		t.Fatalf("EncodeGoImage format = %s", DetectFormat(encoded))
	}
	decoded, err := Decode(encoded, Options{})
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.Bounds().Dx() != 4 || decoded.Bounds().Dy() != 3 {
		t.Fatalf("Decode bounds = %v", decoded.Bounds())
	}
	decodedPixel := color.NRGBAModel.Convert(decoded.At(2, 1)).(color.NRGBA)
	if decodedPixel != want {
		t.Fatalf("decoded pixel = %+v, want %+v", decodedPixel, want)
	}
	// 16-bit source PNG must fall back correctly through the PNG path.
	wide := image.NewNRGBA64(image.Rect(0, 0, 2, 2))
	wide.SetNRGBA64(0, 0, color.NRGBA64{R: 65535, G: 0, B: 0, A: 65535})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, wide); err != nil {
		t.Fatalf("encode 16-bit png: %v", err)
	}
	handle, err := OpenBuffer(buffer.Bytes())
	if err != nil {
		t.Fatalf("open 16-bit: %v", err)
	}
	defer handle.Close()
	wideBack, err := handle.ToGoImage()
	if err != nil {
		t.Fatalf("ToGoImage 16-bit: %v", err)
	}
	if wideBack.Bounds().Dx() != 2 || wideBack.Bounds().Dy() != 2 {
		t.Fatalf("16-bit bounds = %v", wideBack.Bounds())
	}
	if _, err := OpenGoImage(nil); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("nil Go image error = %v", err)
	}
}

func TestModulateEqualizeAndMedian(t *testing.T) {
	source := encodeTestPNG(t, 32, 24, false)
	modulated, err := Transform(source, Options{Modulate: &Modulate{Brightness: 1.2, Saturation: 0.5, Hue: 45}, Type: FormatPNG})
	if err != nil {
		t.Fatalf("modulate transform: %v", err)
	}
	if size, _ := ReadSize(modulated); size.Width != 32 || size.Height != 24 {
		t.Fatalf("modulated size = %+v", size)
	}
	if _, err := Transform(source, Options{Modulate: &Modulate{Brightness: -1}}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("negative modulate error = %v", err)
	}
	img, err := OpenBuffer(source)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer img.Close()
	handle, err := img.Modulate(0.8, 1.4, -30)
	if err != nil {
		t.Fatalf("Image.Modulate: %v", err)
	}
	handleSize := handle.Size()
	handle.Close()
	if handleSize.Width != 32 || handleSize.Height != 24 {
		t.Fatalf("Image.Modulate size = %+v", handleSize)
	}
	if _, err := img.Equalize(); err != nil {
		t.Fatalf("Image.Equalize: %v", err)
	}
	if _, err := img.Median(3); err != nil {
		t.Fatalf("Image.Median: %v", err)
	}
	if _, err := img.Median(0); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("zero median error = %v", err)
	}
	equalized, err := Transform(source, Options{Equalize: true, Type: FormatPNG})
	if err != nil || DetectFormat(equalized) != FormatPNG {
		t.Fatalf("equalize transform err=%v", err)
	}
	medianed, err := Transform(source, Options{Median: 3, Type: FormatPNG})
	if err != nil || DetectFormat(medianed) != FormatPNG {
		t.Fatalf("median transform err=%v", err)
	}
}

func TestCompositeJoinAndText(t *testing.T) {
	baseData := solidPNG(t, 100, 100, color.NRGBA{R: 10, G: 20, B: 200, A: 255})
	overlayData := solidPNG(t, 20, 20, color.NRGBA{R: 220, G: 30, B: 40, A: 128})
	base, err := OpenBuffer(baseData)
	if err != nil {
		t.Fatalf("open base: %v", err)
	}
	defer base.Close()
	overlay, err := OpenBuffer(overlayData)
	if err != nil {
		t.Fatalf("open overlay: %v", err)
	}
	defer overlay.Close()
	composited, err := base.Composite(overlay, 10, 10, CompositeOptions{})
	if err != nil {
		t.Fatalf("Composite: %v", err)
	}
	if composited.Size() != (Size{Width: 100, Height: 100}) {
		t.Fatalf("composite size = %+v", composited.Size())
	}
	compositedPNG, err := composited.Encode(Options{Type: FormatPNG})
	if err != nil {
		t.Fatalf("encode composite: %v", err)
	}
	composited.Close()
	pixel := decodePixel(t, compositedPNG, 15, 15)
	if pixel.R < 100 || pixel.G > 60 || pixel.B < 80 {
		t.Fatalf("composited pixel = %+v", pixel)
	}
	gravity, err := base.CompositeGravity(overlay, GravityCenter, CompositeOptions{})
	if err != nil {
		t.Fatalf("CompositeGravity: %v", err)
	}
	gravityPNG, err := gravity.Encode(Options{Type: FormatPNG})
	if err != nil {
		t.Fatalf("encode gravity composite: %v", err)
	}
	gravity.Close()
	center := decodePixel(t, gravityPNG, 50, 50)
	if center.R < 100 || center.G > 60 || center.B < 80 {
		t.Fatalf("gravity composited pixel = %+v", center)
	}
	opacity, err := base.Composite(overlay, 0, 0, CompositeOptions{Opacity: 0.25})
	if err != nil {
		t.Fatalf("opacity composite: %v", err)
	}
	opacityPNG, err := opacity.Encode(Options{Type: FormatPNG})
	if err != nil {
		t.Fatalf("encode opacity composite: %v", err)
	}
	opacity.Close()
	opacityPixel := decodePixel(t, opacityPNG, 5, 5)
	if opacityPixel.R > 120 {
		t.Fatalf("opacity pixel = %+v, expected mostly base", opacityPixel)
	}
	if _, err := base.Composite(overlay, 0, 0, CompositeOptions{Opacity: 2}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("invalid opacity error = %v", err)
	}
	joined, err := base.Join(overlay, JoinOptions{Direction: DirectionHorizontal, Shim: 5, Expand: true})
	if err != nil {
		t.Fatalf("Join: %v", err)
	}
	if joined.Size() != (Size{Width: 125, Height: 100}) {
		t.Fatalf("joined size = %+v", joined.Size())
	}
	joined.Close()
	stacked, err := base.Join(overlay, JoinOptions{Direction: DirectionVertical, Align: AlignCentre, Expand: true})
	if err != nil {
		t.Fatalf("vertical Join: %v", err)
	}
	if stacked.Size() != (Size{Width: 100, Height: 120}) {
		t.Fatalf("stacked size = %+v", stacked.Size())
	}
	stacked.Close()
	if !IsOperationSupported("text") {
		t.Skip("text operation is unavailable")
	}
	text, err := TextImage("Hi", TextOptions{Font: "sans 24", DPI: 72, Color: ColorWhite})
	if err != nil {
		t.Fatalf("TextImage: %v", err)
	}
	if text.Width() <= 0 || text.Height() <= 0 || text.Bands() != 4 {
		t.Fatalf("text image size=%+v bands=%d", text.Size(), text.Bands())
	}
	text.Close()
	drawn, err := base.DrawText("Hi", 5, 5, TextOptions{Font: "sans 24", Color: ColorWhite})
	if err != nil {
		t.Fatalf("DrawText: %v", err)
	}
	if drawn.Size() != base.Size() {
		t.Fatalf("draw text size = %+v", drawn.Size())
	}
	drawn.Close()
	if _, err := TextImage("   ", TextOptions{}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("empty text error = %v", err)
	}
}

func TestMetadataFieldsAndHandleQueries(t *testing.T) {
	source := encodeTestPNG(t, 18, 7, true)
	img, err := OpenBuffer(source)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer img.Close()
	if img.Bands() != 4 || img.Pages() < 1 || img.DensityX() <= 0 {
		t.Fatalf("handle queries bands=%d pages=%d density=%v", img.Bands(), img.Pages(), img.DensityX())
	}
	if err := img.SetStringField("x-test-string", "hello"); err != nil {
		t.Fatalf("SetStringField: %v", err)
	}
	if err := img.SetIntField("x-test-int", 42); err != nil {
		t.Fatalf("SetIntField: %v", err)
	}
	if err := img.SetDoubleField("x-test-double", 3.5); err != nil {
		t.Fatalf("SetDoubleField: %v", err)
	}
	if !img.HasField("x-test-string") {
		t.Fatal("expected x-test-string field")
	}
	fields, err := img.Fields()
	if err != nil {
		t.Fatalf("Fields: %v", err)
	}
	found := false
	for _, field := range fields {
		if field == "x-test-string" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Fields missing x-test-string: %v", fields)
	}
	if value, ok := img.StringField("x-test-string"); !ok || value != "hello" {
		t.Fatalf("StringField = %q %v", value, ok)
	}
	if value, ok := img.IntField("x-test-int"); !ok || value != 42 {
		t.Fatalf("IntField = %d %v", value, ok)
	}
	if value, ok := img.DoubleField("x-test-double"); !ok || value != 3.5 {
		t.Fatalf("DoubleField = %v %v", value, ok)
	}
	if err := img.RemoveField("x-test-string"); err != nil {
		t.Fatalf("RemoveField: %v", err)
	}
	if img.HasField("x-test-string") {
		t.Fatal("field was not removed")
	}
}

func TestOptionsFluentHelpers(t *testing.T) {
	source := encodeTestPNG(t, 30, 20, false)
	opts := Options{}.
		WithSize(15, 0).
		WithType(FormatJPEG).
		WithQuality(80).
		WithStripMetadata(true)
	out, err := Transform(source, opts)
	if err != nil {
		t.Fatalf("transform with fluent options: %v", err)
	}
	if DetectFormat(out) != FormatJPEG {
		t.Fatalf("format = %s", DetectFormat(out))
	}
	if size, _ := ReadSize(out); size.Width != 15 || size.Height != 10 {
		t.Fatalf("size = %+v", size)
	}
}

func TestPipelineFluentChain(t *testing.T) {
	source := encodeTestPNG(t, 80, 40, false)
	pipeline := NewPipeline(source, WithAccess(AccessSequential))
	defer pipeline.Close()
	out, err := pipeline.Resize(40, 0).Blur(1.2).Modulate(1.1, 0.9, 15).Encode(Options{Type: FormatJPEG, Quality: 80})
	if err != nil {
		t.Fatalf("pipeline encode: %v", err)
	}
	if DetectFormat(out) != FormatJPEG {
		t.Fatalf("pipeline format = %s", DetectFormat(out))
	}
	if size, _ := ReadSize(out); size.Width != 40 || size.Height != 20 {
		t.Fatalf("pipeline size = %+v", size)
	}
	cloned := pipeline.Clone()
	if cloned.Err() != nil {
		t.Fatalf("clone: %v", cloned.Err())
	}
	cloned.Close()
	broken := NewPipeline(source).Transform(Options{Width: -1})
	if !errors.Is(broken.Err(), ErrInvalidOption) {
		t.Fatalf("pipeline error = %v", broken.Err())
	}
	if _, err := broken.Encode(Options{}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("pipeline terminal error = %v", err)
	}
	broken.Close()
	fromGo := NewPipelineFromGoImage(image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	decoded, err := fromGo.ToGoImage()
	if err != nil {
		t.Fatalf("pipeline from go image: %v", err)
	}
	if decoded.Bounds().Dx() != 2 || decoded.Bounds().Dy() != 2 {
		t.Fatalf("pipeline go image bounds = %v", decoded.Bounds())
	}
	fromGo.Close()
	var buffer bytes.Buffer
	writer := NewPipeline(source)
	if err := writer.EncodeTo(&buffer, Options{Type: FormatPNG}); err != nil {
		t.Fatalf("pipeline EncodeTo: %v", err)
	}
	if DetectFormat(buffer.Bytes()) != FormatPNG {
		t.Fatalf("pipeline EncodeTo format = %s", DetectFormat(buffer.Bytes()))
	}
	writer.Close()
	outputPath := filepath.Join(t.TempDir(), "pipeline.png")
	saver := NewPipeline(source)
	if err := saver.SaveFile(outputPath, Options{Type: FormatPNG}); err != nil {
		t.Fatalf("pipeline SaveFile: %v", err)
	}
	saver.Close()
}

func TestExtendedFormatParsingAndEncoding(t *testing.T) {
	if parsed, ok := ParseFormat("JPEG2000"); !ok || parsed != FormatJP2 {
		t.Fatalf("ParseFormat JPEG2000 = %v %v", parsed, ok)
	}
	if parsed, ok := ParseFormat("pgm"); !ok || parsed != FormatPPM {
		t.Fatalf("ParseFormat pgm = %v %v", parsed, ok)
	}
	if detected := DetectFormat([]byte("P6\n1 1\n255\n")); detected != FormatPPM {
		t.Fatalf("DetectFormat PPM = %s", detected)
	}
	header := []byte{0x00, 0x00, 0x00, 0x0C, 0x6A, 0x50, 0x20, 0x20, 0x0D, 0x0A, 0x87, 0x0A}
	if detected := DetectFormat(header); detected != FormatJP2 {
		t.Fatalf("DetectFormat JP2 = %s", detected)
	}
	source := encodeTestPNG(t, 16, 12, false)
	for _, format := range []Format{FormatPPM, FormatJP2} {
		if !IsSaveSupported(format) || !TrySaveSupport(format) {
			t.Logf("skipping unsupported format %s", format)
			continue
		}
		out, err := Convert(source, format)
		if err != nil {
			t.Fatalf("convert %s: %v", format, err)
		}
		if detected := DetectFormat(out); detected != format {
			t.Fatalf("converted %s detected as %s", format, detected)
		}
		if size, err := ReadSize(out); err != nil || size.Width != 16 || size.Height != 12 {
			t.Fatalf("%s size = %+v err=%v", format, size, err)
		}
	}
	if !strings.Contains(FormatPPM.MIME(), "portable") || FormatJP2.Extension() != "jp2" {
		t.Fatal("unexpected extended format metadata")
	}
}

func TestHandleGeometryHelpersAndPipelineSmartCrop(t *testing.T) {
	source := encodeTestPNG(t, 80, 40, false)
	img, err := OpenBuffer(source)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer img.Close()
	resized, err := img.Resize(40, 0)
	if err != nil {
		t.Fatalf("Resize: %v", err)
	}
	if resized.Size() != (Size{Width: 40, Height: 20}) {
		t.Fatalf("Resize size = %+v", resized.Size())
	}
	resized.Close()
	rotated, err := img.Rotate(Angle90)
	if err != nil {
		t.Fatalf("Rotate: %v", err)
	}
	if rotated.Size() != (Size{Width: 40, Height: 80}) {
		t.Fatalf("Rotate size = %+v", rotated.Size())
	}
	rotated.Close()
	degrees, err := img.RotateDegrees(30)
	if err != nil {
		t.Fatalf("RotateDegrees: %v", err)
	}
	degrees.Close()
	flipped, err := img.Flip(DirectionVertical)
	if err != nil {
		t.Fatalf("Flip: %v", err)
	}
	if flipped.Size() != img.Size() {
		t.Fatalf("Flip size = %+v", flipped.Size())
	}
	flipped.Close()
	blurred, err := img.Blur(1.5)
	if err != nil {
		t.Fatalf("Blur: %v", err)
	}
	blurred.Close()
	sharpened, err := img.Sharpen(Sharpen{Radius: 2, Y2: 1, Y3: 1, M1: 0.5, M2: 0.5})
	if err != nil {
		t.Fatalf("Sharpen: %v", err)
	}
	sharpened.Close()
	smart, err := img.SmartCrop(20, 10)
	if err != nil {
		t.Fatalf("SmartCrop: %v", err)
	}
	if smart.Size() != (Size{Width: 20, Height: 10}) {
		t.Fatalf("SmartCrop size = %+v", smart.Size())
	}
	smart.Close()
	pipeline := NewPipeline(source).SmartCrop(20, 10)
	defer pipeline.Close()
	if pipeline.Image() == nil || pipeline.Image().Size() != (Size{Width: 20, Height: 10}) {
		t.Fatalf("pipeline SmartCrop image = %+v err=%v", pipeline.Image(), pipeline.Err())
	}
}

func TestTextImageColorAndAlpha(t *testing.T) {
	if !IsOperationSupported("text") {
		t.Skip("text operation is unavailable")
	}
	text, err := TextImage("A", TextOptions{Font: "sans Bold 48", DPI: 72, Color: Color{R: 255, G: 0, B: 0}})
	if err != nil {
		t.Fatalf("TextImage: %v", err)
	}
	defer text.Close()
	decoded, err := text.ToGoImage()
	if err != nil {
		t.Fatalf("ToGoImage: %v", err)
	}
	bounds := decoded.Bounds()
	opaqueFound := false
	for y := bounds.Min.Y; y < bounds.Max.Y && !opaqueFound; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if pixel.A > 0 {
				opaqueFound = true
				if pixel.R == 0 {
					t.Fatalf("text pixel has no red channel: %+v", pixel)
				}
				break
			}
		}
	}
	if !opaqueFound {
		t.Fatal("text image has no opaque pixels")
	}
}

func TestCloneHasIndependentMetadata(t *testing.T) {
	source := encodeTestPNG(t, 8, 8, false)
	img, err := OpenBuffer(source)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer img.Close()
	clone, err := img.Clone()
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	defer clone.Close()
	if err := clone.SetStringField("x-clone", "yes"); err != nil {
		t.Fatalf("SetStringField on clone: %v", err)
	}
	if img.HasField("x-clone") {
		t.Fatal("metadata mutation leaked to the original image")
	}
	if value, ok := clone.StringField("x-clone"); !ok || value != "yes" {
		t.Fatalf("clone field = %q %v", value, ok)
	}
}

func TestExtendedInterpretationMetadata(t *testing.T) {
	cases := map[Interpretation]string{
		InterpretationHistogram: "histogram",
		InterpretationLCH:       "lch",
		InterpretationHSV:       "hsv",
		InterpretationOKLAB:     "oklab",
		InterpretationOKLCH:     "oklch",
	}
	for interpretation, want := range cases {
		if got := interpretation.String(); got != want {
			t.Errorf("Interpretation.String() = %q, want %q", got, want)
		}
	}
	if BlendOver != 0 {
		t.Fatalf("BlendOver must be the zero value, got %d", BlendOver)
	}
}

func TestPureGoCodecRoundTripsAndEdgeCases(t *testing.T) {
	// Binary PPM whose first raster byte is whitespace must not be truncated.
	ppmData := append([]byte("P5\n1 1\n255\n"), 10)
	ppmImage, err := OpenBuffer(ppmData)
	if err != nil {
		t.Fatalf("open P5 with whitespace pixel: %v", err)
	}
	pixel, err := ppmImage.ToGoImage()
	if err != nil {
		t.Fatalf("P5 ToGoImage: %v", err)
	}
	if r, _, _, _ := pixel.At(0, 0).RGBA(); r>>8 != 10 {
		t.Fatalf("P5 pixel = %d, want 10", r>>8)
	}
	ppmImage.Close()

	// Exact pixel round-trips for the pure-Go lossless codecs.
	source := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(20 + x*40), G: uint8(30 + y*60), B: 140, A: uint8(100 + x*30)})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatalf("encode source: %v", err)
	}
	for _, format := range []Format{FormatPNG, FormatBMP, FormatPPM, FormatQOI, FormatTIFF} {
		if !IsSaveSupported(format) || !TrySaveSupport(format) {
			t.Logf("skipping unsupported format %s", format)
			continue
		}
		encoded, err := Transform(buffer.Bytes(), Options{Type: format})
		if err != nil {
			t.Fatalf("encode %s: %v", format, err)
		}
		img, err := OpenBuffer(encoded)
		if err != nil {
			t.Fatalf("decode %s: %v", format, err)
		}
		back, err := img.ToGoImage()
		if err != nil {
			img.Close()
			t.Fatalf("ToGoImage %s: %v", format, err)
		}
		got := color.NRGBAModel.Convert(back.At(2, 1)).(color.NRGBA)
		want := source.NRGBAAt(2, 1)
		if got != want {
			img.Close()
			t.Fatalf("%s pixel = %+v, want %+v", format, got, want)
		}
		img.Close()
	}

	// Grayscale round-trip through TIFF keeps a single band.
	gray := image.NewGray(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			gray.SetGray(x, y, color.Gray{Y: uint8(40 + x*50 + y*20)})
		}
	}
	var grayBuffer bytes.Buffer
	if err := png.Encode(&grayBuffer, gray); err != nil {
		t.Fatalf("encode gray png: %v", err)
	}
	tiffData, err := Transform(grayBuffer.Bytes(), Options{Type: FormatTIFF})
	if err != nil {
		t.Fatalf("encode gray tiff: %v", err)
	}
	grayTIFF, err := OpenBuffer(tiffData)
	if err != nil {
		t.Fatalf("decode gray tiff: %v", err)
	}
	if grayTIFF.Bands() != 1 {
		t.Fatalf("gray TIFF bands = %d, want 1", grayTIFF.Bands())
	}
	grayTIFF.Close()
	for _, format := range []Format{FormatBMP, FormatPPM, FormatQOI, FormatJPEG} {
		if !IsSaveSupported(format) || !TrySaveSupport(format) {
			continue
		}
		if _, err := Transform(grayBuffer.Bytes(), Options{Type: format}); err != nil {
			t.Fatalf("encode grayscale %s: %v", format, err)
		}
	}
}

func TestCompositeBlendModesAndGrayscaleJoin(t *testing.T) {
	baseData := solidPNG(t, 16, 16, color.NRGBA{R: 200, G: 60, B: 40, A: 255})
	overlayData := solidPNG(t, 8, 8, color.NRGBA{R: 40, G: 120, B: 220, A: 180})
	base, err := OpenBuffer(baseData)
	if err != nil {
		t.Fatalf("open base: %v", err)
	}
	defer base.Close()
	overlay, err := OpenBuffer(overlayData)
	if err != nil {
		t.Fatalf("open overlay: %v", err)
	}
	defer overlay.Close()
	for mode := BlendOver; mode <= BlendLuminosity; mode++ {
		out, err := base.Composite(overlay, 4, 4, CompositeOptions{BlendMode: mode})
		if err != nil {
			t.Fatalf("blend mode %d: %v", mode, err)
		}
		if out.Size() != base.Size() {
			t.Fatalf("blend mode %d size = %+v", mode, out.Size())
		}
		if _, err := out.Encode(Options{Type: FormatPNG}); err != nil {
			out.Close()
			t.Fatalf("encode blend mode %d: %v", mode, err)
		}
		out.Close()
	}
	if _, err := base.Composite(overlay, 0, 0, CompositeOptions{BlendMode: BlendMode(999)}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("invalid blend mode error = %v", err)
	}

	// Build a real grayscale image and join it with an RGB image.
	grayCanvas := image.NewGray(image.Rect(0, 0, 10, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 10; x++ {
			grayCanvas.SetGray(x, y, color.Gray{Y: uint8(x * 20)})
		}
	}
	var grayBuffer bytes.Buffer
	if err := png.Encode(&grayBuffer, grayCanvas); err != nil {
		t.Fatalf("encode gray: %v", err)
	}
	grayImage, err := OpenBuffer(grayBuffer.Bytes())
	if err != nil {
		t.Fatalf("open gray: %v", err)
	}
	defer grayImage.Close()
	colorImage, err := OpenBuffer(solidPNG(t, 10, 6, color.NRGBA{R: 10, G: 20, B: 30, A: 255}))
	if err != nil {
		t.Fatalf("open color: %v", err)
	}
	defer colorImage.Close()
	joined, err := grayImage.Join(colorImage, JoinOptions{Direction: DirectionHorizontal, Expand: true})
	if err != nil {
		t.Fatalf("grayscale join: %v", err)
	}
	if joined.Size() != (Size{Width: 20, Height: 6}) {
		t.Fatalf("grayscale join size = %+v", joined.Size())
	}
	joined.Close()
}

func TestOwnWebPEncodeDecode(t *testing.T) {
	if !IsSaveSupported(FormatWebP) || !TrySaveSupport(FormatWebP) {
		t.Fatal("WebP support must be available")
	}
	source := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 12; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(20 + x*15), G: uint8(30 + y*20), B: 120, A: uint8(80 + x*10)})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatalf("encode source: %v", err)
	}
	webpData, err := Transform(buffer.Bytes(), Options{Type: FormatWebP, Lossless: true, Quality: 80})
	if err != nil {
		t.Fatalf("encode WebP: %v", err)
	}
	if DetectFormat(webpData) != FormatWebP {
		t.Fatalf("WebP format = %s", DetectFormat(webpData))
	}
	img, err := OpenBuffer(webpData)
	if err != nil {
		t.Fatalf("decode WebP: %v", err)
	}
	defer img.Close()
	meta, err := img.Metadata()
	if err != nil {
		t.Fatalf("WebP metadata: %v", err)
	}
	if meta.Format != FormatWebP || meta.Size != (Size{Width: 12, Height: 8}) || !meta.Alpha || meta.Loader != "webpload" {
		t.Fatalf("WebP metadata = %+v", meta)
	}
	decoded, err := img.ToGoImage()
	if err != nil {
		t.Fatalf("WebP ToGoImage: %v", err)
	}
	got := color.NRGBAModel.Convert(decoded.At(4, 3)).(color.NRGBA)
	want := source.NRGBAAt(4, 3)
	if got != want {
		t.Fatalf("WebP pixel = %+v, want %+v", got, want)
	}
	// Non-lossless options still produce a valid lossless VP8L file in this
	// pure-Go implementation.
	other, err := Transform(buffer.Bytes(), Options{Type: FormatWebP, Quality: 70, Speed: 2})
	if err != nil {
		t.Fatalf("encode WebP with default options: %v", err)
	}
	if DetectFormat(other) != FormatWebP {
		t.Fatalf("default WebP format = %s", DetectFormat(other))
	}
	if size, err := ReadSize(other); err != nil || size != (Size{Width: 12, Height: 8}) {
		t.Fatalf("default WebP size = %+v err=%v", size, err)
	}
}

func TestOwnSVGDecodeRendering(t *testing.T) {
	if !IsLoadSupported(FormatSVG) {
		t.Fatal("SVG loading must be available")
	}
	if IsSaveSupported(FormatSVG) {
		t.Fatal("SVG saving must remain unsupported")
	}
	svg := `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10" viewBox="0 0 20 10">
  <defs>
    <linearGradient id="grad" x1="0" y1="0" x2="1" y2="0">
      <stop offset="0" stop-color="#ff0000"/>
      <stop offset="1" stop-color="#00ff00"/>
    </linearGradient>
  </defs>
  <rect x="0" y="0" width="10" height="10" fill="url(#grad)"/>
  <circle cx="15" cy="5" r="4" fill="#0000ff"/>
  <path d="M1 9 L5 9 L3 6 Z" fill="#ffffff"/>
</svg>`
	img, err := OpenBuffer([]byte(svg))
	if err != nil {
		t.Fatalf("open SVG: %v", err)
	}
	defer img.Close()
	if img.Format() != FormatSVG || img.Size() != (Size{Width: 20, Height: 10}) {
		t.Fatalf("SVG format=%s size=%+v", img.Format(), img.Size())
	}
	decoded, err := img.ToGoImage()
	if err != nil {
		t.Fatalf("SVG ToGoImage: %v", err)
	}
	red := color.NRGBAModel.Convert(decoded.At(1, 5)).(color.NRGBA)
	if red.R < 150 || red.G > 100 || red.B > 80 {
		t.Fatalf("SVG gradient start pixel = %+v, want red-ish", red)
	}
	blue := color.NRGBAModel.Convert(decoded.At(15, 5)).(color.NRGBA)
	if blue.B < 200 || blue.R > 50 || blue.G > 50 {
		t.Fatalf("SVG circle pixel = %+v, want blue", blue)
	}
	white := color.NRGBAModel.Convert(decoded.At(3, 8)).(color.NRGBA)
	if white.R < 200 || white.G < 200 || white.B < 200 {
		t.Fatalf("SVG path pixel = %+v, want white", white)
	}
	scaled, err := OpenBuffer([]byte(svg), WithLoaderOptions("scale=2"))
	if err != nil {
		t.Fatalf("open scaled SVG: %v", err)
	}
	if scaled.Size() != (Size{Width: 40, Height: 20}) {
		scaled.Close()
		t.Fatalf("scaled SVG size = %+v", scaled.Size())
	}
	scaled.Close()
	meta, err := ReadMetadata([]byte(svg))
	if err != nil || meta.Format != FormatSVG || meta.Size != (Size{Width: 20, Height: 10}) || meta.Loader != "svgload" {
		t.Fatalf("SVG metadata = %+v err=%v", meta, err)
	}
}

func TestOwnWebPDecodesExternalLossless(t *testing.T) {
	const fixture = "UklGRggBAABXRUJQVlA4WAoAAAAYAAAABwAABwAAVlA4TCgAAAAvB8ABELkyRPQ/dhHR/wBhtlFJzh90ryMYjyETCKQ4gymfAK56gP4DRVhJRroAAABFeGlmAABJSSoACAAAAAYAEgEDAAEAAAABAAAAGgEFAAEAAABWAAAAGwEFAAEAAABeAAAAKAEDAAEAAAACAAAAEwIDAAEAAAABAAAAaYcEAAEAAABmAAAAAAAAAC8ZAQDoAwAALxkBAOgDAAAGAACQBwAEAAAAMDIxMAGRBwAEAAAAAQIDAACgBwAEAAAAMDEwMAGgAwABAAAA//8AAAKgBAABAAAACAAAAAOgBAABAAAACAAAAAAAAAA="
	data, err := base64.StdEncoding.DecodeString(fixture)
	if err != nil {
		t.Fatalf("decode fixture base64: %v", err)
	}
	img, err := OpenBuffer(data)
	if err != nil {
		t.Fatalf("open external lossless WebP: %v", err)
	}
	defer img.Close()
	if img.Format() != FormatWebP || img.Size() != (Size{Width: 8, Height: 8}) {
		t.Fatalf("external WebP format=%s size=%+v", img.Format(), img.Size())
	}
	decoded, err := img.ToGoImage()
	if err != nil {
		t.Fatalf("external WebP ToGoImage: %v", err)
	}
	pixel := color.NRGBAModel.Convert(decoded.At(1, 1)).(color.NRGBA)
	if pixel.R != 30 || pixel.G != 30 || pixel.B != 100 || pixel.A != 115 {
		t.Fatalf("external WebP pixel = %+v, want {30 30 100 115}", pixel)
	}
}

func TestJPEGOrientationMetadataPreserveAndStrip(t *testing.T) {
	base := encodeTestJPEG(t, 20, 10)
	tagged := withTestEXIFOrientation(t, base, 1)
	kept, err := Transform(tagged, Options{Type: FormatJPEG, StripMetadata: false, Quality: 80})
	if err != nil {
		t.Fatalf("preserve transform: %v", err)
	}
	meta, err := ReadMetadata(kept)
	if err != nil {
		t.Fatalf("read kept metadata: %v", err)
	}
	if meta.Orientation != 1 {
		t.Fatalf("kept orientation = %d, want 1", meta.Orientation)
	}
	stripped, err := Transform(tagged, Options{Type: FormatJPEG, StripMetadata: true, Quality: 80})
	if err != nil {
		t.Fatalf("strip transform: %v", err)
	}
	meta, err = ReadMetadata(stripped)
	if err != nil {
		t.Fatalf("read stripped metadata: %v", err)
	}
	if meta.Orientation != 0 {
		t.Fatalf("stripped orientation = %d, want 0", meta.Orientation)
	}
	rotated := withTestEXIFOrientation(t, base, 6)
	oriented, err := Transform(rotated, Options{Type: FormatJPEG, StripMetadata: false, Quality: 80})
	if err != nil {
		t.Fatalf("auto-orient transform: %v", err)
	}
	meta, err = ReadMetadata(oriented)
	if err != nil {
		t.Fatalf("read oriented metadata: %v", err)
	}
	if meta.Orientation != 0 {
		t.Fatalf("auto-oriented output orientation = %d, want 0", meta.Orientation)
	}
}
