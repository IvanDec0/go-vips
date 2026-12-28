package vips_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/IvanDec0/go-vips/vips"
)

func scrubExifTIFF() []byte {
	return probeDefaultTIFF(binary.LittleEndian)
}

func scrubWebPMetadataFixture() []byte {
	exif := scrubExifTIFF()
	return probeWebPRIFF(
		probeWebPChunk("VP8X", probeVP8X(0x3C, 80, 60)),
		probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), exif...)),
		probeWebPChunk("XMP ", []byte(probeTestXMP)),
		probeWebPChunk("ICCP", probeTestICC()),
		probeWebPChunk("VP8L", probeVP8LHeader(80, 60, true)),
	)
}

func scrubJPEGMetadataFixture() []byte {
	return probeBuildJPEG(scrubExifTIFF(), []byte(probeTestXMP), probeIPTCData(), probeTestICC(), "JPEG comment", 320, 200)
}

func scrubPNGMetadataFixture() []byte {
	return probeBuildPNG(640, 480, scrubExifTIFF(), []byte(probeTestXMP), "PNG comment", "Description", "Compressed description", probeTestICC())
}

func scrubInjectJPEGSegments(t *testing.T, base []byte, segments ...[]byte) []byte {
	t.Helper()
	if len(base) < 2 || base[0] != 0xFF || base[1] != 0xD8 {
		t.Fatal("base JPEG does not start with SOI")
	}
	out := make([]byte, 0, len(base)+64)
	out = append(out, base[:2]...)
	for _, segment := range segments {
		out = append(out, segment...)
	}
	out = append(out, base[2:]...)
	return out
}

func scrubInjectPNGChunks(t *testing.T, base []byte, chunks ...[]byte) []byte {
	t.Helper()
	if len(base) < 33 || !bytes.Equal(base[:8], probePNGSignature) || string(base[12:16]) != "IHDR" {
		t.Fatal("base PNG does not start with IHDR")
	}
	ihdrEnd := 8 + 12 + int(binary.BigEndian.Uint32(base[8:12]))
	out := make([]byte, 0, len(base)+64)
	out = append(out, base[:ihdrEnd]...)
	for _, chunk := range chunks {
		out = append(out, chunk...)
	}
	out = append(out, base[ihdrEnd:]...)
	return out
}

func scrubJPEGMetadataSegments(t *testing.T) [][]byte {
	t.Helper()
	exifPayload := append([]byte("Exif\x00\x00"), scrubExifTIFF()...)
	xmpPayload := append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte(probeTestXMP)...)
	segments := [][]byte{
		probeJPEGSegment(0xE1, exifPayload),
		probeJPEGSegment(0xE1, xmpPayload),
		probeJPEGICCSegments(probeTestICC()),
	}
	segments = append(segments,
		probeJPEGSegment(0xED, probePhotoshopIPTC(probeIPTCData())),
		probeJPEGSegment(0xFE, []byte("JPEG comment")),
	)
	return segments
}

func scrubPNGiCCPPayload(profile []byte) []byte {
	payload := append([]byte("ICC Profile\x00"), 0)
	return append(payload, probeZlib(profile)...)
}

func scrubPNGMetadataChunks(t *testing.T) [][]byte {
	t.Helper()
	return [][]byte{
		probePNGChunk("eXIf", scrubExifTIFF()),
		probePNGChunk("iTXt", probePNGiTXTPayload("XML:com.adobe.xmp", "", probeTestXMP)),
		probePNGChunk("tEXt", probePNGTextPayload("Comment", "PNG comment")),
		probePNGChunk("zTXt", probePNGzTXTPayload("Description", "Compressed description")),
		probePNGChunk("iCCP", scrubPNGiCCPPayload(probeTestICC())),
	}
}

func scrubInjectJPEGMetadata(t *testing.T, base []byte) []byte {
	t.Helper()
	return scrubInjectJPEGSegments(t, base, scrubJPEGMetadataSegments(t)...)
}

func scrubInjectPNGMetadata(t *testing.T, base []byte) []byte {
	t.Helper()
	chunks := append(scrubPNGMetadataChunks(t), probePNGChunk("pHYs", []byte{0, 0, 0x0B, 0x13, 0, 0, 0x0B, 0x13, 1}))
	return scrubInjectPNGChunks(t, base, chunks...)
}

func scrubBuildRealWebP(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 13), G: uint8(y * 17), B: 90, A: uint8(180 + (x+y)%70)})
		}
	}
	data, err := vips.EncodeGoImage(canvas, vips.Options{Type: vips.FormatWebP})
	if err != nil {
		t.Fatalf("encode WebP fixture: %v", err)
	}
	return data
}

func scrubInjectWebPMetadata(t *testing.T, base []byte, alpha bool) []byte {
	t.Helper()
	if len(base) < 12 || string(base[:4]) != "RIFF" || string(base[8:12]) != "WEBP" {
		t.Fatal("base WebP has invalid RIFF header")
	}
	img, err := vips.Decode(base, vips.Options{})
	if err != nil {
		t.Fatalf("decode WebP fixture: %v", err)
	}
	bounds := img.Bounds()
	flags := byte(0x2C) // ICC + EXIF + XMP
	if alpha {
		flags |= 0x10
	}
	body := probeWebPChunk("VP8X", probeVP8X(flags, bounds.Dx(), bounds.Dy()))
	body = append(body, probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), scrubExifTIFF()...))...)
	body = append(body, probeWebPChunk("XMP ", []byte(probeTestXMP))...)
	body = append(body, probeWebPChunk("ICCP", probeTestICC())...)
	body = append(body, base[12:]...)
	out := append([]byte("RIFF"), 0, 0, 0, 0)
	out = append(out, []byte("WEBP")...)
	out = append(out, body...)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	return out
}

func scrubBuildRealPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 11), B: 120, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}
	return buffer.Bytes()
}

func scrubJPEGScanTail(t *testing.T, data []byte) []byte {
	t.Helper()
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		t.Fatal("not a JPEG")
	}
	offset := 2
	for offset < len(data) {
		markerStart := offset
		if data[offset] != 0xFF {
			t.Fatalf("invalid JPEG marker at %d", offset)
		}
		for offset < len(data) && data[offset] == 0xFF {
			offset++
		}
		if offset >= len(data) {
			t.Fatal("truncated JPEG fixture")
		}
		marker := data[offset]
		offset++
		if marker == 0xD9 {
			t.Fatal("JPEG fixture has EOI before SOS")
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if len(data)-offset < 2 {
			t.Fatal("truncated JPEG fixture segment length")
		}
		length := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if length < 2 || length > len(data)-offset {
			t.Fatal("invalid JPEG fixture segment length")
		}
		if marker == 0xDA {
			return data[markerStart:]
		}
		offset += length
	}
	t.Fatal("JPEG fixture has no SOS marker")
	return nil
}

