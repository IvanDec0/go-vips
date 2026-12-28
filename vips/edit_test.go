package vips_test

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func editStringPtr(value string) *string { return &value }

func editKeywordsPtr(values ...string) *[]string {
	list := append([]string{}, values...)
	return &list
}

func editEmptyKeywordsPtr() *[]string {
	list := []string{}
	return &list
}

func editTooManyKeywordsPtr() *[]string {
	list := make([]string, 129)
	for index := range list {
		list[index] = "k"
	}
	return &list
}

func editAllFields() vips.MetadataEdit {
	return vips.MetadataEdit{
		Creator:      editStringPtr(`Ada & Bob <ada@example.com> "quoted" 'single'`),
		Copyright:    editStringPtr(`© 2026 Ada & Co. <rights>`),
		Title:        editStringPtr(`R&D <Title> "Test"`),
		Description:  editStringPtr(`Line 1 & <tag> > "quoted"`),
		Keywords:     editKeywordsPtr("alpha", "beta & gamma", "<kw>"),
		DateCreated:  editStringPtr("2026-12-28T10:00:00Z"),
		DateModified: editStringPtr("2026-12-29"),
	}
}

func editClearAllFields() vips.MetadataEdit {
	return vips.MetadataEdit{
		Creator:      editStringPtr(""),
		Copyright:    editStringPtr(""),
		Title:        editStringPtr(""),
		Description:  editStringPtr(""),
		Keywords:     editEmptyKeywordsPtr(),
		DateCreated:  editStringPtr(""),
		DateModified: editStringPtr(""),
	}
}

func editAssertXMLWellFormed(t *testing.T, packet string) {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(packet))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("invalid XMP XML: %v\n%s", err, packet)
		}
	}
}

func editAssertReportsEqual(t *testing.T, got, want *vips.MetadataReport, ignoreWarnings bool) {
	t.Helper()
	if got == nil || want == nil {
		t.Fatalf("nil report: got=%v want=%v", got, want)
	}
	if ignoreWarnings {
		gotCopy := *got
		wantCopy := *want
		gotCopy.Warnings = nil
		wantCopy.Warnings = nil
		got = &gotCopy
		want = &wantCopy
	}
	if got.Format != want.Format || got.Width != want.Width || got.Height != want.Height ||
		got.Orientation != want.Orientation || got.VP8XFlags != want.VP8XFlags ||
		got.Thumbnail != want.Thumbnail || got.ICC != want.ICC ||
		got.EXIF != want.EXIF || got.GPS != want.GPS ||
		got.XMP.Present != want.XMP.Present || got.XMP.XML != want.XMP.XML ||
		got.XMP.Truncated != want.XMP.Truncated ||
		got.XMP.Creator != want.XMP.Creator || got.XMP.Copyright != want.XMP.Copyright ||
		got.XMP.Title != want.XMP.Title || got.XMP.Description != want.XMP.Description ||
		got.XMP.DateCreated != want.XMP.DateCreated || got.XMP.DateModified != want.XMP.DateModified {
		t.Fatalf("reports differ:\ngot:  %+v\nwant: %+v", got, want)
	}
	if !editStringSlicesEqual(got.XMP.Keywords, want.XMP.Keywords) {
		t.Fatalf("XMP keywords = %v, want %v", got.XMP.Keywords, want.XMP.Keywords)
	}
	if got.IPTC.Present != want.IPTC.Present || got.IPTC.Byline != want.IPTC.Byline ||
		got.IPTC.Caption != want.IPTC.Caption || got.IPTC.Copyright != want.IPTC.Copyright ||
		got.IPTC.Title != want.IPTC.Title || got.IPTC.DateCreated != want.IPTC.DateCreated ||
		got.IPTC.City != want.IPTC.City || got.IPTC.Country != want.IPTC.Country ||
		got.IPTC.Headline != want.IPTC.Headline || got.IPTC.Credit != want.IPTC.Credit ||
		got.IPTC.Source != want.IPTC.Source ||
		!editStringSlicesEqual(got.IPTC.Keywords, want.IPTC.Keywords) {
		t.Fatalf("IPTC reports differ:\ngot:  %+v\nwant: %+v", got.IPTC, want.IPTC)
	}
	if !editStringSlicesEqual(got.Comments, want.Comments) {
		t.Fatalf("Comments = %v, want %v", got.Comments, want.Comments)
	}
	if len(got.Text) != len(want.Text) {
		t.Fatalf("Text = %+v, want %+v", got.Text, want.Text)
	}
	for index := range got.Text {
		if got.Text[index] != want.Text[index] {
			t.Fatalf("Text[%d] = %+v, want %+v", index, got.Text[index], want.Text[index])
		}
	}
}

func editStringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func editWebPImageChunkBytes(t *testing.T, data []byte) [][]byte {
	t.Helper()
	var out [][]byte
	for _, chunk := range scrubWebPChunks(t, data) {
		switch chunk.fourcc {
		case "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF":
			out = append(out, chunk.raw)
		}
	}
	return out
}

