package vips_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func benchmarkCompareSource(b *testing.B) (*vips.Image, *vips.Image) {
	b.Helper()
	const width, height = 1024, 1024
	firstCanvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	secondCanvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	state := uint32(0x12345678)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r := compareNextByte(&state)
			g := compareNextByte(&state)
			blue := compareNextByte(&state)
			firstCanvas.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: blue, A: 255})
			if compareNextByte(&state)%16 == 0 {
				r ^= 0x0F
				g ^= 0x08
			}
			secondCanvas.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: blue, A: 255})
		}
	}
	first, err := vips.OpenGoImage(firstCanvas)
	if err != nil {
		b.Fatalf("open first benchmark image: %v", err)
	}
	second, err := vips.OpenGoImage(secondCanvas)
	if err != nil {
		_ = first.Close()
		b.Fatalf("open second benchmark image: %v", err)
	}
	b.Cleanup(func() {
		_ = first.Close()
		_ = second.Close()
	})
	if first.Bands() != 3 || second.Bands() != 3 {
		b.Fatalf("benchmark image bands = %d/%d, want 3/3", first.Bands(), second.Bands())
	}
	return first, second
}

func BenchmarkCompareMetrics1024x1024RGB(b *testing.B) {
	first, second := benchmarkCompareSource(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := first.Compare(second, vips.CompareOptions{})
		if err != nil {
			b.Fatal(err)
		}
		if result.Diff != nil {
			b.Fatal("unexpected diff image")
		}
	}
}

func BenchmarkCompareWithDiff1024x1024RGB(b *testing.B) {
	first, second := benchmarkCompareSource(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := first.Compare(second, vips.CompareOptions{ComputeDiff: true})
		if err != nil {
			b.Fatal(err)
		}
		if result.Diff == nil {
			b.Fatal("missing diff image")
		}
		if err := result.Diff.Close(); err != nil {
			b.Fatal(err)
		}
	}
}
