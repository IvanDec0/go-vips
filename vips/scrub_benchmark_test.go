package vips_test

import (
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func benchmarkScrubWebPFixture() []byte {
	return probeWebPRIFF(
		probeWebPChunk("VP8X", probeVP8X(0x3C, 1200, 800)),
		probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), scrubExifTIFF()...)),
		probeWebPChunk("XMP ", []byte(probeTestXMP)),
		probeWebPChunk("ICCP", probeTestICC()),
		probeWebPChunk("VP8L", probeVP8LHeader(1200, 800, true)),
	)
}

func BenchmarkScrubMetadataJPEG(b *testing.B) {
	source := benchmarkProbeJPEGFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.ScrubMetadata(source, vips.ScrubOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScrubMetadataPNG(b *testing.B) {
	source := benchmarkProbePNGFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.ScrubMetadata(source, vips.ScrubOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScrubMetadataWebP(b *testing.B) {
	source := benchmarkScrubWebPFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.ScrubMetadata(source, vips.ScrubOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScrubMetadataLargeJPEG(b *testing.B) {
	source := benchmarkLargeJPEGFixture(8 << 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.ScrubMetadata(source, vips.ScrubOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}
