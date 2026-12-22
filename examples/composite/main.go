// Command composite builds a small montage: composite a translucent badge and
// text over a background, join it with a second panel and write a PNG.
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
	out := "composite.png"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	base, err := vips.OpenBuffer(makePanelPNG(320, 200, color.NRGBA{R: 24, G: 52, B: 110, A: 255}))
	if err != nil {
		fatal(err)
	}
	defer base.Close()
	badge, err := vips.OpenBuffer(makePanelPNG(96, 40, color.NRGBA{R: 240, G: 170, B: 30, A: 200}))
	if err != nil {
		fatal(err)
	}
	defer badge.Close()

	withBadge, err := base.CompositeGravity(badge, vips.GravitySouth, vips.CompositeOptions{Opacity: 0.85})
	if err != nil {
		fatal(err)
	}
	defer withBadge.Close()
	withText, err := withBadge.DrawText("go-vips", 20, 20, vips.TextOptions{
		Font:  "sans Bold 28",
		Color: vips.ColorWhite,
	})
	if err != nil {
		fatal(err)
	}
	defer withText.Close()

	second, err := vips.OpenBuffer(makePanelPNG(160, 200, color.NRGBA{R: 30, G: 120, B: 90, A: 255}))
	if err != nil {
		fatal(err)
	}
	defer second.Close()
	joined, err := withText.Join(second, vips.JoinOptions{Direction: vips.DirectionHorizontal, Shim: 8, Expand: true})
	if err != nil {
		fatal(err)
	}
	defer joined.Close()

	data, err := joined.Encode(vips.Options{Type: vips.FormatPNG})
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("wrote %s (%dx%d)\n", out, joined.Width(), joined.Height())
}

func makePanelPNG(width, height int, c color.NRGBA) []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, c)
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
