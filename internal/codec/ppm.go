package codec

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

type ppmScanner struct {
	data   []byte
	offset int
}

func (s *ppmScanner) skipSpace() {
	for s.offset < len(s.data) {
		c := s.data[s.offset]
		if c == '#' {
			for s.offset < len(s.data) && s.data[s.offset] != '\n' {
				s.offset++
			}
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			s.offset++
			continue
		}
		break
	}
}

func (s *ppmScanner) token() (string, bool) {
	s.skipSpace()
	if s.offset >= len(s.data) {
		return "", false
	}
	start := s.offset
	for s.offset < len(s.data) {
		c := s.data[s.offset]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '#' {
			break
		}
		s.offset++
	}
	return string(s.data[start:s.offset]), true
}

func (s *ppmScanner) number() (int, bool) {
	token, ok := s.token()
	if !ok {
		return 0, false
	}
	value, err := strconv.Atoi(token)
	if err != nil {
		return 0, false
	}
	return value, true
}

func (s *ppmScanner) binaryStart() int {
	// token() leaves the scanner at the single separator that follows the
	// last header token. Consume exactly that separator so a raster whose
	// first byte is whitespace is not truncated.
	if s.offset < len(s.data) {
		if s.data[s.offset] == '\r' && s.offset+1 < len(s.data) && s.data[s.offset+1] == '\n' {
			s.offset += 2
		} else if s.data[s.offset] == ' ' || s.data[s.offset] == '\t' || s.data[s.offset] == '\r' || s.data[s.offset] == '\n' {
			s.offset++
		}
	}
	for s.offset < len(s.data) && s.data[s.offset] == '#' {
		for s.offset < len(s.data) && s.data[s.offset] != '\n' {
			s.offset++
		}
		if s.offset < len(s.data) && s.data[s.offset] == '\n' {
			s.offset++
		}
	}
	return s.offset
}

func decodePPM(data []byte, cfg LoadOptions) (*Decoded, error) {
	if len(data) < 2 || data[0] != 'P' {
		return nil, core.NewError("decode ppm", "invalid PPM header", nil)
	}
	kind := data[1]
	scanner := &ppmScanner{data: data}
	if _, ok := scanner.token(); !ok {
		return nil, core.NewError("decode ppm", "missing magic", nil)
	}
	if kind == '7' {
		return decodePAM(scanner)
	}
	width, ok := scanner.number()
	if !ok || width <= 0 {
		return nil, core.NewError("decode ppm", "invalid width", nil)
	}
	height, ok := scanner.number()
	if !ok || height <= 0 {
		return nil, core.NewError("decode ppm", "invalid height", nil)
	}
	maxValue := 1
	if kind != '1' && kind != '4' {
		maxValue, ok = scanner.number()
		if !ok || maxValue <= 0 || maxValue > 65535 {
			return nil, core.NewError("decode ppm", "invalid max value", nil)
		}
	}
	out := raster.New(width, height, 3)
	switch kind {
	case '1', '2', '3':
		bands := 1
		if kind == '3' {
			bands = 3
		}
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				values := make([]int, bands)
				for b := 0; b < bands; b++ {
					value, ok := scanner.number()
					if !ok {
						return nil, core.NewError("decode ppm", "truncated ASCII pixels", nil)
					}
					values[b] = value
				}
				target := out.At(x, y)
				if kind == '1' {
					gray := uint8(255)
					if values[0] != 0 {
						gray = 0
					}
					target[0], target[1], target[2] = gray, gray, gray
				} else if bands == 1 {
					gray := scaleSample(values[0], maxValue)
					target[0], target[1], target[2] = gray, gray, gray
				} else {
					target[0] = scaleSample(values[0], maxValue)
					target[1] = scaleSample(values[1], maxValue)
					target[2] = scaleSample(values[2], maxValue)
				}
			}
		}
	case '4', '5', '6':
		start := scanner.binaryStart()
		payload := data[start:]
		if kind == '4' {
			rowBytes := (width + 7) / 8
			if len(payload) < rowBytes*height {
				return nil, core.NewError("decode ppm", "truncated PBM pixels", nil)
			}
			for y := 0; y < height; y++ {
				for x := 0; x < width; x++ {
					bit := (payload[y*rowBytes+x/8] >> uint(7-x%8)) & 1
					gray := uint8(255)
					if bit != 0 {
						gray = 0
					}
					target := out.At(x, y)
					target[0], target[1], target[2] = gray, gray, gray
				}
			}
		} else {
			bands := 1
			if kind == '6' {
				bands = 3
			}
			bytesPerSample := 1
			if maxValue > 255 {
				bytesPerSample = 2
			}
			needed := width * height * bands * bytesPerSample
			if len(payload) < needed {
				return nil, core.NewError("decode ppm", "truncated binary pixels", nil)
			}
			offset := 0
			readSample := func() int {
				if bytesPerSample == 1 {
					value := int(payload[offset])
					offset++
					return value
				}
				value := int(payload[offset])<<8 | int(payload[offset+1])
				offset += 2
				return value
			}
			for y := 0; y < height; y++ {
				for x := 0; x < width; x++ {
					target := out.At(x, y)
					if bands == 1 {
						gray := scaleSample(readSample(), maxValue)
						target[0], target[1], target[2] = gray, gray, gray
					} else {
						target[0] = scaleSample(readSample(), maxValue)
						target[1] = scaleSample(readSample(), maxValue)
						target[2] = scaleSample(readSample(), maxValue)
					}
				}
			}
		}
	default:
		return nil, core.NewError("decode ppm", "unsupported PPM variant", core.ErrUnsupportedLoad)
	}
	meta := makeMetadata(core.FormatPPM, "ppmload", out)
	return &Decoded{Image: out, Metadata: meta, Fields: defaultFieldMap(), Loader: "ppmload"}, nil
}