type scrubPNGChunkInfo struct {
	chunkType string
	raw       []byte
	payload   []byte
}

func scrubPNGChunks(t *testing.T, data []byte) []scrubPNGChunkInfo {
	t.Helper()
	if len(data) < 8 || !bytes.Equal(data[:8], probePNGSignature) {
		t.Fatal("PNG fixture has invalid signature")
	}
	var chunks []scrubPNGChunkInfo
	offset := 8
	for offset < len(data) {
		if len(data)-offset < 12 {
			t.Fatalf("truncated PNG fixture at %d", offset)
		}
		length := int(binary.BigEndian.Uint32(data[offset : offset+4]))
		chunkType := string(data[offset+4 : offset+8])
		end := offset + 12 + length
		if end > len(data) {
			t.Fatalf("truncated PNG fixture chunk %s", chunkType)
		}
		chunks = append(chunks, scrubPNGChunkInfo{
			chunkType: chunkType,
			raw:       data[offset:end],
			payload:   data[offset+8 : offset+8+length],
		})
		offset = end
	}
	return chunks
}

func scrubValidatePNGCRCs(t *testing.T, data []byte) {
	t.Helper()
	for _, chunk := range scrubPNGChunks(t, data) {
		if len(chunk.raw) < 12 {
			t.Fatal("PNG chunk shorter than header")
		}
		stored := binary.BigEndian.Uint32(chunk.raw[len(chunk.raw)-4:])
		computed := crc32.ChecksumIEEE(chunk.raw[4 : len(chunk.raw)-4])
		if stored != computed {
			t.Fatalf("PNG chunk %s has CRC 0x%08x, want 0x%08x", chunk.chunkType, stored, computed)
		}
	}
}

func scrubPNGChunkBytes(t *testing.T, data []byte, chunkType string) [][]byte {
	t.Helper()
	var out [][]byte
	for _, chunk := range scrubPNGChunks(t, data) {
		if chunk.chunkType == chunkType {
			out = append(out, chunk.raw)
		}
	}
	return out
}

type scrubWebPChunkInfo struct {
	fourcc  string
	raw     []byte
	payload []byte
}

func scrubWebPChunks(t *testing.T, data []byte) []scrubWebPChunkInfo {
	t.Helper()
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatal("WebP fixture has invalid header")
	}
	riffSize := binary.LittleEndian.Uint32(data[4:8])
	if uint64(riffSize)+8 != uint64(len(data)) {
		t.Fatalf("WebP RIFF size %d does not match length %d", riffSize, len(data))
	}
	var chunks []scrubWebPChunkInfo
	offset := 12
	for offset < len(data) {
		if len(data)-offset < 8 {
			t.Fatalf("truncated WebP fixture at %d", offset)
		}
		fourcc := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		end := offset + 8 + size
		if end > len(data) {
			t.Fatalf("truncated WebP fixture chunk %s", fourcc)
		}
		if size%2 == 1 {
			if end >= len(data) {
				t.Fatalf("WebP fixture chunk %s missing padding", fourcc)
			}
			end++
		}
		chunks = append(chunks, scrubWebPChunkInfo{
			fourcc:  fourcc,
			raw:     data[offset:end],
			payload: data[offset+8 : offset+8+size],
		})
		offset = end
	}
	return chunks
}

func scrubWebPChunkBytes(t *testing.T, data []byte, fourcc string) [][]byte {
	t.Helper()
	var out [][]byte
	for _, chunk := range scrubWebPChunks(t, data) {
		if chunk.fourcc == fourcc {
			out = append(out, chunk.raw)
		}
	}
	return out
}

func scrubCompareChunkSequence(t *testing.T, label string, want, got [][]byte) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("%s chunk count = %d, want %d", label, len(got), len(want))
	}
	for index := range want {
		if !bytes.Equal(want[index], got[index]) {
			t.Fatalf("%s chunk %d bytes changed", label, index)
		}
	}
}

func scrubAssertNoIdentifyingMetadata(t *testing.T, report *vips.MetadataReport) {
	t.Helper()
	if report.XMP.Present {
		t.Fatal("XMP still present")
	}
	if report.GPS.Present {
		t.Fatal("GPS still present")
	}
	if report.IPTC.Present {
		t.Fatalf("IPTC still present: %+v", report.IPTC)
	}
	if len(report.Comments) != 0 {
		t.Fatalf("Comments still present: %v", report.Comments)
	}
	if len(report.Text) != 0 {
		t.Fatalf("Text still present: %+v", report.Text)
	}
	if report.Thumbnail {
		t.Fatal("EXIF thumbnail still present")
	}
	if report.EXIF.Make != "" || report.EXIF.Model != "" || report.EXIF.Software != "" ||
		report.EXIF.ImageDescription != "" || report.EXIF.Artist != "" || report.EXIF.Copyright != "" {
		t.Fatalf("EXIF descriptive fields still present: %+v", report.EXIF)
	}
}

