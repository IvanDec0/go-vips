package codec

import "errors"

var errVP8L = errors.New("vp8l: invalid bitstream")

type vp8lBitReader struct {
	data  []byte
	pos   int
	bits  uint64
	nbits uint
}

func (r *vp8lBitReader) read(n uint) (uint32, error) {
	if n == 0 {
		return 0, nil
	}
	if n > 32 {
		return 0, errVP8L
	}
	for r.nbits < n {
		if r.pos >= len(r.data) {
			return 0, errVP8L
		}
		r.bits |= uint64(r.data[r.pos]) << r.nbits
		r.pos++
		r.nbits += 8
	}
	value := uint32(r.bits & ((uint64(1) << n) - 1))
	r.bits >>= n
	r.nbits -= n
	return value, nil
}

type vp8lHuffNode struct {
	left, right int
	symbol      int
	leaf        bool
}

type vp8lHuffTree struct {
	nodes     []vp8lHuffNode
	single    int
	hasSingle bool
}

func buildVP8LHuffman(lengths []uint8) (*vp8lHuffTree, error) {
	var maxLen int
	nonZero := 0
	single := -1
	for symbol, length := range lengths {
		if length > 15 {
			return nil, errVP8L
		}
		if length != 0 {
			nonZero++
			single = symbol
			if int(length) > maxLen {
				maxLen = int(length)
			}
		}
	}
	if nonZero == 0 {
		return nil, errVP8L
	}
	if nonZero == 1 {
		return &vp8lHuffTree{single: single, hasSingle: true}, nil
	}
	var histogram [16]int
	for _, length := range lengths {
		if length != 0 {
			histogram[length]++
		}
	}
	var nextCode [16]int
	code := 0
	for length := 1; length <= maxLen; length++ {
		code = (code + histogram[length-1]) << 1
		nextCode[length] = code
	}
	tree := &vp8lHuffTree{nodes: []vp8lHuffNode{{left: -1, right: -1}}}
	for symbol, length := range lengths {
		if length == 0 {
			continue
		}
		code := nextCode[length]
		nextCode[length]++
		node := 0
		for bitPos := int(length) - 1; bitPos >= 0; bitPos-- {
			bit := (code >> uint(bitPos)) & 1
			if tree.nodes[node].leaf {
				return nil, errVP8L
			}
			child := tree.nodes[node].left
			if bit != 0 {
				child = tree.nodes[node].right
			}
			if child == -1 {
				tree.nodes = append(tree.nodes, vp8lHuffNode{left: -1, right: -1})
				child = len(tree.nodes) - 1
				if bit == 0 {
					tree.nodes[node].left = child
				} else {
					tree.nodes[node].right = child
				}
			}
			node = child
		}
		if tree.nodes[node].leaf {
			return nil, errVP8L
		}
		tree.nodes[node].leaf = true
		tree.nodes[node].symbol = symbol
	}
	return tree, nil
}

func (t *vp8lHuffTree) next(r *vp8lBitReader) (int, error) {
	if t == nil {
		return 0, errVP8L
	}
	if t.hasSingle {
		return t.single, nil
	}
	node := 0
	for {
		if node < 0 || node >= len(t.nodes) {
			return 0, errVP8L
		}
		if t.nodes[node].leaf {
			return t.nodes[node].symbol, nil
		}
		bit, err := r.read(1)
		if err != nil {
			return 0, err
		}
		if bit == 0 {
			node = t.nodes[node].left
		} else {
			node = t.nodes[node].right
		}
	}
}

var vp8lCodeLengthOrder = [19]uint8{17, 18, 0, 1, 2, 3, 4, 5, 16, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}

