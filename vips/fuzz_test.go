package vips_test

import (
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func FuzzProbeMetadata(f *testing.F) {
	for _, seed := range probeFuzzSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		report, err := vips.ProbeMetadata(data)
		if err != nil {
			if report != nil {
				t.Fatalf("report returned alongside error: %v", err)
			}
			return
		}
		if report == nil {
			t.Fatal("nil report without error")
		}
		if report.Format == vips.FormatUnknown {
			t.Fatal("successful report has unknown format")
		}
		if report.Width < 0 || report.Height < 0 {
			t.Fatalf("negative dimensions %dx%d", report.Width, report.Height)
		}
		if len(report.XMP.XML) > 1<<20 {
			t.Fatalf("XMP XML length %d exceeds cap", len(report.XMP.XML))
		}
		for _, comment := range report.Comments {
			if len(comment) > 64<<10 {
				t.Fatalf("comment length %d exceeds cap", len(comment))
			}
		}
		for _, entry := range report.Text {
			if len(entry.Text) > 256<<10 {
				t.Fatalf("text entry length %d exceeds cap", len(entry.Text))
			}
		}
	})
}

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
