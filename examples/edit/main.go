// Command edit generates a sample PNG, writes descriptive XMP metadata and
// prints the re-probed metadata fields.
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
	out := "metadata.png"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	source := makeGradientPNG(160, 90)
	title := "Gradient sample"
	creator := "go-vips"
	description := "Generated example image with descriptive metadata"
	keywords := []string{"example", "gradient", "metadata"}
	created := "2026-12-28T10:00:00Z"
	edited, report, err := vips.EditMetadata(source, vips.MetadataEdit{
		Title:       &title,
		Creator:     &creator,
		Description: &description,
		Keywords:    &keywords,
		DateCreated: &created,
	})
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(out, edited, 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("wrote %s (%s, %d bytes)\n", out, vips.DetectFormat(edited), len(edited))
	fmt.Printf("title: %s\n", report.XMP.Title)
	fmt.Printf("creator: %s\n", report.XMP.Creator)
	fmt.Printf("description: %s\n", report.XMP.Description)
	fmt.Printf("keywords: %v\n", report.XMP.Keywords)
	fmt.Printf("created: %s\n", report.XMP.DateCreated)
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