func decodeVP8LCodeLengths(r *vp8lBitReader, codeTree *vp8lHuffTree, alphabetSize int) ([]uint8, error) {
	lengths := make([]uint8, alphabetSize)
	maxSymbol := alphabetSize
	useLimit, err := r.read(1)
	if err != nil {
		return nil, err
	}
	if useLimit != 0 {
		bits, err := r.read(3)
		if err != nil {
			return nil, err
		}
		lengthBits := uint(2 + 2*bits)
		value, err := r.read(lengthBits)
		if err != nil {
			return nil, err
		}
		maxSymbol = int(value) + 2
		if maxSymbol > alphabetSize {
			return nil, errVP8L
		}
	}
	previous := uint8(8)
	symbol := 0
	remaining := maxSymbol
	for symbol < alphabetSize && remaining > 0 {
		remaining--
		codeLength, err := codeTree.next(r)
		if err != nil {
			return nil, err
		}
		if codeLength < 16 {
			lengths[symbol] = uint8(codeLength)
			if codeLength != 0 {
				previous = uint8(codeLength)
			}
			symbol++
			continue
		}
		var repeat int
		switch codeLength {
		case 16:
			extra, err := r.read(2)
			if err != nil {
				return nil, err
			}
			repeat = 3 + int(extra)
		case 17:
			extra, err := r.read(3)
			if err != nil {
				return nil, err
			}
			repeat = 3 + int(extra)
		case 18:
			extra, err := r.read(7)
			if err != nil {
				return nil, err
			}
			repeat = 11 + int(extra)
		default:
			return nil, errVP8L
		}
		if symbol+repeat > alphabetSize {
			return nil, errVP8L
		}
		value := uint8(0)
		if codeLength == 16 {
			value = previous
		}
		for i := 0; i < repeat; i++ {
			lengths[symbol] = value
			symbol++
		}
	}
	return lengths, nil
}

func readVP8LPrefixCode(r *vp8lBitReader, alphabetSize int) (*vp8lHuffTree, error) {
	simple, err := r.read(1)
	if err != nil {
		return nil, err
	}
	if simple != 0 {
		numSymbols := 1
		flag, err := r.read(1)
		if err != nil {
			return nil, err
		}
		numSymbols += int(flag)
		first8, err := r.read(1)
		if err != nil {
			return nil, err
		}
		symbol0, err := r.read(uint(1 + 7*first8))
		if err != nil {
			return nil, err
		}
		if int(symbol0) >= alphabetSize {
			return nil, errVP8L
		}
		lengths := make([]uint8, alphabetSize)
		lengths[symbol0] = 1
		if numSymbols == 2 {
			symbol1, err := r.read(8)
			if err != nil {
				return nil, err
			}
			if int(symbol1) >= alphabetSize {
				return nil, errVP8L
			}
			lengths[symbol1] = 1
		}
		return buildVP8LHuffman(lengths)
	}
	numCodeLengthsValue, err := r.read(4)
	if err != nil {
		return nil, err
	}
	numCodeLengths := 4 + int(numCodeLengthsValue)
	codeLengths := make([]uint8, 19)
	for i := 0; i < numCodeLengths; i++ {
		value, err := r.read(3)
		if err != nil {
			return nil, err
		}
		codeLengths[vp8lCodeLengthOrder[i]] = uint8(value)
	}
	codeTree, err := buildVP8LHuffman(codeLengths)
	if err != nil {
		return nil, err
	}
	lengths, err := decodeVP8LCodeLengths(r, codeTree, alphabetSize)
	if err != nil {
		return nil, err
	}
	return buildVP8LHuffman(lengths)
}