func TestScrubMetadataRoundTrip(t *testing.T) {
	cases := []struct {
		name        string
		data        []byte
		wantFormat  vips.Format
		wantRemoved vips.MetadataKind
		wantWidth   int
		wantHeight  int
		payload     func(t *testing.T, data []byte) [][]byte
	}{
		{
			name:        "jpeg",
			data:        scrubJPEGMetadataFixture(),
			wantFormat:  vips.FormatJPEG,
			wantRemoved: vips.MetadataEXIF | vips.MetadataGPS | vips.MetadataXMP | vips.MetadataIPTC | vips.MetadataComments,
			wantWidth:   320,
			wantHeight:  200,
			payload: func(t *testing.T, data []byte) [][]byte {
				return [][]byte{scrubJPEGScanTail(t, data)}
			},
		},
		{
			name:        "png",
			data:        scrubPNGMetadataFixture(),
			wantFormat:  vips.FormatPNG,
			wantRemoved: vips.MetadataEXIF | vips.MetadataGPS | vips.MetadataXMP | vips.MetadataComments,
			wantWidth:   640,
			wantHeight:  480,
			payload: func(t *testing.T, data []byte) [][]byte {
				return scrubPNGChunkBytes(t, data, "IDAT")
			},
		},
		{
			name:        "webp",
			data:        scrubWebPMetadataFixture(),
			wantFormat:  vips.FormatWebP,
			wantRemoved: vips.MetadataEXIF | vips.MetadataGPS | vips.MetadataXMP,
			wantWidth:   80,
			wantHeight:  60,
			payload: func(t *testing.T, data []byte) [][]byte {
				return scrubWebPChunkBytes(t, data, "VP8L")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(tc.data, vips.ScrubOptions{})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report == nil {
				t.Fatal("ScrubMetadata returned nil report")
			}
			if report.Format != tc.wantFormat || report.Before == nil || report.After == nil {
				t.Fatalf("report = %+v", report)
			}
			if report.RemovedKinds != tc.wantRemoved {
				t.Fatalf("RemovedKinds = 0x%02x, want 0x%02x", report.RemovedKinds, tc.wantRemoved)
			}
			if report.RemovedBlocks == 0 {
				t.Fatal("RemovedBlocks = 0, want > 0")
			}
			if report.RemovedBytes != len(tc.data)-len(out) {
				t.Fatalf("RemovedBytes = %d, want %d", report.RemovedBytes, len(tc.data)-len(out))
			}
			if report.Before.Width != tc.wantWidth || report.Before.Height != tc.wantHeight {
				t.Fatalf("Before dimensions = %dx%d, want %dx%d", report.Before.Width, report.Before.Height, tc.wantWidth, tc.wantHeight)
			}
			if report.After.Width != tc.wantWidth || report.After.Height != tc.wantHeight {
				t.Fatalf("After dimensions = %dx%d, want %dx%d", report.After.Width, report.After.Height, tc.wantWidth, tc.wantHeight)
			}
			if report.Before.Orientation != 6 || !report.Before.GPS.Present || !report.Before.XMP.Present || !report.Before.ICC.Present {
				t.Fatalf("Before report = %+v", report.Before)
			}
			if report.After.Orientation != 6 {
				t.Fatalf("After.Orientation = %d, want 6", report.After.Orientation)
			}
			if !report.After.ICC.Present || report.After.ICC.Description != "Test Profile" || report.After.ICC.Size != len(probeTestICC()) {
				t.Fatalf("After.ICC = %+v", report.After.ICC)
			}
			scrubAssertNoIdentifyingMetadata(t, report.After)

			probed, err := vips.ProbeMetadata(out)
			if err != nil {
				t.Fatalf("ProbeMetadata(scrubbed): %v", err)
			}
			if probed.Format != tc.wantFormat || probed.Orientation != 6 || !probed.ICC.Present {
				t.Fatalf("scrubbed re-probe = %+v", probed)
			}
			scrubAssertNoIdentifyingMetadata(t, probed)

			scrubCompareChunkSequence(t, tc.name+" payload", tc.payload(t, tc.data), tc.payload(t, out))

			again, secondReport, err := vips.ScrubMetadata(out, vips.ScrubOptions{})
			if err != nil {
				t.Fatalf("second ScrubMetadata: %v", err)
			}
			if !bytes.Equal(again, out) {
				t.Fatal("scrubbing an already scrubbed fixture changed bytes")
			}
			if secondReport.RemovedBytes != 0 {
				t.Fatalf("second RemovedBytes = %d, want 0", secondReport.RemovedBytes)
			}
			if secondReport.After.Orientation != 6 {
				t.Fatalf("second After.Orientation = %d, want 6", secondReport.After.Orientation)
			}
		})
	}
}

