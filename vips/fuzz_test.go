package vips_test

import (
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func FuzzDetectFormat(f *testing.F) {
	f.Add([]byte{0xFF, 0xD8, 0xFF, 0xE0})
	f.Add([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
	f.Add([]byte("GIF89a"))
	f.Add([]byte("%PDF-1.7"))
	f.Add([]byte("RIFF\x00\x00\x00\x00WEBP"))
	f.Add([]byte("qoif\x00\x00"))
	f.Add([]byte("P6\n1 1\n255\n"))
	f.Add([]byte{0x00, 0x00, 0x00, 0x0C, 0x6A, 0x50, 0x20, 0x20, 0x0D, 0x0A, 0x87, 0x0A})
	f.Add([]byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	f.Add([]byte("not an image"))
	f.Fuzz(func(t *testing.T, data []byte) {
		format := vips.DetectFormat(data)
		if format.String() == "" {
			t.Fatal("format name is empty")
		}
		_ = vips.IsSVG(data)
		_, _ = vips.FormatFromExtension(string(data))
		_, _ = vips.ParseFormat(string(data))
	})
}