func editBuildPhotoshopResource(signature string, id uint16, name string, data []byte) []byte {
	out := append([]byte(nil), signature...)
	var idBytes [2]byte
	binary.BigEndian.PutUint16(idBytes[:], id)
	out = append(out, idBytes[:]...)
	out = append(out, byte(len(name)))
	out = append(out, name...)
	if (1+len(name))%2 != 0 {
		out = append(out, 0)
	}
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(data)))
	out = append(out, size[:]...)
	out = append(out, data...)
	if len(data)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func TestEditMetadataRoundTrip(t *testing.T) {
	edit := editAllFields()
	cases := []struct {
		name   string
		data   []byte
		format vips.Format
		width  int
		height int
	}{
		{"jpeg", scrubJPEGMetadataFixture(), vips.FormatJPEG, 320, 200},
		{"png", scrubPNGMetadataFixture(), vips.FormatPNG, 640, 480},
		{"webp", scrubWebPMetadataFixture(), vips.FormatWebP, 80, 60},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sourceCopy := append([]byte(nil), tc.data...)
			out, report, err := vips.EditMetadata(tc.data, edit)
			if err != nil {
				t.Fatalf("EditMetadata: %v", err)
			}
			if !bytes.Equal(tc.data, sourceCopy) {
				t.Fatal("EditMetadata mutated the input slice")
			}
			if report == nil {
				t.Fatal("EditMetadata returned nil report")
			}
			if report.Format != tc.format || report.Width != tc.width || report.Height != tc.height {
				t.Fatalf("report header = %+v", report)
			}
			probed, err := vips.ProbeMetadata(out)
			if err != nil {
				t.Fatalf("ProbeMetadata(out): %v", err)
			}
			editAssertReportsEqual(t, report, probed, true)
			if !report.XMP.Present {
				t.Fatal("XMP not present in report")
			}
			if report.XMP.Creator != *edit.Creator || report.XMP.Copyright != *edit.Copyright ||
				report.XMP.Title != *edit.Title || report.XMP.Description != *edit.Description ||
				report.XMP.DateCreated != *edit.DateCreated || report.XMP.DateModified != *edit.DateModified {
				t.Fatalf("XMP fields = %+v", report.XMP)
			}
			if !editStringSlicesEqual(report.XMP.Keywords, *edit.Keywords) {
				t.Fatalf("XMP keywords = %v, want %v", report.XMP.Keywords, *edit.Keywords)
			}
			editAssertXMLWellFormed(t, report.XMP.XML)
			if !strings.Contains(report.XMP.XML, "&amp;") || !strings.Contains(report.XMP.XML, "&lt;") {
				t.Fatalf("XMP output is not XML-escaped: %s", report.XMP.XML)
			}
			if strings.Contains(report.XMP.XML, "<ada@example.com>") || strings.Contains(report.XMP.XML, "<tag>") {
				t.Fatalf("XMP output contains unescaped markup: %s", report.XMP.XML)
			}
			if strings.Index(report.XMP.XML, "<dc:creator>") > strings.Index(report.XMP.XML, "<dc:description>") ||
				strings.Index(report.XMP.XML, "<dc:description>") > strings.Index(report.XMP.XML, "<xmp:ModifyDate>") {
				t.Fatalf("XMP fields are not in stable sorted order: %s", report.XMP.XML)
			}
			if report.Orientation != 6 || !report.GPS.Present || !report.ICC.Present || !report.Thumbnail {
				t.Fatalf("preserved metadata = %+v", report)
			}
			if report.EXIF.Make != "TestCam" || report.EXIF.Model != "Model X" ||
				report.EXIF.Artist != "Tester" || report.EXIF.Copyright != "Copyright Test" ||
				report.EXIF.ImageDescription != "Test image" {
				t.Fatalf("EXIF was modified: %+v", report.EXIF)
			}
			if tc.format == vips.FormatJPEG {
				if !report.IPTC.Present {
					t.Fatal("IPTC not present in JPEG report")
				}
				if report.IPTC.Title != *edit.Title || report.IPTC.Byline != *edit.Creator ||
					report.IPTC.Copyright != *edit.Copyright || report.IPTC.Caption != *edit.Description ||
					report.IPTC.DateCreated != "20261228" ||
					!editStringSlicesEqual(report.IPTC.Keywords, *edit.Keywords) {
					t.Fatalf("IPTC fields = %+v", report.IPTC)
				}
				if report.IPTC.City != "Madrid" || report.IPTC.Country != "Spain" ||
					report.IPTC.Headline != "Sunset Headline" || report.IPTC.Credit != "Credit Line" ||
					report.IPTC.Source != "Source Line" {
					t.Fatalf("unedited IPTC fields were lost: %+v", report.IPTC)
				}
			} else if report.IPTC.Present {
				t.Fatalf("IPTC unexpectedly present in %s report: %+v", tc.format, report.IPTC)
			}
			if len(report.Warnings) != 3 {
				t.Fatalf("Warnings = %v, want 3 EXIF conflict warnings", report.Warnings)
			}
			for _, tag := range []string{"Artist", "Copyright", "ImageDescription"} {
				found := false
				for _, warning := range report.Warnings {
					if strings.Contains(warning, tag) {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("Warnings = %v, missing %s conflict", report.Warnings, tag)
				}
			}

			// Determinism and idempotence.
			outAgain, reportAgain, err := vips.EditMetadata(tc.data, edit)
			if err != nil {
				t.Fatalf("second EditMetadata: %v", err)
			}
			if !bytes.Equal(out, outAgain) {
				t.Fatal("same edits produced different bytes")
			}
			editAssertReportsEqual(t, report, reportAgain, false)
			outTwice, reportTwice, err := vips.EditMetadata(out, edit)
			if err != nil {
				t.Fatalf("EditMetadata on output: %v", err)
			}
			if !bytes.Equal(out, outTwice) {
				t.Fatal("applying the same edit twice changed bytes")
			}
			editAssertReportsEqual(t, report, reportTwice, false)
		})
	}
}

