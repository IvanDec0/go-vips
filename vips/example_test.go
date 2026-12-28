package vips_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"log"

	"github.com/IvanDec0/go-vips/vips"
)

func examplePNG() []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, 160, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 160; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y * 2), B: 180, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		panic(err)
	}
	return buffer.Bytes()
}

func examplePNGWithComment() []byte {
	data := examplePNG()
	ihdrEnd := 8 + 12 + int(binary.BigEndian.Uint32(data[8:12]))
	payload := append([]byte("Comment\x00"), []byte("private metadata")...)
	chunk := make([]byte, 0, 12+len(payload))
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
	chunk = append(chunk, header[:]...)
	chunk = append(chunk, "tEXt"...)
	chunk = append(chunk, payload...)
	binary.BigEndian.PutUint32(header[:], crc32.ChecksumIEEE(chunk[4:]))
	chunk = append(chunk, header[:]...)
	out := make([]byte, 0, len(data)+len(chunk))
	out = append(out, data[:ihdrEnd]...)
	out = append(out, chunk...)
	out = append(out, data[ihdrEnd:]...)
	return out
}

func ExampleProbeMetadata() {
	report, err := vips.ProbeMetadata(examplePNG())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(report.Format, report.Width, report.Height, report.XMP.Present)
	// Output: png 160 90 false
}

func ExampleScrubMetadata() {
	out, report, err := vips.ScrubMetadata(examplePNGWithComment(), vips.ScrubOptions{})
	if err != nil {
		log.Fatal(err)
	}
	probed, err := vips.ProbeMetadata(out)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(vips.DetectFormat(out), report.RemovedKinds == vips.MetadataComments, len(probed.Comments), probed.Width, probed.Height)
	// Output: png true 0 160 90
}

func ExampleTransform() {
	out, err := vips.Transform(examplePNG(), vips.Options{
		Width:   80,
		Type:    vips.FormatJPEG,
		Quality: 80,
	})
	if err != nil {
		log.Fatal(err)
	}
	size, err := vips.ReadSize(out)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(vips.DetectFormat(out), size.Width, size.Height)
	// Output: jpeg 80 45
}

func ExampleImage_Encode() {
	img, err := vips.OpenBuffer(examplePNG())
	if err != nil {
		log.Fatal(err)
	}
	defer img.Close()

	meta, err := img.Metadata()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(meta.Format, meta.Size.Width, meta.Size.Height, meta.Alpha)
	// Output: png 160 90 false
}

func ExamplePipeline() {
	pipeline := vips.NewPipeline(examplePNG(), vips.WithAccess(vips.AccessSequential))
	defer pipeline.Close()

	out, err := pipeline.
		Resize(40, 0).
		Blur(1).
		Modulate(1.1, 0.9, 15).
		Encode(vips.Options{Type: vips.FormatPNG})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(vips.DetectFormat(out), pipeline.Err() == nil)
	// Output: png true
}

func ExampleOpenGoImage() {
	source := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	source.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	img, err := vips.OpenGoImage(source)
	if err != nil {
		log.Fatal(err)
	}
	defer img.Close()

	out, err := img.Encode(vips.Options{Type: vips.FormatJPEG, Quality: 85})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(vips.DetectFormat(out), img.Size().Width, img.Size().Height)
	// Output: jpeg 8 4
}