var vp8lDistanceMap = [120][2]int{
	{0, 1}, {1, 0}, {1, 1}, {-1, 1}, {0, 2}, {2, 0},
	{1, 2}, {-1, 2}, {2, 1}, {-2, 1}, {2, 2}, {-2, 2},
	{0, 3}, {3, 0}, {1, 3}, {-1, 3}, {3, 1}, {-3, 1},
	{2, 3}, {-2, 3}, {3, 2}, {-3, 2}, {0, 4}, {4, 0},
	{1, 4}, {-1, 4}, {4, 1}, {-4, 1}, {3, 3}, {-3, 3},
	{2, 4}, {-2, 4}, {4, 2}, {-4, 2}, {0, 5}, {3, 4},
	{-3, 4}, {4, 3}, {-4, 3}, {5, 0}, {1, 5}, {-1, 5},
	{5, 1}, {-5, 1}, {2, 5}, {-2, 5}, {5, 2}, {-5, 2},
	{4, 4}, {-4, 4}, {3, 5}, {-3, 5}, {5, 3}, {-5, 3},
	{0, 6}, {6, 0}, {1, 6}, {-1, 6}, {6, 1}, {-6, 1},
	{2, 6}, {-2, 6}, {6, 2}, {-6, 2}, {4, 5}, {-4, 5},
	{5, 4}, {-5, 4}, {3, 6}, {-3, 6}, {6, 3}, {-6, 3},
	{0, 7}, {7, 0}, {1, 7}, {-1, 7}, {5, 5}, {-5, 5},
	{7, 1}, {-7, 1}, {4, 6}, {-4, 6}, {6, 4}, {-6, 4},
	{2, 7}, {-2, 7}, {7, 2}, {-7, 2}, {3, 7}, {-3, 7},
	{7, 3}, {-7, 3}, {5, 6}, {-5, 6}, {6, 5}, {-6, 5},
	{8, 0}, {4, 7}, {-4, 7}, {7, 4}, {-7, 4}, {8, 1},
	{8, 2}, {6, 6}, {-6, 6}, {8, 3}, {5, 7}, {-5, 7},
	{7, 5}, {-7, 5}, {8, 4}, {6, 7}, {-6, 7}, {7, 6},
	{-7, 6}, {8, 5}, {7, 7}, {-7, 7}, {8, 6}, {8, 7},
}

func vp8lDistance(width int, code uint32) (int, error) {
	if code == 0 {
		return 0, errVP8L
	}
	if code > 120 {
		return int(code) - 120, nil
	}
	pair := vp8lDistanceMap[code-1]
	distance := pair[0] + pair[1]*width
	if distance < 1 {
		distance = 1
	}
	return distance, nil
}

func vp8lPrefixValue(r *vp8lBitReader, code int) (int, error) {
	if code < 0 {
		return 0, errVP8L
	}
	if code < 4 {
		return code + 1, nil
	}
	extraBits := uint((code - 2) >> 1)
	offset := (2 + (code & 1)) << extraBits
	extra, err := r.read(extraBits)
	if err != nil {
		return 0, err
	}
	return offset + int(extra) + 1, nil
}

type vp8lPrefixGroup struct {
	green    *vp8lHuffTree
	red      *vp8lHuffTree
	blue     *vp8lHuffTree
	alpha    *vp8lHuffTree
	distance *vp8lHuffTree
}

