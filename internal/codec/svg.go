package codec

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/IvanDec0/go-vips/internal/core"
	"github.com/IvanDec0/go-vips/internal/raster"
)

type svgNode struct {
	tag      string
	attrs    map[string]string
	children []*svgNode
	parent   *svgNode
	text     string
}

type svgMatrix struct {
	a, b, c, d, e, f float64
}

var svgIdentity = svgMatrix{a: 1, d: 1}

func (m svgMatrix) multiply(other svgMatrix) svgMatrix {
	return svgMatrix{
		a: m.a*other.a + m.c*other.b,
		b: m.b*other.a + m.d*other.b,
		c: m.a*other.c + m.c*other.d,
		d: m.b*other.c + m.d*other.d,
		e: m.a*other.e + m.c*other.f + m.e,
		f: m.b*other.e + m.d*other.f + m.f,
	}
}

func (m svgMatrix) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

func (m svgMatrix) inverse() svgMatrix {
	det := m.a*m.d - m.b*m.c
	if det == 0 {
		return svgIdentity
	}
	inv := 1 / det
	return svgMatrix{
		a: m.d * inv,
		b: -m.b * inv,
		c: -m.c * inv,
		d: m.a * inv,
		e: (m.c*m.f - m.d*m.e) * inv,
		f: (m.b*m.e - m.a*m.f) * inv,
	}
}

func (m svgMatrix) scaleFactor() float64 {
	det := math.Abs(m.a*m.d - m.b*m.c)
	if det <= 0 {
		return 1
	}
	return math.Sqrt(det)
}

type svgGradientStop struct {
	offset float64
	color  [4]float64 // r,g,b,a in 0..1
}

type svgGradient struct {
	linear      bool
	unitsObject bool
	x1, y1      float64
	x2, y2      float64
	cx, cy, r   float64
	fx, fy      float64
	transform   svgMatrix
	spread      string
	stops       []svgGradientStop
}

type svgPaint struct {
	kind     int // 0 none, 1 solid, 2 gradient
	color    [4]float64
	gradient *svgGradient
}

type svgStyle struct {
	fill          svgPaint
	stroke        svgPaint
	fillOpacity   float64
	strokeOpacity float64
	strokeWidth   float64
	opacity       float64
	fillRule      string
	lineCap       string
	lineJoin      string
	fontSize      float64
	display       bool
}

func defaultSVGStyle() svgStyle {
	return svgStyle{
		fill:          svgPaint{kind: 1, color: [4]float64{0, 0, 0, 1}},
		stroke:        svgPaint{kind: 0},
		fillOpacity:   1,
		strokeOpacity: 1,
		strokeWidth:   1,
		opacity:       1,
		fillRule:      "nonzero",
		lineCap:       "butt",
		lineJoin:      "miter",
		fontSize:      16,
		display:       true,
	}
}

type svgRenderer struct {
	root       *svgNode
	ids        map[string]*svgNode
	gradients  map[string]*svgGradient
	width      int
	height     int
	canvas     *raster.Image
	base       svgMatrix
	useDepth   int
	renderCaps int
}

func decodeSVG(data []byte, cfg LoadOptions) (*Decoded, error) {
	root, ids, err := parseSVGDOM(data)
	if err != nil {
		return nil, core.NewError("decode svg", err.Error(), nil)
	}
	width, height, base, err := svgViewport(root)
	if err != nil {
		return nil, core.NewError("decode svg", err.Error(), nil)
	}
	scale := cfg.Scale
	if scale <= 0 {
		scale = 1
	}
	pixelWidth := int(math.Round(width * scale))
	pixelHeight := int(math.Round(height * scale))
	if pixelWidth < 1 {
		pixelWidth = 1
	}
	if pixelHeight < 1 {
		pixelHeight = 1
	}
	if pixelWidth > 16384 || pixelHeight > 16384 {
		return nil, core.NewError("decode svg", "SVG dimensions are too large", core.ErrInvalidOption)
	}
	if scale != 1 {
		base = svgMatrix{a: base.a * scale, b: base.b * scale, c: base.c * scale, d: base.d * scale, e: base.e * scale, f: base.f * scale}
	}
	renderer := &svgRenderer{
		root:      root,
		ids:       ids,
		gradients: map[string]*svgGradient{},
		width:     pixelWidth,
		height:    pixelHeight,
		canvas:    raster.New(pixelWidth, pixelHeight, 4),
		base:      base,
	}
	renderer.collectDefinitions(root)
	renderer.renderNode(root, base, defaultSVGStyle(), 1)
	img := renderer.canvas
	hasAlpha := false
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 255 {
			hasAlpha = true
			break
		}
	}
	if !hasAlpha {
		img = img.ToRGB()
	}
	meta := makeMetadata(core.FormatSVG, "svgload", img)
	meta.Pages = 1
	meta.PageHeight = img.Height
	return &Decoded{Image: img, Metadata: meta, Fields: defaultFieldMap(), Loader: "svgload"}, nil
}

