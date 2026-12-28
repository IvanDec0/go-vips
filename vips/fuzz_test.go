package vips_test

import (
	"bytes"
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

func FuzzScrubMetadata(f *testing.F) {
	for _, seed := range probeFuzzSeeds() {
		f.Add(seed)
	}
	f.Add(scrubJPEGMetadataFixture())
	f.Add(scrubPNGMetadataFixture())
	f.Add(scrubWebPMetadataFixture())
	f.Fuzz(func(t *testing.T, data []byte) {
		out, report, err := vips.ScrubMetadata(data, vips.ScrubOptions{})
		if err != nil {
			if out != nil || report != nil {
				t.Fatalf("output or report returned alongside error: %v", err)
			}
			return
		}
		if report == nil || report.Before == nil || report.After == nil {
			t.Fatal("successful scrub returned incomplete report")
		}
		if report.Format == vips.FormatUnknown {
			t.Fatal("successful scrub has unknown format")
		}
		if len(out) == 0 {
			t.Fatal("successful scrub returned empty output")
		}
		before, after := report.Before, report.After
		if before.Format != report.Format || after.Format != report.Format {
			t.Fatalf("report formats = %s/%s, want %s", before.Format, after.Format, report.Format)
		}
		probed, err := vips.ProbeMetadata(out)
		if err != nil {
			t.Fatalf("output failed ProbeMetadata: %v", err)
		}
		if probed.Format != report.Format {
			t.Fatalf("output format = %s, want %s", probed.Format, report.Format)
		}
		// A WebP without VP8X cannot carry metadata and is copied unchanged.
		noOpWebP := report.Format == vips.FormatWebP && report.RemovedBlocks == 0 && bytes.Equal(out, data)
		if !noOpWebP {
			if after.XMP.Present || after.GPS.Present || after.IPTC.Present ||
				len(after.Comments) != 0 || len(after.Text) != 0 || after.Thumbnail {
				t.Fatalf("identifying metadata remains after default scrub: %+v", after)
			}
			if after.EXIF.Make != "" || after.EXIF.Model != "" || after.EXIF.Software != "" ||
				after.EXIF.ImageDescription != "" || after.EXIF.Artist != "" || after.EXIF.Copyright != "" {
				t.Fatalf("EXIF fields remain after default scrub: %+v", after.EXIF)
			}
			if after.ICC.Present != before.ICC.Present {
				t.Fatalf("ICC presence changed by default scrub: %v -> %v", before.ICC.Present, after.ICC.Present)
			}
			wantOrientation := 0
			if before.Orientation >= 2 && before.Orientation <= 8 {
				wantOrientation = before.Orientation
			}
			if after.Orientation != wantOrientation {
				t.Fatalf("orientation = %d, want %d (before %d)", after.Orientation, wantOrientation, before.Orientation)
			}
			if report.RemovedKinds&(vips.MetadataICC|vips.MetadataOrientation) != 0 {
				t.Fatalf("default RemovedKinds = 0x%02x includes preserved kinds", report.RemovedKinds)
			}
		}
		if report.RemovedBytes != len(data)-len(out) {
			t.Fatalf("RemovedBytes = %d, want %d", report.RemovedBytes, len(data)-len(out))
		}

		allOut, allReport, err := vips.ScrubMetadata(data, vips.ScrubOptions{StripICC: true, DropOrientation: true})
		if err != nil {
			t.Fatalf("all-strip scrub failed after default scrub succeeded: %v", err)
		}
		if len(allOut) == 0 || allReport == nil || allReport.After == nil {
			t.Fatal("all-strip scrub returned incomplete result")
		}
		noOpAllWebP := allReport.Format == vips.FormatWebP && allReport.RemovedBlocks == 0 && bytes.Equal(allOut, data)
		if !noOpAllWebP {
			if allReport.After.ICC.Present || allReport.After.Orientation != 0 ||
				allReport.After.XMP.Present || allReport.After.GPS.Present || allReport.After.IPTC.Present ||
				len(allReport.After.Comments) != 0 || len(allReport.After.Text) != 0 {
				t.Fatalf("all-strip metadata remains: %+v", allReport.After)
			}
		}
		if _, err := vips.ProbeMetadata(allOut); err != nil {
			t.Fatalf("all-strip output failed ProbeMetadata: %v", err)
		}
	})
}

func FuzzEditMetadata(f *testing.F) {
	for _, seed := range probeFuzzSeeds() {
		f.Add(seed)
	}
	f.Add(scrubJPEGMetadataFixture())
	f.Add(scrubPNGMetadataFixture())
	f.Add(scrubWebPMetadataFixture())
	f.Fuzz(func(t *testing.T, data []byte) {
		creator := "Fuzz & <Creator>"
		copyright := "Fuzz Copyright"
		title := "Fuzz Title"
		description := "Fuzz Description"
		keywords := []string{"fuzz", "k&k"}
		dateCreated := "2026-12-28T10:00:00Z"
		dateModified := "2026-12-29"
		edit := vips.MetadataEdit{
			Creator:      &creator,
			Copyright:    &copyright,
			Title:        &title,
			Description:  &description,
			Keywords:     &keywords,
			DateCreated:  &dateCreated,
			DateModified: &dateModified,
		}
		inputCopy := append([]byte(nil), data...)
		out, report, err := vips.EditMetadata(data, edit)
		if err != nil {
			if out != nil || report != nil {
				t.Fatalf("output or report returned alongside error: %v", err)
			}
			return
		}
		if !bytes.Equal(data, inputCopy) {
			t.Fatal("EditMetadata mutated the input slice")
		}
		if report == nil {
			t.Fatal("nil report without error")
		}
		if len(out) == 0 {
			t.Fatal("successful edit returned empty output")
		}
		if report.Format == vips.FormatUnknown {
			t.Fatal("successful edit has unknown format")
		}
		if !report.XMP.Present || report.XMP.Creator != creator || report.XMP.Copyright != copyright ||
			report.XMP.Title != title || report.XMP.Description != description ||
			report.XMP.DateCreated != dateCreated || report.XMP.DateModified != dateModified ||
			!editStringSlicesEqual(report.XMP.Keywords, keywords) {
			t.Fatalf("edited XMP fields not reflected in report: %+v", report.XMP)
		}
		probed, err := vips.ProbeMetadata(out)
		if err != nil {
			t.Fatalf("output failed ProbeMetadata: %v", err)
		}
		if probed.Format != report.Format {
			t.Fatalf("output format = %s, want %s", probed.Format, report.Format)
		}
		if probed.XMP.Title != title || probed.XMP.Creator != creator ||
			probed.XMP.Copyright != copyright || probed.XMP.Description != description ||
			probed.XMP.DateCreated != dateCreated || probed.XMP.DateModified != dateModified ||
			!editStringSlicesEqual(probed.XMP.Keywords, keywords) {
			t.Fatalf("output XMP fields = %+v", probed.XMP)
		}
		if report.Format == vips.FormatJPEG {
			if !probed.IPTC.Present || probed.IPTC.Title != title || probed.IPTC.Byline != creator ||
				probed.IPTC.Copyright != copyright || probed.IPTC.Caption != description ||
				probed.IPTC.DateCreated != "20261228" ||
				!editStringSlicesEqual(probed.IPTC.Keywords, keywords) {
				t.Fatalf("output IPTC fields = %+v", probed.IPTC)
			}
		}
		if len(out) > 1<<20*4 && len(out) > len(data)*4 {
			t.Fatalf("edited output unexpectedly large: %d -> %d", len(data), len(out))
		}
		outAgain, _, err := vips.EditMetadata(out, edit)
		if err != nil {
			t.Fatalf("second EditMetadata failed: %v", err)
		}
		if !bytes.Equal(out, outAgain) {
			t.Fatal("applying the same edit twice changed bytes")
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