func decodeVP8LImageData(r *vp8lBitReader, width, height int, allowMeta bool) ([]uint32, error) {
	if width <= 0 || height <= 0 {
		return nil, errVP8L
	}
	cacheBits := 0
	useCache, err := r.read(1)
	if err != nil {
		return nil, err
	}
	if useCache != 0 {
		value, err := r.read(4)
		if err != nil {
			return nil, err
		}
		cacheBits = int(value)
		if cacheBits < 1 || cacheBits > 11 {
			return nil, errVP8L
		}
	}
	cacheSize := 0
	if cacheBits > 0 {
		cacheSize = 1 << cacheBits
	}
	var metaPixels []uint32
	metaWidth := 0
	metaBits := 0
	groupCount := 1
	if allowMeta {
		useMeta, err := r.read(1)
		if err != nil {
			return nil, err
		}
		if useMeta != 0 {
			value, err := r.read(3)
			if err != nil {
				return nil, err
			}
			metaBits = int(value) + 2
			metaWidth = (width + (1 << metaBits) - 1) >> metaBits
			metaHeight := (height + (1 << metaBits) - 1) >> metaBits
			metaPixels, err = decodeVP8LImageData(r, metaWidth, metaHeight, false)
			if err != nil {
				return nil, err
			}
			maxMeta := 0
			for _, pixel := range metaPixels {
				meta := int((pixel >> 8) & 0xffff)
				if meta > maxMeta {
					maxMeta = meta
				}
			}
			groupCount = maxMeta + 1
			if groupCount <= 0 || groupCount > 65536 {
				return nil, errVP8L
			}
		}
	}
	groups := make([]vp8lPrefixGroup, groupCount)
	for i := range groups {
		green, err := readVP8LPrefixCode(r, 256+24+cacheSize)
		if err != nil {
			return nil, err
		}
		red, err := readVP8LPrefixCode(r, 256)
		if err != nil {
			return nil, err
		}
		blue, err := readVP8LPrefixCode(r, 256)
		if err != nil {
			return nil, err
		}
		alpha, err := readVP8LPrefixCode(r, 256)
		if err != nil {
			return nil, err
		}
		distance, err := readVP8LPrefixCode(r, 40)
		if err != nil {
			return nil, err
		}
		groups[i] = vp8lPrefixGroup{green: green, red: red, blue: blue, alpha: alpha, distance: distance}
	}
	cache := make([]uint32, cacheSize)
	insertCache := func(pixel uint32) {
		if cacheBits == 0 {
			return
		}
		hash := (uint32(0x1e35a7bd) * pixel) >> uint(32-cacheBits)
		cache[hash] = pixel
	}
	pixels := make([]uint32, width*height)
	total := width * height
	for index := 0; index < total; {
		group := &groups[0]
		if metaPixels != nil {
			x := index % width
			y := index / width
			metaIndex := (y>>metaBits)*metaWidth + (x >> metaBits)
			if metaIndex < 0 || metaIndex >= len(metaPixels) {
				return nil, errVP8L
			}
			metaCode := int((metaPixels[metaIndex] >> 8) & 0xffff)
			if metaCode < 0 || metaCode >= len(groups) {
				return nil, errVP8L
			}
			group = &groups[metaCode]
		}
		symbol, err := group.green.next(r)
		if err != nil {
			return nil, err
		}
		switch {
		case symbol < 256:
			red, err := group.red.next(r)
			if err != nil {
				return nil, err
			}
			blue, err := group.blue.next(r)
			if err != nil {
				return nil, err
			}
			alpha, err := group.alpha.next(r)
			if err != nil {
				return nil, err
			}
			pixel := uint32(alpha)<<24 | uint32(red)<<16 | uint32(symbol)<<8 | uint32(blue)
			pixels[index] = pixel
			insertCache(pixel)
			index++
		case symbol < 256+24:
			length, err := vp8lPrefixValue(r, symbol-256)
			if err != nil {
				return nil, err
			}
			distanceCode, err := group.distance.next(r)
			if err != nil {
				return nil, err
			}
			distanceValue, err := vp8lPrefixValue(r, distanceCode)
			if err != nil {
				return nil, err
			}
			distance, err := vp8lDistance(width, uint32(distanceValue))
			if err != nil {
				return nil, err
			}
			if index+length > total || distance > index {
				return nil, errVP8L
			}
			for i := 0; i < length; i++ {
				pixel := pixels[index-distance]
				pixels[index] = pixel
				insertCache(pixel)
				index++
			}
		default:
			cacheIndex := symbol - (256 + 24)
			if cacheIndex < 0 || cacheIndex >= cacheSize {
				return nil, errVP8L
			}
			pixel := cache[cacheIndex]
			pixels[index] = pixel
			insertCache(pixel)
			index++
		}
	}
	return pixels, nil
}

func vp8lCeilDiv(value, divisor int) int {
	return (value + divisor - 1) / divisor
}

type vp8lTransform struct {
	kind        int
	oldWidth    int
	bits        int
	data        []uint32
	palette     []uint32
	paletteSize int
}