func parseSVGDOM(data []byte) (*svgNode, map[string]*svgNode, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	var root *svgNode
	var stack []*svgNode
	ids := map[string]*svgNode{}
	count := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		switch element := token.(type) {
		case xml.StartElement:
			count++
			if count > 200000 {
				return nil, nil, errors.New("SVG has too many elements")
			}
			node := &svgNode{tag: strings.ToLower(element.Name.Local), attrs: map[string]string{}}
			for _, attr := range element.Attr {
				name := strings.ToLower(attr.Name.Local)
				if attr.Name.Space != "" && attr.Name.Local == "href" {
					name = "href"
				}
				node.attrs[name] = strings.TrimSpace(attr.Value)
			}
			if id := node.attrs["id"]; id != "" {
				ids[id] = node
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				node.parent = parent
				parent.children = append(parent.children, node)
			} else if root == nil {
				root = node
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(element)
			}
		}
	}
	if root == nil || root.tag != "svg" {
		return nil, nil, errors.New("SVG has no <svg> root")
	}
	return root, ids, nil
}

func parseSVGLength(value string, reference float64) float64 {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return 0
	}
	percent := strings.HasSuffix(value, "%")
	if percent {
		value = strings.TrimSuffix(value, "%")
	}
	units := []struct {
		suffix string
		scale  float64
	}{
		{"px", 1}, {"pt", 4.0 / 3.0}, {"pc", 16}, {"in", 96}, {"cm", 96 / 2.54}, {"mm", 96 / 25.4},
	}
	for _, unit := range units {
		if strings.HasSuffix(value, unit.suffix) {
			number, err := strconv.ParseFloat(strings.TrimSuffix(value, unit.suffix), 64)
			if err != nil {
				return 0
			}
			return number * unit.scale
		}
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	if percent {
		return number * reference / 100
	}
	return number
}

func parseSVGNumber(value string, fallback float64) float64 {
	value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "px"))
	if value == "" {
		return fallback
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return number
}

func svgViewport(root *svgNode) (float64, float64, svgMatrix, error) {
	viewBox, hasViewBox := parseViewBox(root.attrs["viewbox"])
	widthValue := root.attrs["width"]
	heightValue := root.attrs["height"]
	var width, height float64
	if hasViewBox {
		width, height = viewBox[2], viewBox[3]
	}
	if widthValue != "" {
		width = parseSVGLength(widthValue, width)
	}
	if heightValue != "" {
		height = parseSVGLength(heightValue, height)
	}
	if width <= 0 && height <= 0 {
		width, height = 300, 150
	}
	if width <= 0 && hasViewBox {
		width = height * viewBox[2] / viewBox[3]
	}
	if height <= 0 && hasViewBox {
		height = width * viewBox[3] / viewBox[2]
	}
	if width <= 0 || height <= 0 {
		return 0, 0, svgIdentity, errors.New("SVG has no positive dimensions")
	}
	base := svgIdentity
	if hasViewBox && viewBox[2] > 0 && viewBox[3] > 0 {
		scaleX := width / viewBox[2]
		scaleY := height / viewBox[3]
		preserve := root.attrs["preserveaspectratio"]
		if preserve == "none" {
			base = svgMatrix{a: scaleX, d: scaleY, e: -viewBox[0] * scaleX, f: -viewBox[1] * scaleY}
		} else {
			scale := math.Min(scaleX, scaleY)
			offsetX := (width - viewBox[2]*scale) / 2
			offsetY := (height - viewBox[3]*scale) / 2
			base = svgMatrix{a: scale, d: scale, e: offsetX - viewBox[0]*scale, f: offsetY - viewBox[1]*scale}
		}
	} else if widthValue != "" || heightValue != "" {
		// No viewBox: user units are CSS pixels; the output viewport is the
		// width/height pair.
		base = svgIdentity
	}
	return width, height, base, nil
}

func parseViewBox(value string) ([4]float64, bool) {
	var out [4]float64
	if strings.TrimSpace(value) == "" {
		return out, false
	}
	parts := splitSVGNumbers(value)
	if len(parts) != 4 {
		return out, false
	}
	for i := range out {
		out[i] = parts[i]
	}
	return out, out[2] > 0 && out[3] > 0
}

