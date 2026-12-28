package codec

// minimalEXIFTIFF returns a minimal little-endian TIFF block whose IFD0 holds
// a single Orientation (0x0112) SHORT entry. It is the payload used when EXIF
// is scrubbed but orientation must be preserved.
func minimalEXIFTIFF(orientation int) []byte {
	out := make([]byte, 0, 26)
	out = append(out, 'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00)
	out = append(out, 0x01, 0x00)             // one IFD entry
	out = append(out, 0x12, 0x01)             // tag 0x0112
	out = append(out, 0x03, 0x00)             // SHORT
	out = append(out, 0x01, 0x00, 0x00, 0x00) // count 1
	out = append(out, byte(orientation), byte(orientation>>8), 0x00, 0x00)
	out = append(out, 0x00, 0x00, 0x00, 0x00) // next IFD
	return out
}

// stripEXIFOrientation removes Orientation (0x0112) entries from IFD0 in an
// EXIF payload (with or without the "Exif\x00\x00" prefix). The payload length
// is preserved so absolute offsets in other IFDs remain valid; the unused
// directory bytes are zeroed. It reports whether an entry was removed.
func stripEXIFOrientation(payload []byte) ([]byte, bool) {
	prefixLen := 0
	if len(payload) >= len(jpegExifPrefix) && string(payload[:len(jpegExifPrefix)]) == jpegExifPrefix {
		prefixLen = len(jpegExifPrefix)
	}
	tiff := payload[prefixLen:]
	doc, ok := newTIFFDoc(tiff)
	if !ok {
		return nil, false
	}
	ifd0, ok := doc.u32(4)
	if !ok || uint64(ifd0)+2 > uint64(len(tiff)) {
		return nil, false
	}
	start := int(ifd0)
	rawCount := doc.order.Uint16(tiff[start : start+2])
	if int(rawCount) > maxProbeIFDEntries {
		return nil, false
	}
	entriesStart := start + 2
	if entriesStart > len(tiff)-4 {
		return nil, false
	}
	if int(rawCount) > (len(tiff)-entriesStart-4)/12 {
		return nil, false
	}
	tableEnd := entriesStart + int(rawCount)*12 + 4
	nextOffset := append([]byte(nil), tiff[tableEnd-4:tableEnd]...)
	kept := make([]int, 0, int(rawCount))
	removed := false
	for index := 0; index < int(rawCount); index++ {
		entryStart := entriesStart + index*12
		tag := doc.order.Uint16(tiff[entryStart : entryStart+2])
		if tag == 0x0112 {
			removed = true
			continue
		}
		kept = append(kept, index)
	}
	if !removed {
		return nil, false
	}
	out := make([]byte, len(payload))
	copy(out, payload)
	tiffOut := out[prefixLen:]
	doc.order.PutUint16(tiffOut[start:start+2], uint16(len(kept)))
	pos := entriesStart
	for _, index := range kept {
		src := entriesStart + index*12
		copy(tiffOut[pos:pos+12], tiff[src:src+12])
		pos += 12
	}
	copy(tiffOut[pos:pos+4], nextOffset)
	pos += 4
	for index := pos; index < tableEnd; index++ {
		tiffOut[index] = 0
	}
	return out, true
}