func decodeVP8LStream(data []byte) (int, int, []uint32, bool, error) {
	if len(data) < 6 || data[0] != 0x2f {
		return 0, 0, nil, false, errVP8L
	}
	r := &vp8lBitReader{data: data[1:]}
	widthMinusOne, err := r.read(14)
	if err != nil {
		return 0, 0, nil, false, err
	}
	heightMinusOne, err := r.read(14)
	if err != nil {
		return 0, 0, nil, false, err
	}
	width := int(widthMinusOne) + 1
	height := int(heightMinusOne) + 1
	if width > 16384 || height > 16384 {
		return 0, 0, nil, false, errVP8L
	}
	alphaHint, err := r.read(1)
	if err != nil {
		return 0, 0, nil, false, err
	}
	version, err := r.read(3)
	if err != nil || version != 0 {
		return 0, 0, nil, false, errVP8L
	}
	currentWidth := width
	var transforms []vp8lTransform
	for {
		present, err := r.read(1)
		if err != nil {
			return 0, 0, nil, false, err
		}
		if present == 0 {
			break
		}
		transformType, err := r.read(2)
		if err != nil {
			return 0, 0, nil, false, err
		}
		switch transformType {
		case 0, 1:
			bitsValue, err := r.read(3)
			if err != nil {
				return 0, 0, nil, false, err
			}
			bits := int(bitsValue) + 2
			tileWidth := vp8lCeilDiv(currentWidth, 1<<bits)
			tileHeight := vp8lCeilDiv(height, 1<<bits)
			tilePixels, err := decodeVP8LImageData(r, tileWidth, tileHeight, false)
			if err != nil {
				return 0, 0, nil, false, err
			}
			transforms = append(transforms, vp8lTransform{kind: int(transformType), oldWidth: currentWidth, bits: bits, data: tilePixels})
		case 2:
			transforms = append(transforms, vp8lTransform{kind: 2, oldWidth: currentWidth})
		case 3:
			paletteValue, err := r.read(8)
			if err != nil {
				return 0, 0, nil, false, err
			}
			paletteSize := int(paletteValue) + 1
			bits := 0
			switch {
			case paletteSize <= 2:
				bits = 3
			case paletteSize <= 4:
				bits = 2
			case paletteSize <= 16:
				bits = 1
			}
			oldWidth := currentWidth
			currentWidth = vp8lCeilDiv(oldWidth, 1<<bits)
			palettePixels, err := decodeVP8LImageData(r, paletteSize, 1, false)
			if err != nil {
				return 0, 0, nil, false, err
			}
			for i := 1; i < len(palettePixels); i++ {
				previous := palettePixels[i-1]
				current := palettePixels[i]
				palettePixels[i] = addARGBBytes(previous, current)
			}
			transforms = append(transforms, vp8lTransform{kind: 3, oldWidth: oldWidth, bits: bits, palette: palettePixels, paletteSize: paletteSize})
		}
	}
	pixels, err := decodeVP8LImageData(r, currentWidth, height, true)
	if err != nil {
		return 0, 0, nil, false, err
	}
	for i := len(transforms) - 1; i >= 0; i-- {
		t := transforms[i]
		switch t.kind {
		case 0:
			pixels = inverseVP8LPredictor(pixels, t.oldWidth, height, t.bits, t.data)
		case 1:
			pixels = inverseVP8LColor(pixels, t.oldWidth, height, t.bits, t.data)
		case 2:
			for index := range pixels {
				pixels[index] = inverseSubtractGreen(pixels[index])
			}
		case 3:
			pixels = inverseVP8LColorIndex(pixels, t.oldWidth, height, t.bits, t.palette, t.paletteSize)
		}
	}
	return width, height, pixels, alphaHint != 0, nil
}

func argbChannels(pixel uint32) (a, r, g, b uint8) {
	return uint8(pixel >> 24), uint8(pixel >> 16), uint8(pixel >> 8), uint8(pixel)
}

