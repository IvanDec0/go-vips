package codec

import (
	"math"
)

func (r *svgRenderer) fillSubpaths(subpaths [][]svgPoint, paint svgPaint, opacity float64, fillRule string, bounds svgBounds) {
	if len(subpaths) == 0 || opacity <= 0 || !bounds.valid {
		return
	}
	minX := int(math.Floor(bounds.minX)) - 1
	minY := int(math.Floor(bounds.minY)) - 1
	maxX := int(math.Ceil(bounds.maxX)) + 1
	maxY := int(math.Ceil(bounds.maxY)) + 1
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > r.width {
		maxX = r.width
	}
	if maxY > r.height {
		maxY = r.height
	}
	if minX >= maxX || minY >= maxY {
		return
	}
	width := maxX - minX
	height := maxY - minY
	coverage := make([]float32, width*height)
	evenOdd := fillRule == "evenodd"
	const samples = 4
	for row := minY; row < maxY; row++ {
		for sample := 0; sample < samples; sample++ {
			sy := float64(row) + (float64(sample)+0.5)/samples
			type crossing struct {
				x       float64
				windDir int
			}
			var crossings []crossing
			for _, subpath := range subpaths {
				if len(subpath) < 2 {
					continue
				}
				points := subpath
				if points[0].x != points[len(points)-1].x || points[0].y != points[len(points)-1].y {
					points = append(append([]svgPoint(nil), points...), svgPoint{x: points[0].x, y: points[0].y})
				}
				for i := 0; i+1 < len(points); i++ {
					x0, y0 := points[i].x, points[i].y
					x1, y1 := points[i+1].x, points[i+1].y
					if y0 == y1 {
						continue
					}
					if (sy >= y0 && sy < y1) || (sy >= y1 && sy < y0) {
						t := (sy - y0) / (y1 - y0)
						x := x0 + t*(x1-x0)
						dir := 1
						if y1 < y0 {
							dir = -1
						}
						crossings = append(crossings, crossing{x: x, windDir: dir})
					}
				}
			}
			if len(crossings) < 2 {
				continue
			}
			for i := 1; i < len(crossings); i++ {
				item := crossings[i]
				j := i - 1
				for j >= 0 && crossings[j].x > item.x {
					crossings[j+1] = crossings[j]
					j--
				}
				crossings[j+1] = item
			}
			inside := false
			winding := 0
			var spanStart float64
			for _, crossing := range crossings {
				if evenOdd {
					if !inside {
						spanStart = crossing.x
						inside = true
					} else {
						addCoverageSpan(coverage, width, row-minY, spanStart-float64(minX), crossing.x-float64(minX), 1.0/samples)
						inside = false
					}
				} else {
					previous := winding
					winding += crossing.windDir
					if previous == 0 && winding != 0 {
						spanStart = crossing.x
					} else if previous != 0 && winding == 0 {
						addCoverageSpan(coverage, width, row-minY, spanStart-float64(minX), crossing.x-float64(minX), 1.0/samples)
					}
				}
			}
		}
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := coverage[y*width+x]
			if value <= 0 {
				continue
			}
			if value > 1 {
				value = 1
			}
			deviceX := float64(minX + x)
			deviceY := float64(minY + y)
			color, alpha := paint.sample(deviceX, deviceY)
			r.blend(minX+x, minY+y, color[0], color[1], color[2], alpha*opacity*float64(value))
		}
	}
}

func addCoverageSpan(coverage []float32, width, row int, x0, x1, weight float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if x1-x0 <= 0 {
		return
	}
	start := int(math.Floor(x0))
	end := int(math.Floor(x1))
	if start < 0 {
		start = 0
	}
	if end >= width {
		end = width - 1
	}
	base := row * width
	for x := start; x <= end; x++ {
		left := float64(x)
		right := left + 1
		overlap := math.Min(right, x1) - math.Max(left, x0)
		if overlap <= 0 {
			continue
		}
		coverage[base+x] += float32(overlap * weight)
	}
}