func TestScrubMetadataSelectiveKinds(t *testing.T) {
	t.Run("jpeg", func(t *testing.T) {
		source := scrubJPEGMetadataFixture()
		t.Run("keep-exif", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepEXIF: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.EXIF.Make != "TestCam" || report.After.EXIF.Model != "Model X" || !report.After.GPS.Present {
				t.Fatalf("EXIF not kept: %+v", report.After)
			}
			if report.After.Orientation != 6 || !report.After.Thumbnail {
				t.Fatalf("orientation/thumbnail not kept: orientation=%d thumbnail=%v", report.After.Orientation, report.After.Thumbnail)
			}
			if report.After.XMP.Present || report.After.IPTC.Present || len(report.After.Comments) != 0 {
				t.Fatalf("other metadata not removed: %+v", report.After)
			}
			if report.RemovedKinds&vips.MetadataEXIF != 0 || report.RemovedKinds&vips.MetadataGPS != 0 {
				t.Fatalf("RemovedKinds = 0x%02x, should not include EXIF/GPS", report.RemovedKinds)
			}
			if report.RemovedKinds&vips.MetadataXMP == 0 || report.RemovedKinds&vips.MetadataIPTC == 0 || report.RemovedKinds&vips.MetadataComments == 0 {
				t.Fatalf("RemovedKinds = 0x%02x, missing XMP/IPTC/Comments", report.RemovedKinds)
			}
		})
		t.Run("keep-xmp", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepXMP: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if !report.After.XMP.Present || report.After.XMP.XML != probeTestXMP {
				t.Fatalf("XMP not kept: %+v", report.After.XMP)
			}
			if report.After.EXIF.Make != "" || report.After.GPS.Present || report.After.Orientation != 6 {
				t.Fatalf("EXIF scrub wrong: %+v orientation=%d", report.After.EXIF, report.After.Orientation)
			}
			if report.After.IPTC.Present || len(report.After.Comments) != 0 || !report.After.ICC.Present {
				t.Fatalf("After report = %+v", report.After)
			}
			if report.RemovedKinds&vips.MetadataXMP != 0 || report.RemovedKinds&vips.MetadataEXIF == 0 {
				t.Fatalf("RemovedKinds = 0x%02x", report.RemovedKinds)
			}
		})
		t.Run("keep-iptc", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepIPTC: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if !report.After.IPTC.Present || report.After.IPTC.Title != "Sunset Title" || len(report.After.IPTC.Keywords) != 2 {
				t.Fatalf("IPTC not kept: %+v", report.After.IPTC)
			}
			if report.After.EXIF.Make != "" || report.After.XMP.Present || len(report.After.Comments) != 0 {
				t.Fatalf("other metadata not removed: %+v", report.After)
			}
		})
		t.Run("keep-comments", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepComments: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if len(report.After.Comments) != 1 || report.After.Comments[0] != "JPEG comment" {
				t.Fatalf("Comments = %v", report.After.Comments)
			}
			if report.After.EXIF.Make != "" || report.After.XMP.Present || report.After.IPTC.Present || !report.After.ICC.Present {
				t.Fatalf("After report = %+v", report.After)
			}
		})
		t.Run("keep-all-is-noop", func(t *testing.T) {
			opts := vips.ScrubOptions{KeepEXIF: true, KeepXMP: true, KeepIPTC: true, KeepComments: true}
			out, report, err := vips.ScrubMetadata(source, opts)
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if !bytes.Equal(out, source) {
				t.Fatal("keeping all metadata changed the container bytes")
			}
			if report.RemovedBlocks != 0 || report.RemovedKinds != 0 || report.RemovedBytes != 0 {
				t.Fatalf("report = %+v", report)
			}
		})
		t.Run("strip-icc", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{StripICC: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.ICC.Present {
				t.Fatal("ICC still present")
			}
			if report.RemovedKinds&vips.MetadataICC == 0 {
				t.Fatalf("RemovedKinds = 0x%02x, missing ICC", report.RemovedKinds)
			}
			if report.After.Orientation != 6 {
				t.Fatalf("orientation = %d, want 6", report.After.Orientation)
			}
		})
		t.Run("drop-orientation", func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{DropOrientation: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.Orientation != 0 {
				t.Fatalf("After.Orientation = %d, want 0", report.After.Orientation)
			}
			if report.RemovedKinds&vips.MetadataOrientation == 0 {
				t.Fatalf("RemovedKinds = 0x%02x, missing orientation", report.RemovedKinds)
			}
			if bytes.Contains(out, []byte("Exif\x00\x00")) {
				t.Fatal("orientation-only EXIF block still present in dropped-orientation output")
			}
			scrubAssertNoIdentifyingMetadata(t, report.After)
		})
		t.Run("keep-exif-drop-orientation", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepEXIF: true, DropOrientation: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.Orientation != 0 {
				t.Fatalf("After.Orientation = %d, want 0", report.After.Orientation)
			}
			if report.After.EXIF.Make != "TestCam" || !report.After.GPS.Present || !report.After.Thumbnail {
				t.Fatalf("EXIF/GPS/thumbnail not kept: %+v thumbnail=%v", report.After, report.After.Thumbnail)
			}
			if report.RemovedKinds&vips.MetadataOrientation == 0 {
				t.Fatalf("RemovedKinds = 0x%02x, missing orientation", report.RemovedKinds)
			}
			if report.RemovedKinds&vips.MetadataEXIF != 0 {
				t.Fatalf("RemovedKinds = 0x%02x, EXIF should be kept", report.RemovedKinds)
			}
		})
	})

	t.Run("png", func(t *testing.T) {
		source := scrubPNGMetadataFixture()
		t.Run("keep-comments", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepComments: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if len(report.After.Text) != 2 || len(report.After.Comments) != 2 {
				t.Fatalf("text/comments not kept: text=%+v comments=%v", report.After.Text, report.After.Comments)
			}
			foundComment, foundDescription := false, false
			for _, entry := range report.After.Text {
				switch entry.Keyword {
				case "Comment":
					foundComment = entry.Text == "PNG comment"
				case "Description":
					foundDescription = entry.Text == "Compressed description"
				}
			}
			if !foundComment || !foundDescription {
				t.Fatalf("Text = %+v", report.After.Text)
			}
			if report.After.XMP.Present || report.After.EXIF.Make != "" || !report.After.ICC.Present {
				t.Fatalf("After = %+v", report.After)
			}
		})
		t.Run("keep-all-is-noop", func(t *testing.T) {
			opts := vips.ScrubOptions{KeepEXIF: true, KeepXMP: true, KeepIPTC: true, KeepComments: true}
			out, report, err := vips.ScrubMetadata(source, opts)
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if !bytes.Equal(out, source) {
				t.Fatal("keeping all metadata changed PNG bytes")
			}
			if report.RemovedBlocks != 0 {
				t.Fatalf("RemovedBlocks = %d", report.RemovedBlocks)
			}
		})
		t.Run("strip-icc", func(t *testing.T) {
			_, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{StripICC: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.ICC.Present || report.RemovedKinds&vips.MetadataICC == 0 {
				t.Fatalf("After.ICC=%+v RemovedKinds=0x%02x", report.After.ICC, report.RemovedKinds)
			}
		})
		t.Run("drop-orientation", func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{DropOrientation: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.Orientation != 0 || report.RemovedKinds&vips.MetadataOrientation == 0 {
				t.Fatalf("After.Orientation=%d RemovedKinds=0x%02x", report.After.Orientation, report.RemovedKinds)
			}
			for _, chunk := range scrubPNGChunks(t, out) {
				if chunk.chunkType == "eXIf" {
					t.Fatal("eXIf chunk still present with DropOrientation")
				}
			}
		})
		t.Run("keep-exif-drop-orientation", func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepEXIF: true, DropOrientation: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.Orientation != 0 || report.After.EXIF.Make != "TestCam" || !report.After.GPS.Present {
				t.Fatalf("After = %+v orientation=%d", report.After, report.After.Orientation)
			}
			scrubValidatePNGCRCs(t, out)
		})
	})

	t.Run("webp", func(t *testing.T) {
		source := scrubWebPMetadataFixture()
		t.Run("keep-exif", func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepEXIF: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.EXIF.Make != "TestCam" || report.After.Orientation != 6 || !report.After.GPS.Present {
				t.Fatalf("EXIF not kept: %+v", report.After)
			}
			if report.After.XMP.Present {
				t.Fatal("XMP not removed")
			}
			scrubWebPChunks(t, out)
		})
		t.Run("strip-icc", func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{StripICC: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.ICC.Present {
				t.Fatal("ICCP not removed")
			}
			if report.After.VP8XFlags != 0x18 { // alpha (0x10) + EXIF (0x08); orientation-only EXIF remains
				t.Fatalf("VP8XFlags = 0x%02x, want 0x18", report.After.VP8XFlags)
			}
			scrubWebPChunks(t, out)
		})
		t.Run("drop-orientation", func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{DropOrientation: true})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if report.After.Orientation != 0 {
				t.Fatalf("After.Orientation = %d", report.After.Orientation)
			}
			if report.After.VP8XFlags != 0x30 { // alpha + ICC; EXIF and XMP removed
				t.Fatalf("VP8XFlags = 0x%02x, want 0x30", report.After.VP8XFlags)
			}
			for _, chunk := range scrubWebPChunks(t, out) {
				if chunk.fourcc == "EXIF" || chunk.fourcc == "XMP " {
					t.Fatalf("metadata chunk %s still present", chunk.fourcc)
				}
			}
		})
		t.Run("keep-all-is-noop", func(t *testing.T) {
			opts := vips.ScrubOptions{KeepEXIF: true, KeepXMP: true, KeepIPTC: true, KeepComments: true}
			out, report, err := vips.ScrubMetadata(source, opts)
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if !bytes.Equal(out, source) {
				t.Fatal("keeping all metadata changed WebP bytes")
			}
			if report.RemovedBlocks != 0 {
				t.Fatalf("RemovedBlocks = %d", report.RemovedBlocks)
			}
		})
	})
}

func TestScrubMetadataBigEndianEXIFOrientationStrip(t *testing.T) {
	exif := probeBuildTIFF(binary.BigEndian, "ifd0", probeDefaultDirs(binary.BigEndian, 8, "N", "W", probeDefaultLat, probeDefaultLon, 0, probeDefaultAlt))
	data := probeWebPRIFF(
		probeWebPChunk("VP8X", probeVP8X(0x08, 40, 30)),
		probeWebPChunk("EXIF", exif),
		probeWebPChunk("VP8L", probeVP8LHeader(40, 30, false)),
	)
	out, report, err := vips.ScrubMetadata(data, vips.ScrubOptions{KeepEXIF: true, DropOrientation: true})
	if err != nil {
		t.Fatalf("ScrubMetadata: %v", err)
	}
	if report.After.Orientation != 0 {
		t.Fatalf("After.Orientation = %d, want 0", report.After.Orientation)
	}
	if report.After.EXIF.Make != "TestCam" || report.After.EXIF.InteroperabilityIndex != "R98" {
		t.Fatalf("EXIF fields lost: %+v", report.After.EXIF)
	}
	if !report.After.GPS.Present {
		t.Fatal("GPS lost")
	}
	scrubWebPChunks(t, out)
}

