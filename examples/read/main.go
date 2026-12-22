// Command read prints metadata, EXIF fields and format capabilities for an
// image file. With no argument it writes a temporary PNG and reads it back.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"github.com/IvanDec0/go-vips/vips"
)

func main() {
	path := ""
	if len(os.Args) > 1 {
		path = os.Args[1]
	} else {
		dir, err := os.MkdirTemp("", "go-vips-read")
		if err != nil {
			fatal(err)
		}
		defer os.RemoveAll(dir)
		path = filepath.Join(dir, "sample.png")
		if err := os.WriteFile(path, samplePNG(), 0o644); err != nil {
			fatal(err)
		}
	}
	meta, err := vips.ReadMetadataFile(path)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("format:      %s (%s, %s)\n", meta.Format, meta.Format.Extension(), meta.Format.MIME())
	fmt.Printf("size:        %dx%d\n", meta.Size.Width, meta.Size.Height)
	fmt.Printf("channels:    %d (alpha=%v, profile=%v)\n", meta.Channels, meta.Alpha, meta.Profile)
	fmt.Printf("colourspace: %s\n", meta.Colourspace)
	fmt.Printf("pages:       %d\n", meta.Pages)
	fmt.Printf("loader:      %s\n", meta.Loader)
	fmt.Printf("libvips:     %s\n", vips.Version())
	fmt.Printf("supports:    load=%v save=%v\n", vips.IsLoadSupported(meta.Format), vips.IsSaveSupported(meta.Format))
}

func samplePNG() []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 5), B: 90, A: 255})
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