func TestEditMetadataClearAndPartialPreservation(t *testing.T) {
	cases := []struct {
		name   string
		data   []byte
		format vips.Format
	}{
		{"jpeg", scrubJPEGMetadataFixture(), vips.FormatJPEG},
		{"png", scrubPNGMetadataFixture(), vips.FormatPNG},
		{"webp", scrubWebPMetadataFixture(), vips.FormatWebP},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Existing fixture XMP has only dc:creator="Tester". Editing Title
			// preserves it, and clearing Title keeps it.
			title := "Edited Title"
			first, firstReport, err := vips.EditMetadata(tc.data, vips.MetadataEdit{Title: &title})
			if err != nil {
				t.Fatalf("EditMetadata title: %v", err)
			}
			if firstReport.XMP.Creator != "Tester" || firstReport.XMP.Title != title {
				t.Fatalf("partial edit XMP = %+v", firstReport.XMP)
			}
			clearedTitle := ""
			_, secondReport, err := vips.EditMetadata(first, vips.MetadataEdit{Title: &clearedTitle})
			if err != nil {
				t.Fatalf("EditMetadata clear title: %v", err)
			}
			if secondReport.XMP.Creator != "Tester" || secondReport.XMP.Title != "" {
				t.Fatalf("cleared title XMP = %+v", secondReport.XMP)
			}
			if !secondReport.XMP.Present {
				t.Fatal("XMP removed while creator remained")
			}
			if tc.format == vips.FormatJPEG && secondReport.IPTC.Title != "" {
				t.Fatalf("IPTC title not cleared: %+v", secondReport.IPTC)
			}

			// Set all fields, then clear all fields.
			edited, _, err := vips.EditMetadata(tc.data, editAllFields())
			if err != nil {
				t.Fatalf("EditMetadata all: %v", err)
			}
			cleared, clearedReport, err := vips.EditMetadata(edited, editClearAllFields())
			if err != nil {
				t.Fatalf("EditMetadata clear all: %v", err)
			}
			if clearedReport.XMP.Present {
				t.Fatalf("XMP still present after clearing all fields: %+v", clearedReport.XMP)
			}
			if clearedReport.XMP.Creator != "" || clearedReport.XMP.Title != "" ||
				len(clearedReport.XMP.Keywords) != 0 {
				t.Fatalf("XMP fields remain after clear: %+v", clearedReport.XMP)
			}
			if tc.format == vips.FormatJPEG {
				if !clearedReport.IPTC.Present {
					t.Fatal("non-edited IPTC datasets were removed")
				}
				if clearedReport.IPTC.Title != "" || clearedReport.IPTC.Byline != "" ||
					clearedReport.IPTC.Copyright != "" || clearedReport.IPTC.Caption != "" ||
					clearedReport.IPTC.DateCreated != "" || len(clearedReport.IPTC.Keywords) != 0 {
					t.Fatalf("editable IPTC fields remain after clear: %+v", clearedReport.IPTC)
				}
				if clearedReport.IPTC.City != "Madrid" || clearedReport.IPTC.Country != "Spain" ||
					clearedReport.IPTC.Headline != "Sunset Headline" || clearedReport.IPTC.Credit != "Credit Line" ||
					clearedReport.IPTC.Source != "Source Line" {
					t.Fatalf("non-edited IPTC fields were lost: %+v", clearedReport.IPTC)
				}
			}
			if clearedReport.Orientation != 6 || !clearedReport.GPS.Present || !clearedReport.ICC.Present {
				t.Fatalf("preserved metadata after clear = %+v", clearedReport)
			}
			if tc.format == vips.FormatWebP && clearedReport.VP8XFlags&0x04 != 0 {
				t.Fatalf("VP8X XMP flag still set: 0x%02x", clearedReport.VP8XFlags)
			}
			probed, err := vips.ProbeMetadata(cleared)
			if err != nil {
				t.Fatalf("ProbeMetadata(cleared): %v", err)
			}
			editAssertReportsEqual(t, clearedReport, probed, true)

			clearedAgain, _, err := vips.EditMetadata(cleared, editClearAllFields())
			if err != nil {
				t.Fatalf("second clear: %v", err)
			}
			if !bytes.Equal(cleared, clearedAgain) {
				t.Fatal("clearing fields twice changed bytes")
			}
		})
	}

	t.Run("clearing-absent-fields-on-clean-images-is-byte-noop", func(t *testing.T) {
		cases := []struct {
			name string
			data []byte
		}{
			{"jpeg", probeRealJPEG(t, 20, 12)},
			{"png", scrubBuildRealPNG(t, 20, 12)},
			{"webp", scrubBuildRealWebP(t, 20, 12)},
		}
		clearTitle := editStringPtr("")
		clearKeywords := editEmptyKeywordsPtr()
		edit := vips.MetadataEdit{Title: clearTitle, Keywords: clearKeywords}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				out, report, err := vips.EditMetadata(tc.data, edit)
				if err != nil {
					t.Fatalf("EditMetadata: %v", err)
				}
				if !bytes.Equal(out, tc.data) {
					t.Fatal("clearing absent fields changed bytes")
				}
				if report == nil || report.XMP.Present {
					t.Fatalf("report = %+v", report)
				}
			})
		}
	})
}

func TestEditMetadataPayloadIdentityAndPixelEquality(t *testing.T) {
	jpegSource := scrubInjectJPEGMetadata(t, probeRealJPEG(t, 24, 16))
	pngSource := scrubInjectPNGMetadata(t, scrubBuildRealPNG(t, 24, 16))
	webpSource := scrubInjectWebPMetadata(t, scrubBuildRealWebP(t, 24, 16), true)
	edit := vips.MetadataEdit{
		Creator:      editStringPtr("Pixel Author"),
		Copyright:    editStringPtr("Pixel Copyright"),
		Title:        editStringPtr("Pixel Title"),
		Description:  editStringPtr("Pixel Description"),
		Keywords:     editKeywordsPtr("pixel", "identity"),
		DateCreated:  editStringPtr("2026-12-28"),
		DateModified: editStringPtr("2026-12-28T12:34:56Z"),
	}
	cases := []struct {
		name    string
		data    []byte
		payload func(t *testing.T, data []byte) [][]byte
	}{
		{
			name: "jpeg",
			data: jpegSource,
			payload: func(t *testing.T, data []byte) [][]byte {
				return [][]byte{scrubJPEGScanTail(t, data)}
			},
		},
		{
			name: "png",
			data: pngSource,
			payload: func(t *testing.T, data []byte) [][]byte {
				return scrubPNGChunkBytes(t, data, "IDAT")
			},
		},
		{
			name: "webp",
			data: webpSource,
			payload: func(t *testing.T, data []byte) [][]byte {
				return editWebPImageChunkBytes(t, data)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sourceCopy := append([]byte(nil), tc.data...)
			out, report, err := vips.EditMetadata(tc.data, edit)
			if err != nil {
				t.Fatalf("EditMetadata: %v", err)
			}
			if !bytes.Equal(tc.data, sourceCopy) {
				t.Fatal("input was mutated")
			}
			if report.XMP.Title != *edit.Title || report.XMP.Creator != *edit.Creator {
				t.Fatalf("XMP = %+v", report.XMP)
			}
			if report.EXIF.Make != "TestCam" || !report.GPS.Present || !report.ICC.Present || report.Orientation != 6 {
				t.Fatalf("preserved metadata = %+v", report)
			}
			scrubCompareChunkSequence(t, tc.name+" payload", tc.payload(t, tc.data), tc.payload(t, out))
			if tc.name == "png" {
				scrubValidatePNGCRCs(t, out)
			}
			wantImage, err := vips.Decode(tc.data, vips.Options{})
			if err != nil {
				t.Fatalf("Decode(input): %v", err)
			}
			gotImage, err := vips.Decode(out, vips.Options{})
			if err != nil {
				t.Fatalf("Decode(output): %v", err)
			}
			scrubAssertPixelsEqual(t, wantImage, gotImage)
		})
	}

	t.Run("webp-without-vp8x-adds-vp8x", func(t *testing.T) {
		base := scrubBuildRealWebP(t, 24, 16)
		before, err := vips.ProbeMetadata(base)
		if err != nil {
			t.Fatalf("ProbeMetadata(base): %v", err)
		}
		if before.VP8XFlags != 0 {
			t.Fatalf("base VP8XFlags = 0x%02x, want 0", before.VP8XFlags)
		}
		edit := vips.MetadataEdit{
			Title:       editStringPtr("VP8X Title"),
			Creator:     editStringPtr("VP8X Creator"),
			Keywords:    editKeywordsPtr("a", "b"),
			DateCreated: editStringPtr("2026-12-28"),
		}
		out, report, err := vips.EditMetadata(base, edit)
		if err != nil {
			t.Fatalf("EditMetadata: %v", err)
		}
		if report.XMP.Title != *edit.Title || report.XMP.Creator != *edit.Creator ||
			!editStringSlicesEqual(report.XMP.Keywords, *edit.Keywords) {
			t.Fatalf("XMP = %+v", report.XMP)
		}
		if report.VP8XFlags&0x04 == 0 {
			t.Fatalf("VP8XFlags = 0x%02x, want XMP flag", report.VP8XFlags)
		}
		if report.Width != 24 || report.Height != 16 {
			t.Fatalf("dimensions = %dx%d, want 24x16", report.Width, report.Height)
		}
		scrubWebPChunks(t, out)
		scrubCompareChunkSequence(t, "webp VP8L", editWebPImageChunkBytes(t, base), editWebPImageChunkBytes(t, out))
		wantImage, err := vips.Decode(base, vips.Options{})
		if err != nil {
			t.Fatalf("Decode(base): %v", err)
		}
		gotImage, err := vips.Decode(out, vips.Options{})
		if err != nil {
			t.Fatalf("Decode(out): %v", err)
		}
		scrubAssertPixelsEqual(t, wantImage, gotImage)
		outAgain, _, err := vips.EditMetadata(out, edit)
		if err != nil {
			t.Fatalf("second EditMetadata: %v", err)
		}
		if !bytes.Equal(out, outAgain) {
			t.Fatal("adding VP8X is not idempotent")
		}
	})

	t.Run("metadata-free-images", func(t *testing.T) {
		edit := vips.MetadataEdit{
			Title:       editStringPtr("Inserted Title"),
			Creator:     editStringPtr("Inserted Creator"),
			Description: editStringPtr("Inserted Description"),
			Keywords:    editKeywordsPtr("one", "two"),
			DateCreated: editStringPtr("2026-12-28"),
		}
		cases := []struct {
			name    string
			data    []byte
			payload func(t *testing.T, data []byte) [][]byte
		}{
			{
				name: "jpeg",
				data: probeRealJPEG(t, 24, 16),
				payload: func(t *testing.T, data []byte) [][]byte {
					return [][]byte{scrubJPEGScanTail(t, data)}
				},
			},
			{
				name: "png",
				data: scrubBuildRealPNG(t, 24, 16),
				payload: func(t *testing.T, data []byte) [][]byte {
					return scrubPNGChunkBytes(t, data, "IDAT")
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				out, report, err := vips.EditMetadata(tc.data, edit)
				if err != nil {
					t.Fatalf("EditMetadata: %v", err)
				}
				if report.XMP.Title != *edit.Title || report.XMP.Creator != *edit.Creator ||
					report.XMP.Description != *edit.Description ||
					!editStringSlicesEqual(report.XMP.Keywords, *edit.Keywords) {
					t.Fatalf("XMP = %+v", report.XMP)
				}
				if tc.name == "jpeg" && (!report.IPTC.Present || report.IPTC.Title != *edit.Title) {
					t.Fatalf("IPTC not inserted: %+v", report.IPTC)
				}
				if tc.name == "png" {
					scrubValidatePNGCRCs(t, out)
				}
				scrubCompareChunkSequence(t, tc.name+" payload", tc.payload(t, tc.data), tc.payload(t, out))
				wantImage, err := vips.Decode(tc.data, vips.Options{})
				if err != nil {
					t.Fatalf("Decode(input): %v", err)
				}
				gotImage, err := vips.Decode(out, vips.Options{})
				if err != nil {
					t.Fatalf("Decode(output): %v", err)
				}
				scrubAssertPixelsEqual(t, wantImage, gotImage)
			})
		}
	})
}