func parseSVGTransform(value string) svgMatrix {
	result := svgIdentity
	value = strings.TrimSpace(value)
	for len(value) > 0 {
		open := strings.IndexByte(value, '(')
		if open < 0 {
			break
		}
		name := strings.TrimSpace(value[:open])
		close := strings.IndexByte(value[open:], ')')
		if close < 0 {
			break
		}
		args := splitSVGNumbers(value[open+1 : open+close])
		value = strings.TrimSpace(value[open+close+1:])
		switch name {
		case "matrix":
			if len(args) == 6 {
				result = result.multiply(svgMatrix{a: args[0], b: args[1], c: args[2], d: args[3], e: args[4], f: args[5]})
			}
		case "translate":
			tx := 0.0
			ty := 0.0
			if len(args) > 0 {
				tx = args[0]
			}
			if len(args) > 1 {
				ty = args[1]
			}
			result = result.multiply(svgMatrix{a: 1, d: 1, e: tx, f: ty})
		case "scale":
			sx, sy := 1.0, 1.0
			if len(args) > 0 {
				sx = args[0]
			}
			if len(args) > 1 {
				sy = args[1]
			} else {
				sy = sx
			}
			result = result.multiply(svgMatrix{a: sx, d: sy})
		case "rotate":
			angle := 0.0
			if len(args) > 0 {
				angle = args[0]
			}
			cx, cy := 0.0, 0.0
			if len(args) >= 3 {
				cx, cy = args[1], args[2]
			}
			radians := angle * math.Pi / 180
			cos, sin := math.Cos(radians), math.Sin(radians)
			rotation := svgMatrix{a: cos, b: sin, c: -sin, d: cos}
			if cx != 0 || cy != 0 {
				rotation = svgMatrix{a: 1, d: 1, e: cx, f: cy}.multiply(rotation).multiply(svgMatrix{a: 1, d: 1, e: -cx, f: -cy})
			}
			result = result.multiply(rotation)
		case "skewx":
			if len(args) > 0 {
				result = result.multiply(svgMatrix{a: 1, c: math.Tan(args[0] * math.Pi / 180), d: 1})
			}
		case "skewy":
			if len(args) > 0 {
				result = result.multiply(svgMatrix{a: 1, b: math.Tan(args[0] * math.Pi / 180), d: 1})
			}
		}
	}
	return result
}

func splitSVGNumbers(value string) []float64 {
	var numbers []float64
	i := 0
	for i < len(value) {
		for i < len(value) && (value[i] == ' ' || value[i] == ',' || value[i] == '\t' || value[i] == '\n' || value[i] == '\r') {
			i++
		}
		if i >= len(value) {
			break
		}
		start := i
		if value[i] == '+' || value[i] == '-' {
			i++
		}
		seenDot := false
		seenExp := false
		for i < len(value) {
			c := value[i]
			if c >= '0' && c <= '9' {
				i++
			} else if c == '.' && !seenDot && !seenExp {
				seenDot = true
				i++
			} else if (c == 'e' || c == 'E') && !seenExp {
				seenExp = true
				i++
				if i < len(value) && (value[i] == '+' || value[i] == '-') {
					i++
				}
			} else {
				break
			}
		}
		if i == start {
			i++
			continue
		}
		number, err := strconv.ParseFloat(value[start:i], 64)
		if err == nil {
			numbers = append(numbers, number)
		}
	}
	return numbers
}

func (r *svgRenderer) collectDefinitions(node *svgNode) {
	if node.tag == "lineargradient" || node.tag == "radialgradient" {
		gradient := &svgGradient{linear: node.tag == "lineargradient", unitsObject: true, x1: 0, y1: 0, x2: 1, y2: 0, cx: 0.5, cy: 0.5, r: 0.5, fx: 0.5, fy: 0.5, transform: svgIdentity}
		if node.attrs["gradientunits"] == "userspaceonuse" {
			gradient.unitsObject = false
		}
		gradient.spread = node.attrs["spreadmethod"]
		gradient.transform = parseSVGTransform(node.attrs["gradienttransform"])
		if node.attrs["x1"] != "" {
			gradient.x1 = parseSVGLength(node.attrs["x1"], 1)
		}
		if node.attrs["y1"] != "" {
			gradient.y1 = parseSVGLength(node.attrs["y1"], 1)
		}
		if node.attrs["x2"] != "" {
			gradient.x2 = parseSVGLength(node.attrs["x2"], 1)
		}
		if node.attrs["y2"] != "" {
			gradient.y2 = parseSVGLength(node.attrs["y2"], 1)
		}
		if node.attrs["cx"] != "" {
			gradient.cx = parseSVGLength(node.attrs["cx"], 1)
		}
		if node.attrs["cy"] != "" {
			gradient.cy = parseSVGLength(node.attrs["cy"], 1)
		}
		if node.attrs["r"] != "" {
			gradient.r = parseSVGLength(node.attrs["r"], 1)
		}
		if node.attrs["fx"] != "" {
			gradient.fx = parseSVGLength(node.attrs["fx"], 1)
		} else {
			gradient.fx = gradient.cx
		}
		if node.attrs["fy"] != "" {
			gradient.fy = parseSVGLength(node.attrs["fy"], 1)
		} else {
			gradient.fy = gradient.cy
		}
		if node.attrs["href"] != "" {
			ref := strings.TrimPrefix(node.attrs["href"], "#")
			if base, ok := r.ids[ref]; ok {
				_ = base
			}
		}
		for _, child := range node.children {
			if child.tag != "stop" {
				continue
			}
			stop := svgGradientStop{offset: parseSVGLength(child.attrs["offset"], 1)}
			if strings.HasSuffix(strings.TrimSpace(child.attrs["offset"]), "%") {
				stop.offset /= 100
			}
			color := parseSVGColor(child.attrs["stop-color"])
			opacity := parseSVGNumber(child.attrs["stop-opacity"], 1)
			color[3] *= opacity
			stop.color = color
			gradient.stops = append(gradient.stops, stop)
		}
		if id := node.attrs["id"]; id != "" {
			r.gradients[id] = gradient
		}
	}
	for _, child := range node.children {
		r.collectDefinitions(child)
	}
}