func packARGB(a, r, g, b uint8) uint32 {
	return uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func addARGBBytes(a, b uint32) uint32 {
	aa, ar, ag, ab := argbChannels(a)
	ba, br, bg, bb := argbChannels(b)
	return packARGB(aa+ba, ar+br, ag+bg, ab+bb)
}

func avgChannel(a, b uint8) uint8 {
	return uint8((int(a) + int(b)) / 2)
}

func avgARGB(a, b uint32) uint32 {
	aa, ar, ag, ab := argbChannels(a)
	ba, br, bg, bb := argbChannels(b)
	return packARGB(avgChannel(aa, ba), avgChannel(ar, br), avgChannel(ag, bg), avgChannel(ab, bb))
}

func clampChannel(value int) uint8 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return uint8(value)
}

func addResidual(residual, prediction uint32) uint32 {
	ra, rr, rg, rb := argbChannels(residual)
	pa, pr, pg, pb := argbChannels(prediction)
	return packARGB(ra+pa, rr+pr, rg+pg, rb+pb)
}

func selectPredictor(l, t, tl uint32) uint32 {
	la, lr, lg, lb := argbChannels(l)
	ta, tr, tg, tb := argbChannels(t)
	tla, tlr, tlg, tlb := argbChannels(tl)
	pAlpha := int(la) + int(ta) - int(tla)
	pRed := int(lr) + int(tr) - int(tlr)
	pGreen := int(lg) + int(tg) - int(tlg)
	pBlue := int(lb) + int(tb) - int(tlb)
	pL := absInt(pAlpha-int(la)) + absInt(pRed-int(lr)) + absInt(pGreen-int(lg)) + absInt(pBlue-int(lb))
	pT := absInt(pAlpha-int(ta)) + absInt(pRed-int(tr)) + absInt(pGreen-int(tg)) + absInt(pBlue-int(tb))
	if pL < pT {
		return l
	}
	return t
}

func clampAddSubtractFull(a, b, c uint8) uint8 {
	return clampChannel(int(a) + int(b) - int(c))
}

func clampAddSubtractHalf(a, b uint8) uint8 {
	return clampChannel(int(a) + (int(a)-int(b))/2)
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func inverseVP8LPredictor(pixels []uint32, width, height, bits int, tilePixels []uint32) []uint32 {
	if width <= 0 || height <= 0 || len(pixels) < width*height {
		return pixels
	}
	tileWidth := vp8lCeilDiv(width, 1<<bits)
	modeAt := func(x, y int) int {
		tileIndex := (y>>bits)*tileWidth + (x >> bits)
		if tileIndex < 0 || tileIndex >= len(tilePixels) {
			return 0
		}
		return int((tilePixels[tileIndex] >> 8) & 0x0f)
	}
	topLeft := uint32(0xff000000)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			index := y*width + x
			var prediction uint32
			switch {
			case x == 0 && y == 0:
				prediction = topLeft
			case y == 0:
				prediction = pixels[index-1]
			case x == 0:
				prediction = pixels[index-width]
			default:
				left := pixels[index-1]
				top := pixels[index-width]
				topLeftPixel := pixels[index-width-1]
				topRight := pixels[index-width+1]
				if x == width-1 {
					topRight = pixels[y*width]
				}
				switch modeAt(x, y) {
				case 0:
					prediction = 0xff000000
				case 1:
					prediction = left
				case 2:
					prediction = top
				case 3:
					prediction = topRight
				case 4:
					prediction = topLeftPixel
				case 5:
					prediction = avgARGB(avgARGB(left, topRight), top)
				case 6:
					prediction = avgARGB(left, topLeftPixel)
				case 7:
					prediction = avgARGB(left, top)
				case 8:
					prediction = avgARGB(topLeftPixel, top)
				case 9:
					prediction = avgARGB(top, topRight)
				case 10:
					prediction = avgARGB(avgARGB(left, topLeftPixel), avgARGB(top, topRight))
				case 11:
					prediction = selectPredictor(left, top, topLeftPixel)
				case 12:
					la, lr, lg, lb := argbChannels(left)
					ta, tr, tg, tb := argbChannels(top)
					tla, tlr, tlg, tlb := argbChannels(topLeftPixel)
					prediction = packARGB(
						clampAddSubtractFull(la, ta, tla),
						clampAddSubtractFull(lr, tr, tlr),
						clampAddSubtractFull(lg, tg, tlg),
						clampAddSubtractFull(lb, tb, tlb),
					)
				case 13:
					average := avgARGB(left, top)
					aa, ar, ag, ab := argbChannels(average)
					tla, tlr, tlg, tlb := argbChannels(topLeftPixel)
					prediction = packARGB(
						clampAddSubtractHalf(aa, tla),
						clampAddSubtractHalf(ar, tlr),
						clampAddSubtractHalf(ag, tlg),
						clampAddSubtractHalf(ab, tlb),
					)
				default:
					prediction = 0xff000000
				}
			}
			pixels[index] = addResidual(pixels[index], prediction)
		}
	}
	return pixels
}