func TestScrubMetadataMultiSegmentMetadata(t *testing.T) {
	t.Run("jpeg", func(t *testing.T) {
		exif := scrubExifTIFF()
		base := probeBuildJPEG(nil, nil, nil, nil, "", 64, 48)
		segments := [][]byte{
			probeJPEGSegment(0xE0, []byte("JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00")),
			probeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), exif...)),
			probeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), exif...)),
			probeJPEGSegment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte(probeTestXMP)...)),
			probeJPEGSegment(0xE1, append([]byte("http://ns.adobe.com/xmp/extension/\x00"), []byte("extended")...)),
		}
		segments = append(segments, probeJPEGICCSegments(probeTestICC()))
		segments = append(segments,
			probeJPEGSegment(0xE2, []byte("FPXR\x00other\x00")),
			probeJPEGSegment(0xED, probePhotoshopIPTC(probeIPTCData())),
			probeJPEGSegment(0xED, probePhotoshopIPTC(probeIPTCData())),
			probeJPEGSegment(0xFE, []byte("comment one")),
			probeJPEGSegment(0xFE, []byte("comment two")),
			probeJPEGSegment(0xE1, append([]byte("http://example.com/other\x00"), []byte("kept")...)),
		)
		source := scrubInjectJPEGSegments(t, base, segments...)
		scanBefore := scrubJPEGScanTail(t, source)

		out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
		if err != nil {
			t.Fatalf("ScrubMetadata: %v", err)
		}
		if report.After.Orientation != 6 || report.After.EXIF.Make != "" {
			t.Fatalf("After = %+v", report.After)
		}
		scrubAssertNoIdentifyingMetadata(t, report.After)
		if !report.After.ICC.Present || report.After.ICC.Truncated {
			t.Fatalf("multi-chunk ICC = %+v", report.After.ICC)
		}
		if bytes.Count(out, []byte("Exif\x00\x00")) != 1 {
			t.Fatalf("output has %d EXIF prefixes, want 1 minimal orientation block", bytes.Count(out, []byte("Exif\x00\x00")))
		}
		if bytes.Contains(out, []byte("http://ns.adobe.com/xap/1.0/")) || bytes.Contains(out, []byte("http://ns.adobe.com/xmp/extension/")) {
			t.Fatal("XMP segment bytes remain")
		}
		if !bytes.Contains(out, []byte("FPXR")) {
			t.Fatal("unknown APP2 segment was removed")
		}
		if !bytes.Contains(out, []byte("http://example.com/other\x00kept")) {
			t.Fatal("unknown APP1 segment was removed")
		}
		if !bytes.Contains(out, []byte("JFIF\x00")) {
			t.Fatal("APP0 JFIF segment was removed")
		}
		if bytes.Contains(out, []byte("comment one")) || bytes.Contains(out, []byte("comment two")) {
			t.Fatal("COM comments remain")
		}
		if bytes.Contains(out, []byte("Photoshop 3.0")) {
			t.Fatal("APP13 IPTC block remains")
		}
		if !bytes.Equal(scanBefore, scrubJPEGScanTail(t, out)) {
			t.Fatal("JPEG scan tail changed")
		}

		stripped, strippedReport, err := vips.ScrubMetadata(source, vips.ScrubOptions{StripICC: true})
		if err != nil {
			t.Fatalf("ScrubMetadata StripICC: %v", err)
		}
		if strippedReport.After.ICC.Present || !bytes.Contains(stripped, []byte("FPXR")) {
			t.Fatalf("StripICC report = %+v", strippedReport.After)
		}
		if bytes.Contains(stripped, []byte("ICC_PROFILE\x00")) {
			t.Fatal("ICC chunks remain after StripICC")
		}
	})
	t.Run("png", func(t *testing.T) {
		base := scrubBuildRealPNG(t, 32, 24)
		chunks := append(scrubPNGMetadataChunks(t), probePNGChunk("tEXt", probePNGTextPayload("Author", "Ada")), probePNGChunk("tEXt", probePNGTextPayload("Comment", "second comment")))
		chunks = append(chunks, probePNGChunk("pHYs", []byte{0, 0, 0x0B, 0x13, 0, 0, 0x0B, 0x13, 1}), probePNGChunk("tIME", []byte{0x07, 0xEA, 12, 28, 10, 0, 0}))
		source := scrubInjectPNGChunks(t, base, chunks...)
		idatBefore := scrubPNGChunkBytes(t, source, "IDAT")

		out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
		if err != nil {
			t.Fatalf("ScrubMetadata: %v", err)
		}
		if report.After.Orientation != 6 || report.After.EXIF.Make != "" {
			t.Fatalf("After = %+v", report.After)
		}
		scrubAssertNoIdentifyingMetadata(t, report.After)
		scrubValidatePNGCRCs(t, out)
		eXIfChunks := scrubPNGChunkBytes(t, out, "eXIf")
		if len(eXIfChunks) != 1 {
			t.Fatalf("eXIf chunk count = %d, want 1 minimal orientation chunk", len(eXIfChunks))
		}
		scrubCompareChunkSequence(t, "PNG IDAT", idatBefore, scrubPNGChunkBytes(t, out, "IDAT"))
		outChunks := scrubPNGChunks(t, out)
		types := make(map[string]int)
		for _, chunk := range outChunks {
			types[chunk.chunkType]++
		}
		if types["tEXt"] != 0 || types["zTXt"] != 0 || types["iTXt"] != 0 {
			t.Fatalf("text chunks remain: %v", types)
		}
		if types["pHYs"] != 1 || types["tIME"] != 1 {
			t.Fatalf("unrelated ancillary chunks not preserved: %v", types)
		}

		kept, keptReport, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepComments: true, KeepXMP: true, KeepEXIF: true})
		if err != nil {
			t.Fatalf("ScrubMetadata keep: %v", err)
		}
		if !bytes.Equal(kept, source) {
			t.Fatal("keeping PNG metadata changed bytes")
		}
		if keptReport.RemovedBlocks != 0 {
			t.Fatalf("kept report = %+v", keptReport)
		}
	})
	t.Run("webp-odd-padding", func(t *testing.T) {
		exif := scrubExifTIFF()
		source := probeWebPRIFF(
			probeWebPChunk("VP8X", probeVP8X(0x2C, 32, 24)),
			probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), exif...)),
			probeWebPChunk("XMP ", []byte("odd!!")), // 5-byte payload with pad byte
			probeWebPChunk("ICCP", probeTestICC()),
			probeWebPChunk("VP8L", probeVP8LHeader(32, 24, false)),
		)
		out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
		if err != nil {
			t.Fatalf("ScrubMetadata: %v", err)
		}
		if report.After.Orientation != 6 || report.After.XMP.Present || !report.After.ICC.Present {
			t.Fatalf("After = %+v", report.After)
		}
		scrubWebPChunks(t, out)
		if report.After.VP8XFlags != 0x28 { // ICC + EXIF minimal remain; XMP removed
			t.Fatalf("VP8XFlags = 0x%02x, want 0x28", report.After.VP8XFlags)
		}
		if len(out)%2 != 0 {
			t.Fatalf("output WebP length %d is odd", len(out))
		}
	})
}