func TestEditMetadataReplacesExistingAndMergesIPTC(t *testing.T) {
	t.Run("jpeg-merge-resources", func(t *testing.T) {
		base := probeRealJPEG(t, 24, 16)
		exif := scrubExifTIFF()
		resource1 := editBuildPhotoshopResource("8BIM", 0x040C, "Thumb", []byte("thumbnail-bytes"))
		resource2 := editBuildPhotoshopResource("8BIM", 0x03ED, "Xtra", []byte("keep-me"))
		block1 := append([]byte("Photoshop 3.0\x00"), resource1...)
		block2 := probePhotoshopIPTC(probeIPTCData())
		block2 = append(block2, resource2...)
		segments := [][]byte{
			probeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), exif...)),
			probeJPEGSegment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte(probeTestXMP)...)),
			probeJPEGSegment(0xE1, append([]byte("http://ns.adobe.com/xmp/extension/\x00"), []byte("extended-old")...)),
			probeJPEGICCSegments(probeTestICC()),
			probeJPEGSegment(0xED, block1),
			probeJPEGSegment(0xED, block2),
			probeJPEGSegment(0xFE, []byte("keep comment")),
		}
		source := scrubInjectJPEGSegments(t, base, segments...)
		edit := vips.MetadataEdit{
			Creator:     editStringPtr("New Creator"),
			Copyright:   editStringPtr("New Copyright"),
			Title:       editStringPtr("New Title"),
			Description: editStringPtr("New Description"),
			Keywords:    editKeywordsPtr("k1", "k2"),
			DateCreated: editStringPtr("2026-12-28"),
		}
		out, report, err := vips.EditMetadata(source, edit)
		if err != nil {
			t.Fatalf("EditMetadata: %v", err)
		}
		if bytes.Count(out, []byte("http://ns.adobe.com/xap/1.0/\x00")) != 1 {
			t.Fatalf("standard XMP segment count = %d, want 1", bytes.Count(out, []byte("http://ns.adobe.com/xap/1.0/\x00")))
		}
		if bytes.Contains(out, []byte("http://ns.adobe.com/xmp/extension/")) {
			t.Fatal("extended XMP segment was not removed")
		}
		if bytes.Count(out, []byte("Photoshop 3.0\x00")) != 1 {
			t.Fatalf("Photoshop APP13 block count = %d, want 1 merged block", bytes.Count(out, []byte("Photoshop 3.0\x00")))
		}
		if !bytes.Contains(out, resource1) || !bytes.Contains(out, resource2) {
			t.Fatal("non-IPTC Photoshop resources were not preserved byte-for-byte")
		}
		if !bytes.Contains(out, []byte("keep comment")) || !bytes.Contains(out, []byte("Exif\x00\x00")) || !bytes.Contains(out, []byte("ICC_PROFILE\x00")) {
			t.Fatal("unrelated metadata was not preserved")
		}
		if report.XMP.Title != *edit.Title || report.XMP.Creator != *edit.Creator ||
			report.XMP.Copyright != *edit.Copyright || report.XMP.Description != *edit.Description ||
			report.IPTC.City != "Madrid" || report.IPTC.Headline != "Sunset Headline" ||
			report.IPTC.Credit != "Credit Line" || report.IPTC.Source != "Source Line" {
			t.Fatalf("edited or preserved fields wrong: %+v", report)
		}
		if !editStringSlicesEqual(report.IPTC.Keywords, *edit.Keywords) {
			t.Fatalf("IPTC keywords = %v, want %v", report.IPTC.Keywords, *edit.Keywords)
		}
		if report.EXIF.Make != "TestCam" || !report.GPS.Present || report.Orientation != 6 {
			t.Fatalf("EXIF/GPS changed: %+v", report)
		}
		scrubCompareChunkSequence(t, "jpeg scan", [][]byte{scrubJPEGScanTail(t, source)}, [][]byte{scrubJPEGScanTail(t, out)})
		outAgain, _, err := vips.EditMetadata(out, edit)
		if err != nil {
			t.Fatalf("second EditMetadata: %v", err)
		}
		if !bytes.Equal(out, outAgain) {
			t.Fatal("merged JPEG edit is not idempotent")
		}
	})

	t.Run("jpeg-remove-empty-iptc-block", func(t *testing.T) {
		base := probeRealJPEG(t, 16, 12)
		var iptc []byte
		add := func(record, dataset byte, value string) {
			iptc = append(iptc, 0x1C, record, dataset, byte(len(value)>>8), byte(len(value)))
			iptc = append(iptc, value...)
		}
		add(2, 5, "Only Title")
		add(2, 80, "Only Byline")
		source := scrubInjectJPEGSegments(t, base,
			probeJPEGSegment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte(probeTestXMP)...)),
			probeJPEGSegment(0xED, probePhotoshopIPTC(iptc)),
		)
		clear := vips.MetadataEdit{
			Title:        editStringPtr(""),
			Creator:      editStringPtr(""),
			Copyright:    editStringPtr(""),
			Description:  editStringPtr(""),
			Keywords:     editEmptyKeywordsPtr(),
			DateCreated:  editStringPtr(""),
			DateModified: editStringPtr(""),
		}
		out, report, err := vips.EditMetadata(source, clear)
		if err != nil {
			t.Fatalf("EditMetadata: %v", err)
		}
		if bytes.Contains(out, []byte("Photoshop 3.0\x00")) {
			t.Fatal("empty Photoshop block was not removed")
		}
		if report.IPTC.Present {
			t.Fatalf("IPTC present after clearing all datasets: %+v", report.IPTC)
		}
		if report.XMP.Present {
			t.Fatal("XMP still present after clearing all fields")
		}
	})

	t.Run("png-replace-xmp-chunks", func(t *testing.T) {
		base := scrubBuildRealPNG(t, 24, 16)
		keepText := probePNGChunk("tEXt", probePNGTextPayload("Comment", "keep png text"))
		exifChunk := probePNGChunk("eXIf", scrubExifTIFF())
		xmpText := probePNGChunk("tEXt", probePNGTextPayload("XML:com.adobe.xmp", probeTestXMP))
		xmpDup := probePNGChunk("iTXt", probePNGiTXTPayload("XML:com.adobe.xmp", "", `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/" dc:title="Old"/></rdf:RDF></x:xmpmeta>`))
		iccPayload := append([]byte("ICC Profile\x00"), 0)
		iccPayload = append(iccPayload, probeZlib(probeTestICC())...)
		iccChunk := probePNGChunk("iCCP", iccPayload)
		source := scrubInjectPNGChunks(t, base, keepText, exifChunk, xmpText, xmpDup, iccChunk)
		idatBefore := scrubPNGChunkBytes(t, source, "IDAT")
		edit := vips.MetadataEdit{Title: editStringPtr("PNG New Title"), Keywords: editKeywordsPtr("p1", "p2")}
		out, report, err := vips.EditMetadata(source, edit)
		if err != nil {
			t.Fatalf("EditMetadata: %v", err)
		}
		scrubValidatePNGCRCs(t, out)
		scrubCompareChunkSequence(t, "PNG IDAT", idatBefore, scrubPNGChunkBytes(t, out, "IDAT"))
		xmpChunks := scrubPNGChunkBytes(t, out, "iTXt")
		count := 0
		for _, chunk := range scrubPNGChunks(t, out) {
			if chunk.chunkType == "tEXt" || chunk.chunkType == "zTXt" || chunk.chunkType == "iTXt" {
				if pngChunkKeywordForTest(chunk.payload) == "XML:com.adobe.xmp" {
					count++
					if chunk.chunkType != "iTXt" {
						t.Fatalf("XMP stored in %s, want iTXt", chunk.chunkType)
					}
				}
			}
		}
		if count != 1 {
			t.Fatalf("XMP chunk count = %d, want 1", count)
		}
		if len(xmpChunks) == 0 {
			t.Fatal("missing iTXt XMP chunk")
		}
		scrubCompareChunkSequence(t, "PNG eXIf", scrubPNGChunkBytes(t, source, "eXIf"), scrubPNGChunkBytes(t, out, "eXIf"))
		scrubCompareChunkSequence(t, "PNG iCCP", scrubPNGChunkBytes(t, source, "iCCP"), scrubPNGChunkBytes(t, out, "iCCP"))
		if !bytes.Contains(out, keepText) {
			t.Fatal("PNG text chunk was not preserved byte-for-byte")
		}
		if report.XMP.Title != *edit.Title || report.XMP.Creator != "Tester" ||
			!editStringSlicesEqual(report.XMP.Keywords, *edit.Keywords) {
			t.Fatalf("XMP = %+v", report.XMP)
		}
		if !report.ICC.Present || report.EXIF.Make != "TestCam" || report.Orientation != 6 {
			t.Fatalf("preserved metadata = %+v", report)
		}
		foundComment := false
		for _, entry := range report.Text {
			if entry.Keyword == "Comment" && entry.Text == "keep png text" {
				foundComment = true
			}
		}
		if !foundComment {
			t.Fatalf("Comment text missing: %+v", report.Text)
		}
		outAgain, _, err := vips.EditMetadata(out, edit)
		if err != nil {
			t.Fatalf("second EditMetadata: %v", err)
		}
		if !bytes.Equal(out, outAgain) {
			t.Fatal("replaced PNG XMP edit is not idempotent")
		}
	})

	t.Run("webp-replace-xmp-chunk", func(t *testing.T) {
		exif := scrubExifTIFF()
		source := probeWebPRIFF(
			probeWebPChunk("VP8X", probeVP8X(0x2E, 32, 24)),
			probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), exif...)),
			probeWebPChunk("XMP ", []byte(probeTestXMP)),
			probeWebPChunk("XMP ", []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/" dc:creator="Old"/></rdf:RDF></x:xmpmeta>`)),
			probeWebPChunk("ICCP", probeTestICC()),
			probeWebPChunk("ZZZZ", []byte{1, 2, 3}),
			probeWebPChunk("VP8L", probeVP8LHeader(32, 24, true)),
		)
		edit := vips.MetadataEdit{Creator: editStringPtr("WebP Creator"), Title: editStringPtr("WebP Title")}
		out, report, err := vips.EditMetadata(source, edit)
		if err != nil {
			t.Fatalf("EditMetadata: %v", err)
		}
		scrubWebPChunks(t, out)
		xmpChunks := scrubWebPChunkBytes(t, out, "XMP ")
		if len(xmpChunks) != 1 {
			t.Fatalf("WebP XMP chunk count = %d, want 1", len(xmpChunks))
		}
		if len(scrubWebPChunkBytes(t, out, "ZZZZ")) != 1 || !bytes.Contains(out, []byte{1, 2, 3}) {
			t.Fatal("unknown odd-padded chunk was not preserved")
		}
		scrubCompareChunkSequence(t, "WebP EXIF", scrubWebPChunkBytes(t, source, "EXIF"), scrubWebPChunkBytes(t, out, "EXIF"))
		scrubCompareChunkSequence(t, "WebP ICCP", scrubWebPChunkBytes(t, source, "ICCP"), scrubWebPChunkBytes(t, out, "ICCP"))
		scrubCompareChunkSequence(t, "WebP VP8L", scrubWebPChunkBytes(t, source, "VP8L"), scrubWebPChunkBytes(t, out, "VP8L"))
		if report.VP8XFlags != 0x2E {
			t.Fatalf("VP8XFlags = 0x%02x, want 0x2E", report.VP8XFlags)
		}
		if report.XMP.Creator != *edit.Creator || report.XMP.Title != *edit.Title {
			t.Fatalf("XMP = %+v", report.XMP)
		}
		if !report.ICC.Present || report.Orientation != 6 || !report.GPS.Present {
			t.Fatalf("preserved metadata = %+v", report)
		}
		outAgain, _, err := vips.EditMetadata(out, edit)
		if err != nil {
			t.Fatalf("second EditMetadata: %v", err)
		}
		if !bytes.Equal(out, outAgain) {
			t.Fatal("replaced WebP XMP edit is not idempotent")
		}
	})
}