func colorDelta(t, c uint8) int {
	return (int(int8(t)) * int(int8(c))) >> 5
}

func inverseVP8LColor(pixels []uint32, width, height, bits int, tilePixels []uint32) []uint32 {
	if width <= 0 || height <= 0 || len(pixels) < width*height {
		return pixels
	}
	tileWidth := vp8lCeilDiv(width, 1<<bits)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			tileIndex := (y>>bits)*tileWidth + (x >> bits)
			if tileIndex < 0 || tileIndex >= len(tilePixels) {
				continue
			}
			tile := tilePixels[tileIndex]
			redToBlue := uint8(tile >> 16)
			greenToBlue := uint8(tile >> 8)
			greenToRed := uint8(tile)
			index := y*width + x
			a, r, g, b := argbChannels(pixels[index])
			newRed := uint8(int(r) + colorDelta(greenToRed, g))
			newBlue := uint8(int(b) + colorDelta(greenToBlue, g) + colorDelta(redToBlue, newRed))
			pixels[index] = packARGB(a, newRed, g, newBlue)
		}
	}
	return pixels
}

func inverseSubtractGreen(pixel uint32) uint32 {
	a, r, g, b := argbChannels(pixel)
	return packARGB(a, r+g, g, b+g)
}

func inverseVP8LColorIndex(pixels []uint32, oldWidth, height, bits int, palette []uint32, paletteSize int) []uint32 {
	if oldWidth <= 0 || height <= 0 {
		return pixels
	}
	lookup := func(index uint32) uint32 {
		if int(index) < len(palette) && int(index) < paletteSize {
			return palette[index]
		}
		return 0
	}
	if bits == 0 {
		for index := range pixels {
			_, _, green, _ := argbChannels(pixels[index])
			pixels[index] = lookup(uint32(green))
		}
		return pixels
	}
	currentWidth := vp8lCeilDiv(oldWidth, 1<<bits)
	bitsPerPixel := uint(8 >> bits)
	mask := uint32((1 << bitsPerPixel) - 1)
	subMask := (1 << bits) - 1
	out := make([]uint32, oldWidth*height)
	for y := 0; y < height; y++ {
		for x := 0; x < oldWidth; x++ {
			sourceIndex := y*currentWidth + (x >> bits)
			if sourceIndex < 0 || sourceIndex >= len(pixels) {
				continue
			}
			_, _, green, _ := argbChannels(pixels[sourceIndex])
			sub := x & subMask
			index := (uint32(green) >> (uint(sub) * bitsPerPixel)) & mask
			out[y*oldWidth+x] = lookup(index)
		}
	}
	return out
}