func decodePAM(scanner *ppmScanner) (*Decoded, error) {
	width, height, depth, maxValue := 0, 0, 0, 255
	var tupleType string
	for {
		token, ok := scanner.token()
		if !ok {
			return nil, core.NewError("decode pam", "truncated header", nil)
		}
		if token == "ENDHDR" {
			break
		}
		value, ok := scanner.token()
		if !ok {
			return nil, core.NewError("decode pam", "truncated header value", nil)
		}
		switch strings.ToUpper(token) {
		case "WIDTH":
			width, _ = strconv.Atoi(value)
		case "HEIGHT":
			height, _ = strconv.Atoi(value)
		case "DEPTH":
			depth, _ = strconv.Atoi(value)
		case "MAXVAL":
			maxValue, _ = strconv.Atoi(value)
		case "TUPLTYPE":
			tupleType = strings.ToUpper(value)
		}
	}
	if width <= 0 || height <= 0 || depth < 1 || depth > 4 || maxValue <= 0 {
		return nil, core.NewError("decode pam", "invalid PAM header", nil)
	}
	bands := depth
	if bands == 3 && tupleType == "BLACKANDWHITE" {
		bands = 1
	}
	start := scanner.binaryStart()
	payload := scanner.data[start:]
	bytesPerSample := 1
	if maxValue > 255 {
		bytesPerSample = 2
	}
	if len(payload) < width*height*depth*bytesPerSample {
		return nil, core.NewError("decode pam", "truncated pixels", nil)
	}
	out := raster.New(width, height, bands)
	offset := 0
	readSample := func() int {
		if bytesPerSample == 1 {
			value := int(payload[offset])
			offset++
			return value
		}
		value := int(payload[offset])<<8 | int(payload[offset+1])
		offset += 2
		return value
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			samples := make([]int, depth)
			for i := range samples {
				samples[i] = readSample()
			}
			target := out.At(x, y)
			switch bands {
			case 1:
				target[0] = scaleSample(samples[0], maxValue)
			case 2:
				target[0] = scaleSample(samples[0], maxValue)
				target[1] = scaleSample(samples[1], maxValue)
			case 3:
				target[0] = scaleSample(samples[0], maxValue)
				target[1] = scaleSample(samples[1], maxValue)
				target[2] = scaleSample(samples[2], maxValue)
			case 4:
				target[0] = scaleSample(samples[0], maxValue)
				target[1] = scaleSample(samples[1], maxValue)
				target[2] = scaleSample(samples[2], maxValue)
				target[3] = scaleSample(samples[3], maxValue)
			}
		}
	}
	meta := makeMetadata(core.FormatPPM, "ppmload", out)
	return &Decoded{Image: out, Metadata: meta, Fields: defaultFieldMap(), Loader: "ppmload"}, nil
}

func scaleSample(value, maxValue int) uint8 {
	if maxValue <= 0 {
		return 0
	}
	if value < 0 {
		value = 0
	}
	if value > maxValue {
		value = maxValue
	}
	return uint8((value*255 + maxValue/2) / maxValue)
}

func encodePPM(img *raster.Image, options core.Options) ([]byte, error) {
	if img == nil {
		return nil, core.NewError("encode ppm", "", core.ErrClosed)
	}
	if img.IsGray() && !img.HasAlpha() {
		var buffer bytes.Buffer
		fmt.Fprintf(&buffer, "P5\n%d %d\n255\n", img.Width, img.Height)
		for y := 0; y < img.Height; y++ {
			for x := 0; x < img.Width; x++ {
				buffer.WriteByte(img.At(x, y)[0])
			}
		}
		return buffer.Bytes(), nil
	}
	if !img.HasAlpha() {
		var buffer bytes.Buffer
		fmt.Fprintf(&buffer, "P6\n%d %d\n255\n", img.Width, img.Height)
		row := make([]byte, img.Width*3)
		for y := 0; y < img.Height; y++ {
			for x := 0; x < img.Width; x++ {
				pixel := img.At(x, y)
				row[x*3] = pixel[0]
				row[x*3+1] = pixel[1]
				row[x*3+2] = pixel[2]
			}
			buffer.Write(row)
		}
		return buffer.Bytes(), nil
	}
	rgba := img.ToRGBA()
	var buffer bytes.Buffer
	fmt.Fprintf(&buffer, "P7\nWIDTH %d\nHEIGHT %d\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n", rgba.Width, rgba.Height)
	buffer.Write(rgba.Pix)
	return buffer.Bytes(), nil
}