func scrubAssertPixelsEqual(t *testing.T, want, got image.Image) {
	t.Helper()
	if want.Bounds() != got.Bounds() {
		t.Fatalf("bounds = %v, want %v", got.Bounds(), want.Bounds())
	}
	bounds := want.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			wr, wg, wb, wa := want.At(x, y).RGBA()
			gr, gg, gb, ga := got.At(x, y).RGBA()
			if wr != gr || wg != gg || wb != gb || wa != ga {
				t.Fatalf("pixel (%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,%d)", x, y, gr, gg, gb, ga, wr, wg, wb, wa)
			}
		}
	}
}

func TestScrubMetadataPixelEqualityAndPayloadIdentity(t *testing.T) {
	jpegSource := scrubInjectJPEGMetadata(t, probeRealJPEG(t, 24, 16))
	pngSource := scrubInjectPNGMetadata(t, scrubBuildRealPNG(t, 24, 16))
	webpSource := scrubInjectWebPMetadata(t, scrubBuildRealWebP(t, 24, 16), true)

	cases := []struct {
		name       string
		data       []byte
		payload    func(t *testing.T, data []byte) [][]byte
		wantOrient int
	}{
		{
			name: "jpeg",
			data: jpegSource,
			payload: func(t *testing.T, data []byte) [][]byte {
				return [][]byte{scrubJPEGScanTail(t, data)}
			},
			wantOrient: 6,
		},
		{
			name: "png",
			data: pngSource,
			payload: func(t *testing.T, data []byte) [][]byte {
				return scrubPNGChunkBytes(t, data, "IDAT")
			},
			wantOrient: 6,
		},
		{
			name: "webp",
			data: webpSource,
			payload: func(t *testing.T, data []byte) [][]byte {
				return scrubWebPChunkBytes(t, data, "VP8L")
			},
			wantOrient: 6,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sourceCopy := append([]byte(nil), tc.data...)
			out, report, err := vips.ScrubMetadata(tc.data, vips.ScrubOptions{})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if !bytes.Equal(tc.data, sourceCopy) {
				t.Fatal("ScrubMetadata mutated the input slice")
			}
			if report.After.Orientation != tc.wantOrient {
				t.Fatalf("After.Orientation = %d, want %d", report.After.Orientation, tc.wantOrient)
			}
			scrubAssertNoIdentifyingMetadata(t, report.After)
			if !report.After.ICC.Present {
				t.Fatal("ICC profile was not preserved")
			}
			scrubCompareChunkSequence(t, tc.name+" payload", tc.payload(t, tc.data), tc.payload(t, out))

			wantImage, err := vips.Decode(tc.data, vips.Options{})
			if err != nil {
				t.Fatalf("Decode(input): %v", err)
			}
			gotImage, err := vips.Decode(out, vips.Options{})
			if err != nil {
				t.Fatalf("Decode(scrubbed): %v", err)
			}
			scrubAssertPixelsEqual(t, wantImage, gotImage)
		})
	}
}

func TestScrubMetadataWebPPreservesImageChunks(t *testing.T) {
	source := probeWebPRIFF(
		probeWebPChunk("VP8X", probeVP8X(0x3E, 64, 48)),
		probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), scrubExifTIFF()...)),
		probeWebPChunk("XMP ", []byte(probeTestXMP)),
		probeWebPChunk("ICCP", probeTestICC()),
		probeWebPChunk("ALPH", []byte{0x01, 0x02, 0x03, 0x04, 0x05}),
		probeWebPChunk("VP8 ", append(probeVP8LossyHeader(64, 48), []byte{1, 2, 3}...)),
		probeWebPChunk("ANIM", []byte{0, 0, 0, 0, 0, 0}),
		probeWebPChunk("ANMF", []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}),
	)
	imageChunks := [][]byte{
		scrubWebPChunkBytes(t, source, "ALPH")[0],
		scrubWebPChunkBytes(t, source, "VP8 ")[0],
		scrubWebPChunkBytes(t, source, "ANIM")[0],
		scrubWebPChunkBytes(t, source, "ANMF")[0],
	}
	out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
	if err != nil {
		t.Fatalf("ScrubMetadata: %v", err)
	}
	if report.After.Orientation != 6 || report.After.XMP.Present || report.After.ICC.Present == false {
		t.Fatalf("After = %+v", report.After)
	}
	var got [][]byte
	for _, fourcc := range []string{"ALPH", "VP8 ", "ANIM", "ANMF"} {
		got = append(got, scrubWebPChunkBytes(t, out, fourcc)...)
	}
	scrubCompareChunkSequence(t, "webp image chunks", imageChunks, got)
	scrubWebPChunks(t, out)
	// ANIM flag (0x02) and alpha (0x10) stay; EXIF (0x08) stays for minimal
	// orientation; ICC (0x20) stays; XMP (0x04) clears.
	if report.After.VP8XFlags != 0x3A {
		t.Fatalf("VP8XFlags = 0x%02x, want 0x3A", report.After.VP8XFlags)
	}
}