// encodeVP8LStream writes a valid lossless VP8L stream using literal-only
// coding with fixed 8-bit Huffman codes. It favours simplicity and correctness
// over compression ratio.
func encodeVP8LStream(width, height int, pixels []uint32, alphaUsed bool) ([]byte, error) {
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || len(pixels) != width*height {
		return nil, errVP8L
	}
	w := &vp8lBitWriter{}
	w.write(uint32(width-1), 14)
	w.write(uint32(height-1), 14)
	if alphaUsed {
		w.write(1, 1)
	} else {
		w.write(0, 1)
	}
	w.write(0, 3) // version
	w.write(0, 1) // no transforms
	w.write(0, 1) // no color cache
	w.write(0, 1) // no meta prefix
	writeVP8LFixedTree(w, 256+24, 256)
	writeVP8LFixedTree(w, 256, 256)
	writeVP8LFixedTree(w, 256, 256)
	writeVP8LFixedTree(w, 256, 256)
	writeVP8LSimpleSingle(w, 0)
	for _, pixel := range pixels {
		_, red, green, blue := argbChannels(pixel)
		alpha := uint8(pixel >> 24)
		w.write(uint32(reverseBits8(green)), 8)
		w.write(uint32(reverseBits8(red)), 8)
		w.write(uint32(reverseBits8(blue)), 8)
		w.write(uint32(reverseBits8(alpha)), 8)
	}
	body := w.flush()
	out := make([]byte, 0, len(body)+1)
	out = append(out, 0x2f)
	out = append(out, body...)
	return out, nil
}

type vp8lBitWriter struct {
	data  []byte
	bits  uint64
	nbits uint
}

func (w *vp8lBitWriter) write(value uint32, n uint) {
	if n == 0 {
		return
	}
	w.bits |= uint64(value&((uint32(1)<<n)-1)) << w.nbits
	w.nbits += n
	for w.nbits >= 8 {
		w.data = append(w.data, byte(w.bits))
		w.bits >>= 8
		w.nbits -= 8
	}
}

func (w *vp8lBitWriter) flush() []byte {
	if w.nbits > 0 {
		w.data = append(w.data, byte(w.bits))
		w.bits = 0
		w.nbits = 0
	}
	return w.data
}

var vp8lReverseByte = func() [256]uint8 {
	var table [256]uint8
	for i := 0; i < 256; i++ {
		value := i
		reversed := 0
		for bit := 0; bit < 8; bit++ {
			reversed = (reversed << 1) | (value & 1)
			value >>= 1
		}
		table[i] = uint8(reversed)
	}
	return table
}()

func reverseBits8(value uint8) uint8 { return vp8lReverseByte[value] }

func reverseBits(value uint32, n uint) uint32 {
	var out uint32
	for i := uint(0); i < n; i++ {
		out = (out << 1) | (value & 1)
		value >>= 1
	}
	return out
}

func writeVP8LNormalLengths(w *vp8lBitWriter, alphabetSize int, codeLengths []uint8) {
	w.write(0, 1)  // normal code length code
	w.write(15, 4) // num_code_lengths = 19
	for _, symbol := range vp8lCodeLengthOrder {
		if symbol <= 15 {
			w.write(4, 3)
		} else {
			w.write(0, 3)
		}
	}
	w.write(0, 1) // max_symbol = alphabet size
	for i := 0; i < alphabetSize; i++ {
		value := uint32(0)
		if i < len(codeLengths) {
			value = uint32(codeLengths[i])
		}
		// Code-length tree symbols 0..15 have canonical codes equal to
		// their symbol value with length 4.
		w.write(reverseBits(value, 4), 4)
	}
}

func writeVP8LFixedTree(w *vp8lBitWriter, alphabetSize, usedSymbols int) {
	lengths := make([]uint8, alphabetSize)
	for i := 0; i < usedSymbols && i < alphabetSize; i++ {
		lengths[i] = 8
	}
	writeVP8LNormalLengths(w, alphabetSize, lengths)
}

func writeVP8LSimpleSingle(w *vp8lBitWriter, symbol uint32) {
	w.write(1, 1) // simple code
	w.write(0, 1) // one symbol
	if symbol <= 1 {
		w.write(0, 1) // first symbol uses 1 bit
		w.write(symbol, 1)
	} else {
		w.write(1, 1) // first symbol uses 8 bits
		w.write(symbol, 8)
	}
}
