// Command pipeline demonstrates the fluent Pipeline builder: resize, blur,
// colour modulation, text overlay and JPEG encoding.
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
	out := "pipeline.jpg"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	source := makeSamplePNG(640, 360)
	pipeline := vips.NewPipeline(source, vips.WithAccess(vips.AccessSequential))
	defer pipeline.Close()

	output, err := pipeline.
		Resize(320, 0).
		Blur(1.5).
		Modulate(1.1, 0.85, 20).
		DrawText("go-vips", 16, 16, vips.TextOptions{
			Font:  "sans Bold 22",
			Color: vips.ColorWhite,
		}).
		Encode(vips.Options{Type: vips.FormatJPEG, Quality: 84})
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(out, output, 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("wrote %s (%s, %d bytes)\n", out, vips.DetectFormat(output), len(output))
}

func makeSamplePNG(width, height int) []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 7) % 256),
				G: uint8((y * 5) % 256),
				B: 120,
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