func parseSVGColor(value string) [4]float64 {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" || value == "none" {
		return [4]float64{0, 0, 0, 0}
	}
	if value == "transparent" {
		return [4]float64{0, 0, 0, 0}
	}
	named := map[string][3]uint8{
		"black": {0, 0, 0}, "white": {255, 255, 255}, "red": {255, 0, 0}, "green": {0, 128, 0},
		"blue": {0, 0, 255}, "yellow": {255, 255, 0}, "cyan": {0, 255, 255}, "aqua": {0, 255, 255},
		"magenta": {255, 0, 255}, "fuchsia": {255, 0, 255}, "gray": {128, 128, 128}, "grey": {128, 128, 128},
		"silver": {192, 192, 192}, "maroon": {128, 0, 0}, "olive": {128, 128, 0}, "lime": {0, 255, 0},
		"teal": {0, 128, 128}, "navy": {0, 0, 128}, "purple": {128, 0, 128}, "orange": {255, 165, 0},
		"pink": {255, 192, 203}, "brown": {165, 42, 42}, "gold": {255, 215, 0}, "darkgray": {169, 169, 169},
		"lightgray": {211, 211, 211}, "darkblue": {0, 0, 139}, "darkgreen": {0, 100, 0}, "darkred": {139, 0, 0},
	}
	if rgb, ok := named[value]; ok {
		return [4]float64{float64(rgb[0]) / 255, float64(rgb[1]) / 255, float64(rgb[2]) / 255, 1}
	}
	if strings.HasPrefix(value, "#") {
		hex := value[1:]
		if len(hex) == 3 || len(hex) == 4 {
			expanded := make([]byte, 0, 8)
			for i := 0; i < len(hex); i++ {
				expanded = append(expanded, hex[i], hex[i])
			}
			hex = string(expanded)
		}
		if len(hex) == 6 || len(hex) == 8 {
			var r, g, b, a uint8
			a = 255
			_, errR := fmt.Sscanf(hex[0:2], "%02x", &r)
			_, errG := fmt.Sscanf(hex[2:4], "%02x", &g)
			_, errB := fmt.Sscanf(hex[4:6], "%02x", &b)
			if len(hex) == 8 {
				_, _ = fmt.Sscanf(hex[6:8], "%02x", &a)
			}
			if errR == nil && errG == nil && errB == nil {
				return [4]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255, float64(a) / 255}
			}
		}
	}
	if strings.HasPrefix(value, "rgb(") || strings.HasPrefix(value, "rgba(") {
		inner := value[strings.IndexByte(value, '(')+1:]
		inner = strings.TrimSuffix(inner, ")")
		parts := strings.Split(inner, ",")
		if len(parts) >= 3 {
			channels := [3]float64{}
			for i := 0; i < 3; i++ {
				part := strings.TrimSpace(parts[i])
				if strings.HasSuffix(part, "%") {
					channels[i] = parseSVGNumber(strings.TrimSuffix(part, "%"), 0) / 100
				} else {
					channels[i] = parseSVGNumber(part, 0) / 255
				}
			}
			alpha := 1.0
			if len(parts) >= 4 {
				alpha = parseSVGNumber(strings.TrimSpace(parts[3]), 1)
			}
			return [4]float64{clamp01(channels[0]), clamp01(channels[1]), clamp01(channels[2]), clamp01(alpha)}
		}
	}
	return [4]float64{0, 0, 0, 1}
}

func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func parseSVGPaint(value string, gradients map[string]*svgGradient) svgPaint {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "none") {
		return svgPaint{kind: 0}
	}
	if strings.HasPrefix(value, "url(") {
		start := strings.IndexByte(value, '#')
		end := strings.IndexByte(value, ')')
		if start >= 0 && end > start {
			id := strings.TrimSpace(value[start+1 : end])
			if gradient, ok := gradients[id]; ok {
				return svgPaint{kind: 2, gradient: gradient}
			}
		}
		return svgPaint{kind: 0}
	}
	return svgPaint{kind: 1, color: parseSVGColor(value)}
}