func TestScrubMetadataNoMetadataNoOp(t *testing.T) {
	webpBase := scrubBuildRealWebP(t, 20, 12)
	webpWithVP8X := probeWebPRIFF(
		probeWebPChunk("VP8X", probeVP8X(0x10, 20, 12)),
		probeWebPChunk("VP8L", probeVP8LHeader(20, 12, true)),
	)
	cases := []struct {
		name      string
		data      []byte
		wantFlags uint8
	}{
		{"jpeg-no-metadata", probeRealJPEG(t, 20, 12), 0},
		{"png-no-metadata", scrubBuildRealPNG(t, 20, 12), 0},
		{"webp-no-vp8x", webpBase, 0},
		{"webp-vp8x-no-metadata", webpWithVP8X, 0x10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(tc.data, vips.ScrubOptions{})
			if err != nil {
				t.Fatalf("ScrubMetadata: %v", err)
			}
			if !bytes.Equal(out, tc.data) {
				t.Fatal("no-metadata input was modified")
			}
			if report.RemovedKinds != 0 || report.RemovedBlocks != 0 || report.RemovedBytes != 0 {
				t.Fatalf("report = %+v", report)
			}
			if report.Before.Orientation != 0 || report.After.Orientation != 0 {
				t.Fatalf("unexpected orientation before=%d after=%d", report.Before.Orientation, report.After.Orientation)
			}
			if report.After.VP8XFlags != tc.wantFlags {
				t.Fatalf("VP8XFlags = 0x%02x, want 0x%02x", report.After.VP8XFlags, tc.wantFlags)
			}
		})
	}

	t.Run("webp-no-vp8x-with-metadata-is-copied", func(t *testing.T) {
		source := probeWebPRIFF(
			probeWebPChunk("EXIF", append([]byte("Exif\x00\x00"), scrubExifTIFF()...)),
			probeWebPChunk("VP8L", probeVP8LHeader(20, 12, false)),
		)
		out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
		if err != nil {
			t.Fatalf("ScrubMetadata: %v", err)
		}
		if !bytes.Equal(out, source) {
			t.Fatal("WebP without VP8X was modified")
		}
		if report.RemovedBlocks != 0 || report.Before.XMP.Present {
			t.Fatalf("report = %+v", report)
		}
	})
}

func TestScrubMetadataZeroLengthMarkers(t *testing.T) {
	t.Run("jpeg", func(t *testing.T) {
		base := probeRealJPEG(t, 8, 8)
		source := scrubInjectJPEGSegments(t, base, probeJPEGSegment(0xFE, nil), probeJPEGSegment(0xE1, nil))
		out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
		if err != nil {
			t.Fatalf("ScrubMetadata: %v", err)
		}
		if report.RemovedBlocks != 1 || report.RemovedKinds != vips.MetadataComments {
			t.Fatalf("report = %+v", report)
		}
		if len(out) != len(base)+4 {
			t.Fatalf("output length = %d, want %d (zero-length APP1 preserved, COM removed)", len(out), len(base)+4)
		}
		if !bytes.Equal(scrubJPEGScanTail(t, source), scrubJPEGScanTail(t, out)) {
			t.Fatal("JPEG scan tail changed")
		}
	})
	t.Run("png", func(t *testing.T) {
		base := scrubBuildRealPNG(t, 8, 8)
		source := scrubInjectPNGChunks(t, base, probePNGChunk("tEXt", nil))
		out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
		if err != nil {
			t.Fatalf("ScrubMetadata: %v", err)
		}
		if report.RemovedBlocks != 1 || len(out) != len(base) {
			t.Fatalf("report=%+v out=%d want %d", report, len(out), len(base))
		}
		if !bytes.Equal(out, base) {
			t.Fatal("zero-length text removal did not restore base PNG")
		}
		kept, _, err := vips.ScrubMetadata(source, vips.ScrubOptions{KeepComments: true})
		if err != nil {
			t.Fatalf("ScrubMetadata keep: %v", err)
		}
		if !bytes.Equal(kept, source) {
			t.Fatal("KeepComments did not preserve zero-length tEXt chunk")
		}
	})
	t.Run("webp", func(t *testing.T) {
		source := probeWebPRIFF(
			probeWebPChunk("VP8X", probeVP8X(0x00, 8, 8)),
			probeWebPChunk("ZZZZ", nil),
			probeWebPChunk("VP8L", probeVP8LHeader(8, 8, false)),
		)
		out, report, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
		if err != nil {
			t.Fatalf("ScrubMetadata: %v", err)
		}
		if report.RemovedBlocks != 0 || !bytes.Equal(out, source) {
			t.Fatalf("report=%+v", report)
		}
	})
}

func TestScrubMetadataUnsupportedFormats(t *testing.T) {
	cases := []struct {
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
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(tc.data, vips.ScrubOptions{})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if out != nil || report != nil {
				t.Fatalf("expected nil output/report on error, got out=%v report=%v", out, report)
			}
		})
	}
}

