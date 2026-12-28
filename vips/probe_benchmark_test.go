package vips_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func benchmarkProbeJPEGFixture() []byte {
	exif := probeDefaultTIFF(binary.LittleEndian)
	return probeBuildJPEG(exif, []byte(probeTestXMP), probeIPTCData(), probeTestICC(), "benchmark comment", 1200, 800)
}

func benchmarkProbePNGFixture() []byte {
	exif := probeDefaultTIFF(binary.LittleEndian)
	return probeBuildPNG(1200, 800, exif, []byte(probeTestXMP), "benchmark comment", "Description", "compressed description", probeTestICC())
}

func benchmarkLargeJPEGFixture(payloadBytes int) []byte {
	base := probeBuildJPEG(probeDefaultTIFF(binary.LittleEndian), []byte(probeTestXMP), probeIPTCData(), probeTestICC(), "benchmark comment", 4000, 3000)
	out := make([]byte, 0, len(base)+payloadBytes)
	out = append(out, base...)
	out = append(out, bytes.Repeat([]byte{0x55}, payloadBytes)...)
	return out
}

func benchmarkLargePNGFixture(payloadBytes int) []byte {
	out := append([]byte(nil), probePNGSignature...)
	out = append(out, probePNGIHDR(4000, 3000)...)
	out = append(out, probePNGChunk("tEXt", probePNGTextPayload("Comment", "large png"))...)
	idat := make([]byte, 8+payloadBytes+4)
	binary.BigEndian.PutUint32(idat[0:4], uint32(payloadBytes))
	copy(idat[4:8], "IDAT")
	out = append(out, idat...)
	out = append(out, probePNGChunk("IEND", nil)...)
	return out
}

func BenchmarkProbeMetadataJPEG(b *testing.B) {
	source := benchmarkProbeJPEGFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vips.ProbeMetadata(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkProbeMetadataPNG(b *testing.B) {
	source := benchmarkProbePNGFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vips.ProbeMetadata(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkProbeMetadataLargeJPEG(b *testing.B) {
	source := benchmarkLargeJPEGFixture(8 << 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vips.ProbeMetadata(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkProbeMetadataLargePNG(b *testing.B) {
	source := benchmarkLargePNGFixture(8 << 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vips.ProbeMetadata(source); err != nil {
			b.Fatal(err)
		}
	}
}