func parseSVGStyleAttributes(node *svgNode, parent svgStyle, gradients map[string]*svgGradient) svgStyle {
	style := parent
	attrs := map[string]string{}
	for key, value := range node.attrs {
		attrs[key] = value
	}
	if inline := node.attrs["style"]; inline != "" {
		for _, part := range strings.Split(inline, ";") {
			key, value, ok := strings.Cut(part, ":")
			if ok {
				attrs[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
			}
		}
	}
	if value, ok := attrs["fill"]; ok {
		style.fill = parseSVGPaint(value, gradients)
	}
	if value, ok := attrs["stroke"]; ok {
		style.stroke = parseSVGPaint(value, gradients)
	}
	if value, ok := attrs["fill-opacity"]; ok {
		style.fillOpacity = parseSVGNumber(value, style.fillOpacity)
	}
	if value, ok := attrs["stroke-opacity"]; ok {
		style.strokeOpacity = parseSVGNumber(value, style.strokeOpacity)
	}
	if value, ok := attrs["stroke-width"]; ok {
		style.strokeWidth = parseSVGLength(value, 1)
	}
	if value, ok := attrs["opacity"]; ok {
		style.opacity = parseSVGNumber(value, style.opacity)
	}
	if value, ok := attrs["fill-rule"]; ok {
		style.fillRule = strings.ToLower(value)
	}
	if value, ok := attrs["stroke-linecap"]; ok {
		style.lineCap = strings.ToLower(value)
	}
	if value, ok := attrs["stroke-linejoin"]; ok {
		style.lineJoin = strings.ToLower(value)
	}
	if value, ok := attrs["font-size"]; ok {
		style.fontSize = parseSVGLength(value, style.fontSize)
	}
	if value, ok := attrs["display"]; ok && strings.EqualFold(value, "none") {
		style.display = false
	}
	if value, ok := attrs["visibility"]; ok && strings.EqualFold(value, "hidden") {
		style.display = false
	}
	return style
}

func (r *svgRenderer) renderNode(node *svgNode, transform svgMatrix, parentStyle svgStyle, parentOpacity float64) {
	if node == nil || node.tag == "defs" || node.tag == "lineargradient" || node.tag == "radialgradient" || node.tag == "stop" || node.tag == "style" || node.tag == "script" || node.tag == "title" || node.tag == "desc" || node.tag == "metadata" || node.tag == "clippath" || node.tag == "mask" || node.tag == "filter" || node.tag == "pattern" {
		return
	}
	style := parseSVGStyleAttributes(node, parentStyle, r.gradients)
	if !style.display {
		return
	}
	opacity := parentOpacity * style.opacity
	local := transform.multiply(parseSVGTransform(node.attrs["transform"]))
	if node.tag == "svg" && node != r.root {
		local = local.multiply(r.base)
	}
	if node.tag == "g" || node.tag == "svg" || node.tag == "symbol" || node.tag == "a" || node.tag == "switch" {
		for _, child := range node.children {
			r.renderNode(child, local, style, opacity)
		}
		return
	}
	if node.tag == "use" {
		if r.useDepth > 16 {
			return
		}
		href := node.attrs["href"]
		if href == "" {
			href = node.attrs["xlink:href"]
		}
		href = strings.TrimPrefix(href, "#")
		target := r.ids[href]
		if target == nil {
			return
		}
		x := parseSVGLength(node.attrs["x"], 0)
		y := parseSVGLength(node.attrs["y"], 0)
		useTransform := local.multiply(svgMatrix{a: 1, d: 1, e: x, f: y})
		r.useDepth++
		r.renderNode(target, useTransform, style, opacity)
		r.useDepth--
		return
	}
	if node.tag == "image" {
		return
	}
	if node.tag == "text" || node.tag == "tspan" {
		return
	}
	shape, bbox, ok := r.shapePath(node)
	if !ok {
		return
	}
	device := make([][]svgPoint, len(shape))
	for i, sub := range shape {
		device[i] = make([]svgPoint, len(sub))
		for j, point := range sub {
			x, y := local.apply(point.x, point.y)
			device[i][j] = svgPoint{x: x, y: y, move: point.move}
		}
	}
	bboxDevice := transformSVGBounds(bbox, local)
	if style.fill.kind != 0 {
		paint := style.fill
		if paint.kind == 2 && paint.gradient != nil {
			paint.gradient = paint.gradient.withMatrix(local, bbox)
		}
		r.fillSubpaths(device, paint, style.fillOpacity*opacity, style.fillRule, bboxDevice)
	}
	if style.stroke.kind != 0 && style.strokeWidth > 0 {
		width := style.strokeWidth * local.scaleFactor()
		paint := style.stroke
		if paint.kind == 2 && paint.gradient != nil {
			paint.gradient = paint.gradient.withMatrix(local, bbox)
		}
		r.strokeSubpaths(device, width, paint, style.strokeOpacity*opacity, style.lineCap, style.lineJoin, bboxDevice)
	}
}

type svgPoint struct {
	x, y float64
	move bool
}

type svgBounds struct {
	minX, minY, maxX, maxY float64
	valid                  bool
}

func (b *svgBounds) add(x, y float64) {
	if !b.valid {
		b.minX, b.maxX, b.minY, b.maxY = x, x, y, y
		b.valid = true
		return
	}
	if x < b.minX {
		b.minX = x
	}
	if x > b.maxX {
		b.maxX = x
	}
	if y < b.minY {
		b.minY = y
	}
	if y > b.maxY {
		b.maxY = y
	}
}

func transformSVGBounds(bounds svgBounds, matrix svgMatrix) svgBounds {
	if !bounds.valid {
		return bounds
	}
	out := svgBounds{}
	for _, corner := range [][2]float64{{bounds.minX, bounds.minY}, {bounds.maxX, bounds.minY}, {bounds.minX, bounds.maxY}, {bounds.maxX, bounds.maxY}} {
		x, y := matrix.apply(corner[0], corner[1])
		out.add(x, y)
	}
	return out
}

func (g *svgGradient) withMatrix(matrix svgMatrix, bounds svgBounds) *svgGradient {
	if g == nil {
		return nil
	}
	copyGradient := *g
	copyGradient.transform = matrix.multiply(g.transform)
	if g.unitsObject && bounds.valid {
		width := bounds.maxX - bounds.minX
		height := bounds.maxY - bounds.minY
		if width == 0 {
			width = 1
		}
		if height == 0 {
			height = 1
		}
		toUser := svgMatrix{a: width, d: height, e: bounds.minX, f: bounds.minY}
		copyGradient.transform = matrix.multiply(toUser).multiply(g.transform)
	}
	return &copyGradient
}

func (r *svgRenderer) shapePath(node *svgNode) ([][]svgPoint, svgBounds, bool) {
	attr := func(name string, fallback float64) float64 {
		if value, ok := node.attrs[name]; ok {
			return parseSVGLength(value, fallback)
		}
		return fallback
	}
	switch node.tag {
	case "rect":
		x := attr("x", 0)
		y := attr("y", 0)
		w := attr("width", 0)
		h := attr("height", 0)
		if w <= 0 || h <= 0 {
			return nil, svgBounds{}, false
		}
		points := []svgPoint{{x: x, y: y, move: true}, {x: x + w, y: y}, {x: x + w, y: y + h}, {x: x, y: y + h}, {x: x, y: y}}
		bounds := svgBounds{}
		for _, p := range points {
			bounds.add(p.x, p.y)
		}
		return [][]svgPoint{points}, bounds, true
	case "circle":
		cx, cy, radius := attr("cx", 0), attr("cy", 0), attr("r", 0)
		if radius <= 0 {
			return nil, svgBounds{}, false
		}
		return ellipsePath(cx, cy, radius, radius)
	case "ellipse":
		cx, cy, rx, ry := attr("cx", 0), attr("cy", 0), attr("rx", 0), attr("ry", 0)
		if rx <= 0 || ry <= 0 {
			return nil, svgBounds{}, false
		}
		return ellipsePath(cx, cy, rx, ry)
	case "line":
		x1, y1 := attr("x1", 0), attr("y1", 0)
		x2, y2 := attr("x2", 0), attr("y2", 0)
		points := []svgPoint{{x: x1, y: y1, move: true}, {x: x2, y: y2}}
		bounds := svgBounds{}
		bounds.add(x1, y1)
		bounds.add(x2, y2)
		return [][]svgPoint{points}, bounds, true
	case "polyline", "polygon":
		values := splitSVGNumbers(node.attrs["points"])
		if len(values) < 4 {
			return nil, svgBounds{}, false
		}
		points := make([]svgPoint, 0, len(values)/2+1)
		bounds := svgBounds{}
		for i := 0; i+1 < len(values); i += 2 {
			points = append(points, svgPoint{x: values[i], y: values[i+1], move: i == 0})
			bounds.add(values[i], values[i+1])
		}
		if node.tag == "polygon" && len(points) > 0 {
			points = append(points, svgPoint{x: points[0].x, y: points[0].y})
		}
		return [][]svgPoint{points}, bounds, true
	case "path":
		subpaths, bounds, err := parseSVGPath(node.attrs["d"])
		if err != nil || len(subpaths) == 0 {
			return nil, svgBounds{}, false
		}
		return subpaths, bounds, true
	}
	return nil, svgBounds{}, false
}

func ellipsePath(cx, cy, rx, ry float64) ([][]svgPoint, svgBounds, bool) {
	const segments = 32
	points := make([]svgPoint, 0, segments+1)
	for i := 0; i <= segments; i++ {
		angle := 2 * math.Pi * float64(i) / segments
		points = append(points, svgPoint{x: cx + rx*math.Cos(angle), y: cy + ry*math.Sin(angle), move: i == 0})
	}
	bounds := svgBounds{minX: cx - rx, minY: cy - ry, maxX: cx + rx, maxY: cy + ry, valid: true}
	return [][]svgPoint{points}, bounds, true
}

func parseSVGPath(data string) ([][]svgPoint, svgBounds, error) {
	parser := &svgPathParser{data: strings.TrimSpace(data)}
	var subpaths [][]svgPoint
	bounds := svgBounds{}
	var current []svgPoint
	curX, curY := 0.0, 0.0
	startX, startY := 0.0, 0.0
	lastCmd := byte(0)
	lastControlX, lastControlY := 0.0, 0.0
	ensureMove := func() {
		if len(current) == 0 {
			current = append(current, svgPoint{x: curX, y: curY, move: true})
		}
	}
	for {
		parser.skipSpace()
		if parser.eof() {
			break
		}
		cmd := parser.data[parser.pos]
		if (cmd >= 'A' && cmd <= 'Z') || (cmd >= 'a' && cmd <= 'z') {
			parser.pos++
		} else if lastCmd != 0 {
			cmd = lastCmd
		} else {
			return nil, bounds, errors.New("invalid SVG path")
		}
		relative := cmd >= 'a' && cmd <= 'z'
		upper := cmd
		if relative {
			upper = cmd - 'a' + 'A'
		}
		switch upper {
		case 'M':
			if len(current) > 0 {
				subpaths = append(subpaths, current)
				current = nil
			}
			x, err := parser.number()
			if err != nil {
				return nil, bounds, err
			}
			y, err := parser.number()
			if err != nil {
				return nil, bounds, err
			}
			if relative {
				x += curX
				y += curY
			}
			curX, curY = x, y
			startX, startY = x, y
			current = append(current, svgPoint{x: curX, y: curY, move: true})
			bounds.add(curX, curY)
			lastCmd = cmd
			// Subsequent coordinate pairs are implicit line commands.
			for parser.hasNumber() {
				nx, err := parser.number()
				if err != nil {
					break
				}
				ny, err := parser.number()
				if err != nil {
					break
				}
				if relative {
					nx += curX
					ny += curY
				}
				curX, curY = nx, ny
				current = append(current, svgPoint{x: curX, y: curY})
				bounds.add(curX, curY)
			}
		case 'L':
			ensureMove()
			for {
				x, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					x += curX
					y += curY
				}
				curX, curY = x, y
				current = append(current, svgPoint{x: curX, y: curY})
				bounds.add(curX, curY)
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'H':
			ensureMove()
			for {
				x, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					x += curX
				}
				curX = x
				current = append(current, svgPoint{x: curX, y: curY})
				bounds.add(curX, curY)
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'V':
			ensureMove()
			for {
				y, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					y += curY
				}
				curY = y
				current = append(current, svgPoint{x: curX, y: curY})
				bounds.add(curX, curY)
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'C':
			ensureMove()
			for {
				x1, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y1, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				x2, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y2, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				x, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					x1 += curX
					y1 += curY
					x2 += curX
					y2 += curY
					x += curX
					y += curY
				}
				appendCubic(&current, &bounds, curX, curY, x1, y1, x2, y2, x, y)
				lastControlX, lastControlY = x2, y2
				curX, curY = x, y
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'S':
			ensureMove()
			for {
				x2, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y2, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				x, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					x2 += curX
					y2 += curY
					x += curX
					y += curY
				}
				x1, y1 := curX, curY
				if lastCmd == 'C' || lastCmd == 'S' || lastCmd == 'c' || lastCmd == 's' {
					x1 = 2*curX - lastControlX
					y1 = 2*curY - lastControlY
				}
				appendCubic(&current, &bounds, curX, curY, x1, y1, x2, y2, x, y)
				lastControlX, lastControlY = x2, y2
				curX, curY = x, y
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'Q':
			ensureMove()
			for {
				qx, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				qy, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				x, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					qx += curX
					qy += curY
					x += curX
					y += curY
				}
				appendQuadratic(&current, &bounds, curX, curY, qx, qy, x, y)
				lastControlX, lastControlY = qx, qy
				curX, curY = x, y
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'T':
			ensureMove()
			for {
				x, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					x += curX
					y += curY
				}
				qx, qy := curX, curY
				if lastCmd == 'Q' || lastCmd == 'T' || lastCmd == 'q' || lastCmd == 't' {
					qx = 2*curX - lastControlX
					qy = 2*curY - lastControlY
				}
				appendQuadratic(&current, &bounds, curX, curY, qx, qy, x, y)
				lastControlX, lastControlY = qx, qy
				curX, curY = x, y
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'A':
			ensureMove()
			for {
				rx, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				ry, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				rotation, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				largeArc, err := parser.flag()
				if err != nil {
					return nil, bounds, err
				}
				sweep, err := parser.flag()
				if err != nil {
					return nil, bounds, err
				}
				x, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				y, err := parser.number()
				if err != nil {
					return nil, bounds, err
				}
				if relative {
					x += curX
					y += curY
				}
				appendArc(&current, &bounds, curX, curY, rx, ry, rotation, largeArc != 0, sweep != 0, x, y)
				curX, curY = x, y
				if !parser.hasNumber() {
					break
				}
			}
			lastCmd = cmd
		case 'Z':
			if len(current) > 0 {
				current = append(current, svgPoint{x: startX, y: startY})
				subpaths = append(subpaths, current)
				current = nil
			}
			curX, curY = startX, startY
			lastCmd = cmd
		default:
			return nil, bounds, errors.New("unsupported SVG path command")
		}
	}
	if len(current) > 0 {
		subpaths = append(subpaths, current)
	}
	return subpaths, bounds, nil
}

type svgPathParser struct {
	data string
	pos  int
}

func (p *svgPathParser) skipSpace() {
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r' {
			p.pos++
			continue
		}
		break
	}
}