func (r *svgRenderer) strokeSubpaths(subpaths [][]svgPoint, width float64, paint svgPaint, opacity float64, lineCap, lineJoin string, bounds svgBounds) {
	if len(subpaths) == 0 || opacity <= 0 || width <= 0 || !bounds.valid {
		return
	}
	half := width / 2
	minX := int(math.Floor(bounds.minX-half)) - 1
	minY := int(math.Floor(bounds.minY-half)) - 1
	maxX := int(math.Ceil(bounds.maxX+half)) + 1
	maxY := int(math.Ceil(bounds.maxY+half)) + 1
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > r.width {
		maxX = r.width
	}
	if maxY > r.height {
		maxY = r.height
	}
	if minX >= maxX || minY >= maxY {
		return
	}
	widthPx := maxX - minX
	heightPx := maxY - minY
	coverage := make([]float32, widthPx*heightPx)
	const samples = 4
	_ = lineJoin
	for _, subpath := range subpaths {
		for i := 0; i+1 < len(subpath); i++ {
			x0, y0 := subpath[i].x, subpath[i].y
			x1, y1 := subpath[i+1].x, subpath[i+1].y
			if x0 == x1 && y0 == y1 {
				continue
			}
			segMinX := int(math.Floor(math.Min(x0, x1)-half)) - 1
			segMaxX := int(math.Ceil(math.Max(x0, x1)+half)) + 1
			segMinY := int(math.Floor(math.Min(y0, y1)-half)) - 1
			segMaxY := int(math.Ceil(math.Max(y0, y1)+half)) + 1
			if segMinX < minX {
				segMinX = minX
			}
			if segMinY < minY {
				segMinY = minY
			}
			if segMaxX > maxX {
				segMaxX = maxX
			}
			if segMaxY > maxY {
				segMaxY = maxY
			}
			dx := x1 - x0
			dy := y1 - y0
			lengthSquared := dx*dx + dy*dy
			for py := segMinY; py < segMaxY; py++ {
				for px := segMinX; px < segMaxX; px++ {
					covered := 0
					for sy := 0; sy < samples; sy++ {
						for sx := 0; sx < samples; sx++ {
							sampleX := float64(px) + (float64(sx)+0.5)/samples
							sampleY := float64(py) + (float64(sy)+0.5)/samples
							t := 0.0
							if lengthSquared > 0 {
								t = ((sampleX-x0)*dx + (sampleY-y0)*dy) / lengthSquared
							}
							if lineCap == "round" {
								if t < 0 {
									t = 0
								}
								if t > 1 {
									t = 1
								}
							} else if t < 0 || t > 1 {
								continue
							}
							nx := x0 + t*dx
							ny := y0 + t*dy
							if math.Hypot(sampleX-nx, sampleY-ny) <= half {
								covered++
							}
						}
					}
					if covered > 0 {
						value := float32(covered) / float32(samples*samples)
						index := (py-minY)*widthPx + (px - minX)
						if value > coverage[index] {
							coverage[index] = value
						}
					}
				}
			}
		}
	}
	for y := 0; y < heightPx; y++ {
		for x := 0; x < widthPx; x++ {
			value := coverage[y*widthPx+x]
			if value <= 0 {
				continue
			}
			deviceX := float64(minX + x)
			deviceY := float64(minY + y)
			color, alpha := paint.sample(deviceX, deviceY)
			r.blend(minX+x, minY+y, color[0], color[1], color[2], alpha*opacity*float64(value))
		}
	}
}

func (p svgPaint) sample(x, y float64) ([4]float64, float64) {
	switch p.kind {
	case 0:
		return [4]float64{}, 0
	case 1:
		return [4]float64{p.color[0], p.color[1], p.color[2]}, p.color[3]
	case 2:
		if p.gradient == nil {
			return [4]float64{}, 0
		}
		return p.gradient.sample(x, y)
	}
	return [4]float64{}, 0
}

func (g *svgGradient) sample(x, y float64) ([4]float64, float64) {
	if g == nil || len(g.stops) == 0 {
		return [4]float64{}, 0
	}
	gx, gy := g.transform.inverse().apply(x, y)
	var t float64
	if g.linear {
		dx := g.x2 - g.x1
		dy := g.y2 - g.y1
		lengthSquared := dx*dx + dy*dy
		if lengthSquared == 0 {
			t = 0
		} else {
			t = ((gx-g.x1)*dx + (gy-g.y1)*dy) / lengthSquared
		}
	} else {
		radius := g.r
		if radius <= 0 {
			return [4]float64{}, 0
		}
		t = math.Hypot(gx-g.cx, gy-g.cy) / radius
	}
	if g.spread == "repeat" {
		t = t - math.Floor(t)
	} else if g.spread == "reflect" {
		t = math.Abs(t)
		period := math.Mod(t, 2)
		if period > 1 {
			period = 2 - period
		}
		t = period
	} else {
		t = clamp01(t)
	}
	previous := g.stops[0]
	if t <= previous.offset {
		return [4]float64{previous.color[0], previous.color[1], previous.color[2]}, previous.color[3]
	}
	for i := 1; i < len(g.stops); i++ {
		current := g.stops[i]
		if t <= current.offset {
			span := current.offset - previous.offset
			u := 0.0
			if span > 0 {
				u = (t - previous.offset) / span
			}
			return [4]float64{
				previous.color[0] + (current.color[0]-previous.color[0])*u,
				previous.color[1] + (current.color[1]-previous.color[1])*u,
				previous.color[2] + (current.color[2]-previous.color[2])*u,
			}, previous.color[3] + (current.color[3]-previous.color[3])*u
		}
		previous = current
	}
	last := g.stops[len(g.stops)-1]
	return [4]float64{last.color[0], last.color[1], last.color[2]}, last.color[3]
}

func (r *svgRenderer) blend(x, y int, red, green, blue, alpha float64) {
	if x < 0 || y < 0 || x >= r.width || y >= r.height || alpha <= 0 {
		return
	}
	alpha = clamp01(alpha)
	offset := (y*r.width + x) * 4
	dstA := float64(r.canvas.Pix[offset+3]) / 255
	outA := alpha + dstA*(1-alpha)
	if outA <= 0 {
		r.canvas.Pix[offset] = 0
		r.canvas.Pix[offset+1] = 0
		r.canvas.Pix[offset+2] = 0
		r.canvas.Pix[offset+3] = 0
		return
	}
	dstR := float64(r.canvas.Pix[offset]) / 255
	dstG := float64(r.canvas.Pix[offset+1]) / 255
	dstB := float64(r.canvas.Pix[offset+2]) / 255
	outR := (red*alpha + dstR*dstA*(1-alpha)) / outA
	outG := (green*alpha + dstG*dstA*(1-alpha)) / outA
	outB := (blue*alpha + dstB*dstA*(1-alpha)) / outA
	r.canvas.Pix[offset] = uint8(clamp01(outR)*255 + 0.5)
	r.canvas.Pix[offset+1] = uint8(clamp01(outG)*255 + 0.5)
	r.canvas.Pix[offset+2] = uint8(clamp01(outB)*255 + 0.5)
	r.canvas.Pix[offset+3] = uint8(clamp01(outA)*255 + 0.5)
}