func pngChunkKeywordForTest(payload []byte) string {
	index := bytes.IndexByte(payload, 0)
	if index < 0 {
		return ""
	}
	return string(payload[:index])
}

func TestEditMetadataWarningsForEXIFConflicts(t *testing.T) {
	source := scrubJPEGMetadataFixture()
	edit := vips.MetadataEdit{
		Creator:     editStringPtr("Different Creator"),
		Copyright:   editStringPtr("Different Copyright"),
		Description: editStringPtr("Different Description"),
		DateCreated: editStringPtr("2030-01-01"),
	}
	out, report, err := vips.EditMetadata(source, edit)
	if err != nil {
		t.Fatalf("EditMetadata: %v", err)
	}
	if len(report.Warnings) != 4 {
		t.Fatalf("Warnings = %v, want 4", report.Warnings)
	}
	for _, want := range []string{"Artist", "Copyright", "ImageDescription", "date"} {
		found := false
		for _, warning := range report.Warnings {
			if strings.Contains(warning, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("Warnings = %v, missing %q", report.Warnings, want)
		}
	}
	if report.EXIF.Artist != "Tester" || report.EXIF.Copyright != "Copyright Test" ||
		report.EXIF.ImageDescription != "Test image" || report.EXIF.DateTimeOriginal != "2026:12:28 10:00:00" {
		t.Fatalf("EXIF changed: %+v", report.EXIF)
	}
	probed, err := vips.ProbeMetadata(out)
	if err != nil {
		t.Fatalf("ProbeMetadata: %v", err)
	}
	if probed.EXIF.Artist != "Tester" || len(probed.Warnings) != len(report.Warnings) {
		t.Fatalf("probe = %+v, want warnings %v", probed, report.Warnings)
	}
	editAssertReportsEqual(t, report, probed, false)
	same := vips.MetadataEdit{
		Creator:     editStringPtr("Tester"),
		Copyright:   editStringPtr("Copyright Test"),
		Description: editStringPtr("Test image"),
		DateCreated: editStringPtr("2026-12-28"),
	}
	_, sameReport, err := vips.EditMetadata(source, same)
	if err != nil {
		t.Fatalf("EditMetadata matching: %v", err)
	}
	if len(sameReport.Warnings) != 0 {
		t.Fatalf("matching EXIF produced warnings: %v", sameReport.Warnings)
	}
}

func TestProbeMetadataXMPSemanticFields(t *testing.T) {
	t.Run("attribute-form", func(t *testing.T) {
		report, err := vips.ProbeMetadata(scrubJPEGMetadataFixture())
		if err != nil {
			t.Fatalf("ProbeMetadata: %v", err)
		}
		if !report.XMP.Present || report.XMP.Creator != "Tester" ||
			report.XMP.Title != "" || len(report.XMP.Keywords) != 0 {
			t.Fatalf("XMP = %+v", report.XMP)
		}
	})
	t.Run("element-form-and-escaping", func(t *testing.T) {
		xmlPacket := `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>` +
			`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
			`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xmp="http://ns.adobe.com/xap/1.0/">` +
			`<dc:creator><rdf:Seq><rdf:li>A &amp; B</rdf:li></rdf:Seq></dc:creator>` +
			`<dc:title><rdf:Alt><rdf:li xml:lang="x-default">Title &lt;1&gt;</rdf:li></rdf:Alt></dc:title>` +
			`<dc:description><rdf:Alt><rdf:li xml:lang="x-default">Desc</rdf:li></rdf:Alt></dc:description>` +
			`<dc:rights><rdf:Alt><rdf:li xml:lang="x-default">Rights</rdf:li></rdf:Alt></dc:rights>` +
			`<dc:subject><rdf:Bag><rdf:li>k1</rdf:li><rdf:li>k2</rdf:li></rdf:Bag></dc:subject>` +
			`<xmp:CreateDate>2026-12-28T10:00:00Z</xmp:CreateDate>` +
			`<xmp:ModifyDate>2026-12-29</xmp:ModifyDate>` +
			`</rdf:Description></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`
		source := scrubInjectPNGChunks(t, scrubBuildRealPNG(t, 16, 12),
			probePNGChunk("iTXt", probePNGiTXTPayload("XML:com.adobe.xmp", "", xmlPacket)),
		)
		probed, err := vips.ProbeMetadata(source)
		if err != nil {
			t.Fatalf("ProbeMetadata: %v", err)
		}
		if probed.XMP.Creator != "A & B" || probed.XMP.Title != "Title <1>" ||
			probed.XMP.Description != "Desc" || probed.XMP.Copyright != "Rights" ||
			probed.XMP.DateCreated != "2026-12-28T10:00:00Z" || probed.XMP.DateModified != "2026-12-29" ||
			!editStringSlicesEqual(probed.XMP.Keywords, []string{"k1", "k2"}) {
			t.Fatalf("XMP = %+v", probed.XMP)
		}
	})
	t.Run("malformed-xmp-does-not-fail-probe", func(t *testing.T) {
		source := scrubInjectPNGChunks(t, scrubBuildRealPNG(t, 16, 12),
			probePNGChunk("iTXt", probePNGiTXTPayload("XML:com.adobe.xmp", "", "<not-valid")),
		)
		report, err := vips.ProbeMetadata(source)
		if err != nil {
			t.Fatalf("ProbeMetadata: %v", err)
		}
		if !report.XMP.Present || report.XMP.Creator != "" || report.XMP.Title != "" {
			t.Fatalf("XMP = %+v", report.XMP)
		}
	})
}

func TestEditMetadataValidationAndBounds(t *testing.T) {
	pngSource := scrubPNGMetadataFixture()
	jpegSource := scrubJPEGMetadataFixture()
	validTitle := editStringPtr("ok")

	unsupported := []struct {
		name string
		data []byte
		want error
	}{
		{"empty", nil, vips.ErrEmptyInput},
		{"empty-slice", []byte{}, vips.ErrEmptyInput},
		{"unknown", []byte("not an image at all"), vips.ErrUnsupportedFormat},
		{"tiff", probeBuildTIFFImage(binary.LittleEndian, 10, 8, probeDefaultDirs(binary.LittleEndian, 1, "N", "W", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt), []byte(probeTestXMP), probeIPTCData(), probeTestICC()), vips.ErrUnsupportedOperation},
		{"gif", probeBuildGIF(10, 8, []string{"comment"}, nil, true), vips.ErrUnsupportedOperation},
		{"bmp", append([]byte("BM"), make([]byte, 16)...), vips.ErrUnsupportedOperation},
		{"ppm", []byte("P6\n1 1\n255\n\x00\x00\x00"), vips.ErrUnsupportedOperation},
		{"qoi", []byte("qoif\x00\x00\x00\x00\x00\x00\x00\x00"), vips.ErrUnsupportedOperation},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), vips.ErrUnsupportedOperation},
		{"avif", append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p', 'a', 'v', 'i', 'f'}, make([]byte, 12)...), vips.ErrUnsupportedOperation},
	}
	for _, tc := range unsupported {
		t.Run("unsupported-"+tc.name, func(t *testing.T) {
			out, report, err := vips.EditMetadata(tc.data, vips.MetadataEdit{Title: validTitle})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if out != nil || report != nil {
				t.Fatalf("output/report not nil on error: out=%v report=%v", out, report)
			}
		})
	}

	invalid := []struct {
		name string
		data []byte
		edit vips.MetadataEdit
		want error
	}{
		{"field-too-large", pngSource, vips.MetadataEdit{Title: editStringPtr(strings.Repeat("a", 65536))}, vips.ErrMetadataTooLarge},
		{"too-many-keywords", pngSource, vips.MetadataEdit{Keywords: editTooManyKeywordsPtr()}, vips.ErrMetadataTooLarge},
		{"invalid-date", pngSource, vips.MetadataEdit{DateCreated: editStringPtr("not-a-date")}, vips.ErrInvalidOption},
		{"invalid-date-values", pngSource, vips.MetadataEdit{DateModified: editStringPtr("2026-13-40")}, vips.ErrInvalidOption},
		{"control-character", pngSource, vips.MetadataEdit{Description: editStringPtr("bad\x01text")}, vips.ErrInvalidOption},
		{"nul-character", pngSource, vips.MetadataEdit{Title: editStringPtr("bad\x00text")}, vips.ErrInvalidOption},
		{"invalid-utf8", pngSource, vips.MetadataEdit{Creator: editStringPtr(string([]byte{0xff}))}, vips.ErrInvalidOption},
		{"empty-keyword", pngSource, vips.MetadataEdit{Keywords: editKeywordsPtr("ok", "")}, vips.ErrInvalidOption},
		{"jpeg-app1-limit", jpegSource, vips.MetadataEdit{Description: editStringPtr(strings.Repeat("a", 65000))}, vips.ErrMetadataTooLarge},
	}
	for _, tc := range invalid {
		t.Run("invalid-"+tc.name, func(t *testing.T) {
			out, report, err := vips.EditMetadata(tc.data, tc.edit)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if out != nil || report != nil {
				t.Fatalf("output/report not nil on error: out=%v report=%v", out, report)
			}
		})
	}

	t.Run("xmp-size-cap", func(t *testing.T) {
		bigKeyword := strings.Repeat("b", 60000)
		keywords := make([]string, 20)
		for index := range keywords {
			keywords[index] = bigKeyword
		}
		for _, tc := range []struct {
			name string
			data []byte
		}{
			{"png", pngSource},
			{"webp", scrubWebPMetadataFixture()},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out, report, err := vips.EditMetadata(tc.data, vips.MetadataEdit{Keywords: &keywords})
				if !errors.Is(err, vips.ErrMetadataTooLarge) {
					t.Fatalf("error = %v, want ErrMetadataTooLarge", err)
				}
				if out != nil || report != nil {
					t.Fatalf("output/report not nil on error: out=%v report=%v", out, report)
				}
			})
		}
	})

	t.Run("empty-keyword-list-clears", func(t *testing.T) {
		edit := vips.MetadataEdit{Keywords: editEmptyKeywordsPtr()}
		out, report, err := vips.EditMetadata(pngSource, edit)
		if err != nil {
			t.Fatalf("EditMetadata: %v", err)
		}
		if len(out) == 0 || report == nil || report.XMP.Creator != "Tester" || len(report.XMP.Keywords) != 0 {
			t.Fatalf("out=%d report=%+v", len(out), report)
		}
	})

	malformed := []struct {
		name string
		data []byte
	}{
		{"jpeg-soi-only", []byte{0xFF, 0xD8, 0xFF}},
		{"jpeg-no-sof", []byte{0xFF, 0xD8, 0xFF, 0xD9}},
		{"jpeg-no-sos", func() []byte {
			out := []byte{0xFF, 0xD8}
			out = append(out, probeJPEGSegment(0xC0, []byte{8, 0, 8, 0, 8, 1, 1, 0x11, 0})...)
			out = append(out, 0xFF, 0xD9)
			return out
		}()},
		{"jpeg-truncated-scan", func() []byte {
			data := probeRealJPEG(t, 16, 12)
			return data[:len(data)-2]
		}()},
		{"jpeg-bad-marker", []byte{0xFF, 0xD8, 0xFF, 0x00, 0xFF, 0xD9}},
		{"png-no-idat", func() []byte {
			out := append([]byte(nil), probePNGSignature...)
			out = append(out, probePNGIHDR(8, 8)...)
			out = append(out, probePNGChunk("IEND", nil)...)
			return out
		}()},
		{"png-no-ihdr", func() []byte {
			out := append([]byte(nil), probePNGSignature...)
			out = append(out, probePNGChunk("tEXt", probePNGTextPayload("Comment", "hi"))...)
			out = append(out, probePNGChunk("IEND", nil)...)
			return out
		}()},
		{"png-missing-iend", func() []byte {
			data := scrubBuildRealPNG(t, 20, 12)
			return data[:len(data)-12]
		}()},
		{"png-trailing-after-iend", append(append([]byte(nil), scrubBuildRealPNG(t, 20, 12)...), 1, 2, 3)},
		{"png-truncated", func() []byte {
			data := scrubBuildRealPNG(t, 20, 12)
			return data[:len(data)-6]
		}()},
		{"webp-riff-size-mismatch", func() []byte {
			data := append([]byte(nil), scrubWebPMetadataFixture()...)
			binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)))
			return data
		}()},
		{"webp-no-image", probeWebPRIFF(probeWebPChunk("VP8X", probeVP8X(0x04, 10, 10)))},
		{"webp-bad-vp8x", probeWebPRIFF(
			probeWebPChunk("VP8X", []byte{0, 0, 0, 0}),
			probeWebPChunk("VP8L", probeVP8LHeader(10, 10, false)),
		)},
		{"webp-truncated", func() []byte {
			data := scrubWebPMetadataFixture()
			return data[:len(data)-5]
		}()},
	}
	for _, tc := range malformed {
		t.Run("malformed-"+tc.name, func(t *testing.T) {
			out, report, err := vips.EditMetadata(tc.data, vips.MetadataEdit{Title: validTitle})
			if err == nil {
				t.Fatalf("EditMetadata succeeded with out=%d bytes report=%+v", len(out), report)
			}
			if out != nil || report != nil {
				t.Fatalf("output/report not nil on error: out=%v report=%v", out, report)
			}
		})
	}

	t.Run("malformed-existing-app13", func(t *testing.T) {
		base := probeRealJPEG(t, 16, 12)
		badAPP13 := probeJPEGSegment(0xED, append([]byte("Photoshop 3.0\x00"), []byte("NOPE")...))
		source := scrubInjectJPEGSegments(t, base, badAPP13)
		out, report, err := vips.EditMetadata(source, vips.MetadataEdit{Title: validTitle})
		if err == nil || out != nil || report != nil {
			t.Fatalf("EditMetadata succeeded on malformed APP13: out=%v report=%v err=%v", out, report, err)
		}
	})
}

func TestEditMetadataExtendedIPTCLength(t *testing.T) {
	largeDescription := strings.Repeat("L", 40000)
	source := scrubJPEGMetadataFixture()
	edit := vips.MetadataEdit{Description: editStringPtr(largeDescription)}
	out, report, err := vips.EditMetadata(source, edit)
	if err != nil {
		t.Fatalf("EditMetadata: %v", err)
	}
	if report.XMP.Description != largeDescription {
		t.Fatalf("XMP Description length = %d, want %d", len(report.XMP.Description), len(largeDescription))
	}
	if report.IPTC.Caption != largeDescription {
		t.Fatalf("IPTC Caption length = %d, want %d", len(report.IPTC.Caption), len(largeDescription))
	}
	if report.IPTC.City != "Madrid" {
		t.Fatalf("preserved IPTC lost: %+v", report.IPTC)
	}
	probed, err := vips.ProbeMetadata(out)
	if err != nil {
		t.Fatalf("ProbeMetadata: %v", err)
	}
	editAssertReportsEqual(t, report, probed, false)
	outAgain, _, err := vips.EditMetadata(out, edit)
	if err != nil {
		t.Fatalf("second EditMetadata: %v", err)
	}
	if !bytes.Equal(out, outAgain) {
		t.Fatal("extended IPTC edit is not idempotent")
	}
}

func TestEditMetadataNoOp(t *testing.T) {
	cases := []struct {
		name   string
		data   []byte
		format vips.Format
	}{
		{"jpeg", scrubJPEGMetadataFixture(), vips.FormatJPEG},
		{"png", scrubPNGMetadataFixture(), vips.FormatPNG},
		{"webp", scrubWebPMetadataFixture(), vips.FormatWebP},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sourceCopy := append([]byte(nil), tc.data...)
			out, report, err := vips.EditMetadata(tc.data, vips.MetadataEdit{})
			if err != nil {
				t.Fatalf("EditMetadata no-op: %v", err)
			}
			if !bytes.Equal(out, tc.data) {
				t.Fatal("empty MetadataEdit changed bytes")
			}
			if !bytes.Equal(tc.data, sourceCopy) {
				t.Fatal("empty MetadataEdit mutated input")
			}
			if report == nil || report.Format != tc.format || len(report.Warnings) != 0 {
				t.Fatalf("report = %+v", report)
			}
			probed, err := vips.ProbeMetadata(tc.data)
			if err != nil {
				t.Fatalf("ProbeMetadata: %v", err)
			}
			editAssertReportsEqual(t, report, probed, false)
		})
	}
}

func TestEditMetadataFile(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		data []byte
		ext  string
	}{
		{"jpeg", scrubJPEGMetadataFixture(), ".jpg"},
		{"png", scrubPNGMetadataFixture(), ".png"},
		{"webp", scrubWebPMetadataFixture(), ".webp"},
	}
	edit := vips.MetadataEdit{Title: editStringPtr("File Title"), Creator: editStringPtr("File Creator")}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, "sample"+tc.ext)
			if err := os.WriteFile(path, tc.data, 0o644); err != nil {
				t.Fatalf("write file: %v", err)
			}
			out, report, err := vips.EditMetadataFile(path, edit)
			if err != nil {
				t.Fatalf("EditMetadataFile: %v", err)
			}
			if report == nil || report.XMP.Title != "File Title" {
				t.Fatalf("report = %+v", report)
			}
			after, _ := os.ReadFile(path)
			if !bytes.Equal(after, tc.data) {
				t.Fatal("EditMetadataFile modified the source file on disk")
			}
			direct, _, err := vips.EditMetadata(tc.data, edit)
			if err != nil {
				t.Fatalf("EditMetadata: %v", err)
			}
			if !bytes.Equal(out, direct) {
				t.Fatal("EditMetadataFile output differs from EditMetadata")
			}
		})
	}
	if _, _, err := vips.EditMetadataFile("", edit); !errors.Is(err, vips.ErrInvalidOption) {
		t.Fatalf("empty path error = %v", err)
	}
	if _, _, err := vips.EditMetadataFile(filepath.Join(dir, "missing.png"), edit); err == nil {
		t.Fatal("expected error for missing file")
	}
	emptyPath := filepath.Join(dir, "empty.png")
	if err := os.WriteFile(emptyPath, nil, 0o644); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	if _, _, err := vips.EditMetadataFile(emptyPath, edit); !errors.Is(err, vips.ErrEmptyInput) {
		t.Fatalf("empty file error = %v", err)
	}
}