func (p *svgPathParser) eof() bool { return p.pos >= len(p.data) }

func (p *svgPathParser) hasNumber() bool {
	p.skipSpace()
	if p.eof() {
		return false
	}
	c := p.data[p.pos]
	return (c >= '0' && c <= '9') || c == '.' || c == '+' || c == '-'
}

func (p *svgPathParser) number() (float64, error) {
	p.skipSpace()
	start := p.pos
	if p.pos < len(p.data) && (p.data[p.pos] == '+' || p.data[p.pos] == '-') {
		p.pos++
	}
	seenDot, seenExp := false, false
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if c >= '0' && c <= '9' {
			p.pos++
		} else if c == '.' && !seenDot && !seenExp {
			seenDot = true
			p.pos++
		} else if (c == 'e' || c == 'E') && !seenExp {
			seenExp = true
			p.pos++
			if p.pos < len(p.data) && (p.data[p.pos] == '+' || p.data[p.pos] == '-') {
				p.pos++
			}
		} else {
			break
		}
	}
	if p.pos == start {
		return 0, errors.New("missing SVG number")
	}
	value, err := strconv.ParseFloat(p.data[start:p.pos], 64)
	if err != nil {
		return 0, err
	}
	return value, nil
}

func (p *svgPathParser) flag() (int, error) {
	p.skipSpace()
	if p.eof() {
		return 0, errors.New("missing SVG flag")
	}
	c := p.data[p.pos]
	if c != '0' && c != '1' {
		return 0, errors.New("invalid SVG flag")
	}
	p.pos++
	return int(c - '0'), nil
}

