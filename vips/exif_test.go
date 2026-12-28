package vips

import (
	"encoding/binary"
	"testing"
)

func testExifPayloadWithGPS(t *testing.T) []byte {
	t.Helper()
	order := binary.LittleEndian
	// Layout: header (8), IFD0 (2 + 8*12 + 4 = 102), GPS IFD
	// (2 + 6*12 + 4 = 78), then out-of-line values.
	ifd0Offset := 8
	ifd0Entries := 8
	gpsOffset := ifd0Offset + 2 + ifd0Entries*12 + 4
	gpsEntries := 6
	valuesOffset := gpsOffset + 2 + gpsEntries*12 + 4

	var extra []byte
	appendExtra := func(data []byte) uint32 {
		offset := uint32(valuesOffset + len(extra))
		extra = append(extra, data...)
		if len(extra)%2 != 0 {
			extra = append(extra, 0)
		}
		return offset
	}
	rationals := func(pairs ...[2]uint32) []byte {
		data := make([]byte, len(pairs)*8)
		for index, pair := range pairs {
			order.PutUint32(data[index*8:], pair[0])
			order.PutUint32(data[index*8+4:], pair[1])
		}
		return data
	}
	latOffset := appendExtra(rationals([2]uint32{37, 1}, [2]uint32{46, 1}, [2]uint32{30, 1}))
	lonOffset := appendExtra(rationals([2]uint32{122, 1}, [2]uint32{25, 1}, [2]uint32{10, 1}))
	altOffset := appendExtra(rationals([2]uint32{1234, 10}))
	makeOffset := appendExtra([]byte("TestCam\x00"))
	descriptionOffset := appendExtra([]byte("Test image\x00"))
	modelOffset := appendExtra([]byte("Model X\x00"))
	softwareOffset := appendExtra([]byte("go-vips-test\x00"))
	artistOffset := appendExtra([]byte("Tester\x00"))
	copyrightOffset := appendExtra([]byte("Copyright Test\x00"))

	total := valuesOffset + len(extra)
	buf := make([]byte, total)
	copy(buf[:2], "II")
	order.PutUint16(buf[2:4], 42)
	order.PutUint32(buf[4:8], uint32(ifd0Offset))
	copy(buf[valuesOffset:], extra)

	writeEntry := func(pos int, tag, kind uint16, count uint32, value uint32) {
		order.PutUint16(buf[pos:pos+2], tag)
		order.PutUint16(buf[pos+2:pos+4], kind)
		order.PutUint32(buf[pos+4:pos+8], count)
		order.PutUint32(buf[pos+8:pos+12], value)
	}
	pos := ifd0Offset
	order.PutUint16(buf[pos:pos+2], uint16(ifd0Entries))
	pos += 2
	writeEntry(pos, 0x010E, 2, 11, descriptionOffset)
	pos += 12
	writeEntry(pos, 0x010F, 2, 8, makeOffset)
	pos += 12
	writeEntry(pos, 0x0110, 2, 8, modelOffset)
	pos += 12
	writeEntry(pos, 0x0112, 3, 1, 6)
	pos += 12
	writeEntry(pos, 0x0131, 2, 13, softwareOffset)
	pos += 12
	writeEntry(pos, 0x013B, 2, 7, artistOffset)
	pos += 12
	writeEntry(pos, 0x8298, 2, 15, copyrightOffset)
	pos += 12
	writeEntry(pos, 0x8825, 4, 1, uint32(gpsOffset))
	pos += 12
	order.PutUint32(buf[pos:pos+4], 0)

	inlineASCII := func(value string) uint32 {
		var raw [4]byte
		copy(raw[:], value)
		return order.Uint32(raw[:])
	}
	gpsPos := gpsOffset
	order.PutUint16(buf[gpsPos:gpsPos+2], uint16(gpsEntries))
	gpsPos += 2
	writeEntry(gpsPos, 0x0001, 2, 2, inlineASCII("N\x00"))
	gpsPos += 12
	writeEntry(gpsPos, 0x0002, 5, 3, latOffset)
	gpsPos += 12
	writeEntry(gpsPos, 0x0003, 2, 2, inlineASCII("W\x00"))
	gpsPos += 12
	writeEntry(gpsPos, 0x0004, 5, 3, lonOffset)
	gpsPos += 12
	writeEntry(gpsPos, 0x0005, 1, 1, 0)
	gpsPos += 12
	writeEntry(gpsPos, 0x0006, 5, 1, altOffset)
	gpsPos += 12
	order.PutUint32(buf[gpsPos:gpsPos+4], 0)
	return buf
}

func TestReadMetadataEXIFGPSFix(t *testing.T) {
	tiff := testExifPayloadWithGPS(t)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	length := len(payload) + 2
	segment := append([]byte{0xFF, 0xE1, byte(length >> 8), byte(length)}, payload...)
	base := encodeTestJPEG(t, 30, 15)
	tagged := make([]byte, 0, len(base)+len(segment))
	tagged = append(tagged, base[:2]...)
	tagged = append(tagged, segment...)
	tagged = append(tagged, base[2:]...)

	meta, err := ReadMetadata(tagged)
	if err != nil {
		t.Fatalf("ReadMetadata: %v", err)
	}
	if meta.Format != FormatJPEG || meta.Size.Width != 30 || meta.Size.Height != 15 {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Orientation != 6 || meta.EXIF.Orientation != 6 {
		t.Fatalf("orientation = %d / %d, want 6", meta.Orientation, meta.EXIF.Orientation)
	}
	if meta.EXIF.GPSLatitudeRef != "N" || meta.EXIF.GPSLatitude != "37/1, 46/1, 30/1" {
		t.Fatalf("GPS latitude = %q %q", meta.EXIF.GPSLatitudeRef, meta.EXIF.GPSLatitude)
	}
	if meta.EXIF.GPSLongitudeRef != "W" || meta.EXIF.GPSLongitude != "122/1, 25/1, 10/1" {
		t.Fatalf("GPS longitude = %q %q", meta.EXIF.GPSLongitudeRef, meta.EXIF.GPSLongitude)
	}
	if meta.EXIF.GPSAltitudeRef != "0" || meta.EXIF.GPSAltitude != "1234/10" {
		t.Fatalf("GPS altitude = %q %q", meta.EXIF.GPSAltitudeRef, meta.EXIF.GPSAltitude)
	}
	if meta.EXIF.Make != "TestCam" || meta.EXIF.Model != "Model X" || meta.EXIF.ImageDescription != "Test image" ||
		meta.EXIF.Artist != "Tester" || meta.EXIF.Copyright != "Copyright Test" {
		t.Fatalf("EXIF descriptive fields = %+v", meta.EXIF)
	}
}