func TestScrubMetadataMalformedInputs(t *testing.T) {
	validJPEG := scrubJPEGMetadataFixture()
	validWebP := scrubWebPMetadataFixture()
	realJPEG := probeRealJPEG(t, 20, 12)
	realPNG := scrubBuildRealPNG(t, 20, 12)
	realWebP := scrubBuildRealWebP(t, 20, 12)

	sos := bytes.Index(validJPEG, []byte{0xFF, 0xDA})
	if sos < 0 {
		t.Fatal("JPEG fixture has no SOS")
	}
	// Build a PNG with no IDAT but a valid IHDR/IEND.
	pngNoIDAT := append([]byte(nil), probePNGSignature...)
	pngNoIDAT = append(pngNoIDAT, probePNGIHDR(8, 8)...)
	pngNoIDAT = append(pngNoIDAT, probePNGChunk("IEND", nil)...)
	// Build a PNG whose first chunk is not IHDR.
	pngNoIHDR := append([]byte(nil), probePNGSignature...)
	pngNoIHDR = append(pngNoIHDR, probePNGChunk("tEXt", probePNGTextPayload("Comment", "hi"))...)
	pngNoIHDR = append(pngNoIHDR, probePNGChunk("IEND", nil)...)
	// Many chunks to exercise the probe segment bound.
	manyPNG := append([]byte(nil), probePNGSignature...)
	manyPNG = append(manyPNG, probePNGIHDR(8, 8)...)
	for index := 0; index < 5000; index++ {
		manyPNG = append(manyPNG, probePNGChunk("tEXt", probePNGTextPayload("k", "v"))...)
	}
	manyPNG = append(manyPNG, probePNGChunk("IDAT", probeZlib(make([]byte, 4)))...)
	manyPNG = append(manyPNG, probePNGChunk("IEND", nil)...)
	// A WebP with an odd-sized chunk missing its pad byte.
	oddWebPBody := append([]byte("VP8L"), 5, 0, 0, 0, 0x2F, 1, 2, 3, 4)
	oddWebP := append([]byte("RIFF"), 0, 0, 0, 0)
	oddWebP = append(oddWebP, []byte("WEBP")...)
	oddWebP = append(oddWebP, oddWebPBody...)
	binary.LittleEndian.PutUint32(oddWebP[4:8], uint32(len(oddWebP)-8))

	cases := []struct {
		name string
		data []byte
	}{
		{"jpeg-soi-only", []byte{0xFF, 0xD8, 0xFF}},
		{"jpeg-no-sof", []byte{0xFF, 0xD8, 0xFF, 0xD9}},
		{"jpeg-truncated-app1", []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x20, 0x01, 0x02}},
		{"jpeg-truncated-scan", realJPEG[:len(realJPEG)-2]},
		{"jpeg-truncated-sos-header", validJPEG[:sos+3]},
		{"jpeg-malformed-segment-length", []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x01, 0x00}},
		{"jpeg-no-sos", func() []byte {
			out := []byte{0xFF, 0xD8}
			out = append(out, probeJPEGSegment(0xC0, []byte{8, 0, 8, 0, 8, 1, 1, 0x11, 0})...)
			out = append(out, 0xFF, 0xD9)
			return out
		}()},
		{"jpeg-bad-marker-before-sos", []byte{0xFF, 0xD8, 0xFF, 0x00, 0xFF, 0xD9}},
		{"png-partial-signature", []byte{0x89, 'P', 'N', 'G'}},
		{"png-no-ihdr", pngNoIHDR},
		{"png-truncated-ihdr", append(append([]byte(nil), probePNGSignature...), []byte{0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 1}...)},
		{"png-zero-dimensions", func() []byte {
			out := append([]byte(nil), probePNGSignature...)
			out = append(out, probePNGIHDR(0, 10)...)
			out = append(out, probePNGChunk("IDAT", probeZlib(make([]byte, 4)))...)
			out = append(out, probePNGChunk("IEND", nil)...)
			return out
		}()},
		{"png-no-idat", pngNoIDAT},
		{"png-truncated-chunk", realPNG[:len(realPNG)-6]},
		{"png-missing-iend", realPNG[:len(realPNG)-12]},
		{"png-trailing-after-iend", append(append([]byte(nil), realPNG...), 1, 2, 3)},
		{"png-duplicate-ihdr", func() []byte {
			out := append([]byte(nil), probePNGSignature...)
			out = append(out, probePNGIHDR(8, 8)...)
			out = append(out, probePNGIHDR(8, 8)...)
			out = append(out, probePNGChunk("IDAT", probeZlib(make([]byte, 4)))...)
			out = append(out, probePNGChunk("IEND", nil)...)
			return out
		}()},
		{"png-nonzero-iend", func() []byte {
			out := append([]byte(nil), probePNGSignature...)
			out = append(out, probePNGIHDR(8, 8)...)
			out = append(out, probePNGChunk("IDAT", probeZlib(make([]byte, 4)))...)
			out = append(out, probePNGChunk("IEND", []byte{1})...)
			return out
		}()},
		{"png-too-many-chunks", manyPNG},
		{"png-huge-declared-chunk", append(append([]byte(nil), probePNGSignature...), 0xFF, 0xFF, 0xFF, 0xFF, 't', 'E', 'X', 't', 1, 2, 3, 4)},
		{"webp-truncated-header", []byte("RIFF\x04\x00\x00\x00WEB")},
		{"webp-riff-size-mismatch", func() []byte {
			data := append([]byte(nil), validWebP...)
			binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)))
			return data
		}()},
		{"webp-truncated-chunk", validWebP[:len(validWebP)-5]},
		{"webp-truncated-chunk-payload", func() []byte {
			source := probeWebPRIFF(
				probeWebPChunk("VP8X", probeVP8X(0x08, 10, 10)),
				probeWebPTruncatedChunk("VP8 ", 100000, probeVP8LossyHeader(10, 10)),
			)
			return source
		}()},
		{"webp-bad-vp8x-length", probeWebPRIFF(
			probeWebPChunk("VP8X", []byte{0, 0, 0, 0}),
			probeWebPChunk("VP8L", probeVP8LHeader(10, 10, false)),
		)},
		{"webp-no-image-chunk", probeWebPRIFF(
			probeWebPChunk("VP8X", probeVP8X(0x2C, 10, 10)),
			probeWebPChunk("EXIF", []byte("Exif\x00\x00")),
		)},
		{"webp-odd-chunk-missing-padding", oddWebP},
		{"webp-empty-header-only", []byte("RIFF\x04\x00\x00\x00WEBP")},
		{"webp-truncated-real", realWebP[:len(realWebP)-3]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, report, err := vips.ScrubMetadata(tc.data, vips.ScrubOptions{})
			if err == nil {
				t.Fatalf("ScrubMetadata succeeded with out=%d bytes report=%+v", len(out), report)
			}
			if out != nil || report != nil {
				t.Fatalf("output/report not nil on error: out=%v report=%v", out, report)
			}
		})
	}
}

func TestScrubMetadataFile(t *testing.T) {
	dir := t.TempDir()
	source := scrubPNGMetadataFixture()
	path := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(path, source, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	out, report, err := vips.ScrubMetadataFile(path, vips.ScrubOptions{})
	if err != nil {
		t.Fatalf("ScrubMetadataFile: %v", err)
	}
	if report.Format != vips.FormatPNG || report.RemovedBlocks == 0 {
		t.Fatalf("report = %+v", report)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(after, source) {
		t.Fatal("ScrubMetadataFile modified the source file on disk")
	}
	direct, _, err := vips.ScrubMetadata(source, vips.ScrubOptions{})
	if err != nil {
		t.Fatalf("ScrubMetadata: %v", err)
	}
	if !bytes.Equal(out, direct) {
		t.Fatal("ScrubMetadataFile output differs from ScrubMetadata")
	}
	if _, _, err := vips.ScrubMetadataFile("", vips.ScrubOptions{}); !errors.Is(err, vips.ErrInvalidOption) {
		t.Fatalf("empty path error = %v", err)
	}
	if _, _, err := vips.ScrubMetadataFile(filepath.Join(dir, "missing.png"), vips.ScrubOptions{}); err == nil {
		t.Fatal("expected error for missing file")
	}
	emptyPath := filepath.Join(dir, "empty.png")
	if err := os.WriteFile(emptyPath, nil, 0o644); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	if _, _, err := vips.ScrubMetadataFile(emptyPath, vips.ScrubOptions{}); !errors.Is(err, vips.ErrEmptyInput) {
		t.Fatalf("empty file error = %v", err)
	}
}

func TestScrubMetadataFileJPEGAndWebP(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		data []byte
		ext  string
	}{
		{"jpeg", scrubJPEGMetadataFixture(), ".jpg"},
		{"webp", scrubWebPMetadataFixture(), ".webp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, "sample"+tc.ext)
			if err := os.WriteFile(path, tc.data, 0o644); err != nil {
				t.Fatalf("write file: %v", err)
			}
			out, report, err := vips.ScrubMetadataFile(path, vips.ScrubOptions{})
			if err != nil {
				t.Fatalf("ScrubMetadataFile: %v", err)
			}
			if report.Format == vips.FormatUnknown || len(out) == 0 {
				t.Fatalf("unexpected result report=%+v out=%d", report, len(out))
			}
			if _, err := vips.ProbeMetadata(out); err != nil {
				t.Fatalf("ProbeMetadata(scrubbed): %v", err)
			}
		})
	}
}