func appendCubic(points *[]svgPoint, bounds *svgBounds, x0, y0, x1, y1, x2, y2, x3, y3 float64) {
	const steps = 24
	for i := 1; i <= steps; i++ {
		t := float64(i) / steps
		u := 1 - t
		x := u*u*u*x0 + 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t*x3
		y := u*u*u*y0 + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*y3
		*points = append(*points, svgPoint{x: x, y: y})
		bounds.add(x, y)
	}
}

func appendQuadratic(points *[]svgPoint, bounds *svgBounds, x0, y0, cx, cy, x, y float64) {
	const steps = 16
	for i := 1; i <= steps; i++ {
		t := float64(i) / steps
		u := 1 - t
		px := u*u*x0 + 2*u*t*cx + t*t*x
		py := u*u*y0 + 2*u*t*cy + t*t*y
		*points = append(*points, svgPoint{x: px, y: py})
		bounds.add(px, py)
	}
}

func appendArc(points *[]svgPoint, bounds *svgBounds, x1, y1, rx, ry, rotation float64, largeArc, sweep bool, x2, y2 float64) {
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		*points = append(*points, svgPoint{x: x2, y: y2})
		bounds.add(x2, y2)
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	phi := rotation * math.Pi / 180
	cosPhi, sinPhi := math.Cos(phi), math.Sin(phi)
	dx := (x1 - x2) / 2
	dy := (y1 - y2) / 2
	x1p := cosPhi*dx + sinPhi*dy
	y1p := -sinPhi*dx + cosPhi*dy
	lambda := (x1p*x1p)/(rx*rx) + (y1p*y1p)/(ry*ry)
	if lambda > 1 {
		scale := math.Sqrt(lambda)
		rx *= scale
		ry *= scale
	}
	numerator := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	denominator := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	factor := 0.0
	if denominator > 0 && numerator > 0 {
		factor = math.Sqrt(numerator / denominator)
	}
	if largeArc == sweep {
		factor = -factor
	}
	cxp := factor * rx * y1p / ry
	cyp := -factor * ry * x1p / rx
	cx := cosPhi*cxp - sinPhi*cyp + (x1+x2)/2
	cy := sinPhi*cxp + cosPhi*cyp + (y1+y2)/2
	angle := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		mag := math.Hypot(ux, uy) * math.Hypot(vx, vy)
		if mag == 0 {
			return 0
		}
		value := clamp01(dot / mag)
		if ux*vy-uy*vx < 0 {
			return -math.Acos(value)
		}
		return math.Acos(value)
	}
	theta1 := angle(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	delta := angle((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && delta > 0 {
		delta -= 2 * math.Pi
	} else if sweep && delta < 0 {
		delta += 2 * math.Pi
	}
	segments := int(math.Ceil(math.Abs(delta) / (math.Pi / 16)))
	if segments < 1 {
		segments = 1
	}
	for i := 1; i <= segments; i++ {
		t := theta1 + delta*float64(i)/float64(segments)
		px := cosPhi*rx*math.Cos(t) - sinPhi*ry*math.Sin(t) + cx
		py := sinPhi*rx*math.Cos(t) + cosPhi*ry*math.Sin(t) + cy
		*points = append(*points, svgPoint{x: px, y: py})
		bounds.add(px, py)
	}
}
