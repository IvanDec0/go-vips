package vips_test

import (
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func benchmarkEditMetadataFixture() vips.MetadataEdit {
	creator := "Benchmark Creator"
	copyright := "Benchmark Copyright"
	title := "Benchmark Title"
	description := "Benchmark Description"
	keywords := []string{"benchmark", "metadata", "xmp"}
	created := "2026-12-28T10:00:00Z"
	modified := "2026-12-29T10:00:00Z"
	return vips.MetadataEdit{
		Creator:      &creator,
		Copyright:    &copyright,
		Title:        &title,
		Description:  &description,
		Keywords:     &keywords,
		DateCreated:  &created,
		DateModified: &modified,
	}
}

func BenchmarkEditMetadataJPEG(b *testing.B) {
	source := benchmarkProbeJPEGFixture()
	edit := benchmarkEditMetadataFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.EditMetadata(source, edit); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEditMetadataPNG(b *testing.B) {
	source := benchmarkProbePNGFixture()
	edit := benchmarkEditMetadataFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.EditMetadata(source, edit); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEditMetadataWebP(b *testing.B) {
	source := benchmarkScrubWebPFixture()
	edit := benchmarkEditMetadataFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.EditMetadata(source, edit); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEditMetadataLargeJPEG(b *testing.B) {
	source := benchmarkLargeJPEGFixture(8 << 20)
	edit := benchmarkEditMetadataFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := vips.EditMetadata(source, edit); err != nil {
			b.Fatal(err)
		}
	}
}
