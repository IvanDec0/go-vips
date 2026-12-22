// Command basic generates a gradient PNG, resizes it and converts it to WebP.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"github.com/IvanDec0/go-vips/vips"
)

func main() {
	out := "basic.webp"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	source := makeGradientPNG(480, 270)
	meta, err := vips.ReadMetadata(source)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("source: %s %dx%d %d channels\n", meta.Format, meta.Size.Width, meta.Size.Height, meta.Channels)

	data, err := vips.Transform(source, vips.Options{
		Width:         240,
		Type:          vips.FormatWebP,
		Quality:       82,
		StripMetadata: true,
	})
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("wrote %s (%s, %d bytes)\n", out, vips.DetectFormat(data), len(data))
}

func makeGradientPNG(width, height int) []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 255 / width),
				G: uint8(y * 255 / height),
				B: 170,
				A: 255,
			})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		panic(err)
	}
	return buffer.Bytes()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
