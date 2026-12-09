package ofd

import (
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/image/vector"
)

type point struct{ x, y float64 }
type pathCommand struct {
	op byte
	p  [3]point
}

func readPath(data string) []pathCommand {
	tokens := strings.Fields(strings.ReplaceAll(data, ",", " "))
	var out []pathCommand
	var current, start point
	for i := 0; i < len(tokens) && len(out) <= 50_000; {
		if len(tokens[i]) != 1 {
			return nil
		}
		op := tokens[i][0]
		i++
		count := 2 * pathArity(op)
		if op == 'A' {
			count = 7
		} else if count == 0 && op != 'C' {
			return nil
		}
		if i+count > len(tokens) {
			return nil
		}
		args := tokens[i : i+count]
		i += count
		if op == 'A' {
			end := point{parseNum(args[5]), parseNum(args[6])}
			out = appendArc(out, current, end, parseNum(args[0]), parseNum(args[1]), parseNum(args[2]), args[3] == "1", args[4] == "1")
			current = end
			continue
		}
		if op == 'S' {
			op = 'M'
		}
		cmd := pathCommand{op: op}
		for v := 0; v < count/2; v++ {
			cmd.p[v] = point{parseNum(args[v*2]), parseNum(args[v*2+1])}
			current = cmd.p[v]
		}
		if op == 'M' {
			start = current
		} else if op == 'C' {
			current = start
		}
		out = append(out, cmd)
	}
	return out
}

func appendArc(out []pathCommand, a, b point, rx, ry, degrees float64, large, sweep bool) []pathCommand {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx < 1e-9 || ry < 1e-9 || a == b {
		return append(out, pathCommand{op: 'L', p: [3]point{b}})
	}
	s, c := math.Sincos(degrees * math.Pi / 180)
	dx, dy := (a.x-b.x)/2, (a.y-b.y)/2
	x, y := c*dx+s*dy, -s*dx+c*dy
	if h := math.Hypot(x/rx, y/ry); h > 1 {
		rx *= h
		ry *= h
	}
	u, v := x/rx, y/ry
	coef := math.Sqrt(max(0, 1-u*u-v*v) / max(1e-20, u*u+v*v))
	if large == sweep {
		coef = -coef
	}
	cx, cy := coef*v*rx, -coef*u*ry
	center := point{c*cx - s*cy + (a.x+b.x)/2, s*cx + c*cy + (a.y+b.y)/2}
	t0 := math.Atan2((y-cy)/ry, (x-cx)/rx)
	angle := math.Atan2((-y-cy)/ry, (-x-cx)/rx) - t0
	if sweep && angle < 0 {
		angle += 2 * math.Pi
	}
	if !sweep && angle > 0 {
		angle -= 2 * math.Pi
	}
	pieces := max(1, int(math.Ceil(math.Abs(angle)/(math.Pi/2))))
	segment := angle / float64(pieces)
	position := func(t float64) (point, point) {
		st, ct := math.Sincos(t)
		return point{center.x + c*rx*ct - s*ry*st, center.y + s*rx*ct + c*ry*st},
			point{-c*rx*st - s*ry*ct, -s*rx*st + c*ry*ct}
	}
	for range pieces {
		p0, d0 := position(t0)
		p1, d1 := position(t0 + segment)
		k := 4.0 / 3.0 * math.Tan(segment/4)
		out = append(out, pathCommand{op: 'B', p: [3]point{{p0.x + k*d0.x, p0.y + k*d0.y}, {p1.x - k*d1.x, p1.y - k*d1.y}, p1}})
		t0 += segment
	}
	return out
}

func pathArity(op byte) int {
	switch op {
	case 'M', 'S', 'L':
		return 1
	case 'Q':
		return 2
	case 'B':
		return 3
	}
	return 0
}

func fillPath(dst *image.RGBA, path []pathCommand, m matrix, c color.NRGBA) {
	if c.A == 0 || len(path) == 0 {
		return
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, cmd := range path {
		for _, p := range cmd.p[:pathArity(cmd.op)] {
			x, y := m.point(p.x, p.y)
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
		}
	}
	if math.IsInf(x0, 1) || math.IsNaN(x0+x1+y0+y1) {
		return
	}
	b := dst.Bounds()
	bounds := image.Rect(int(math.Floor(max(float64(b.Min.X), min(float64(b.Max.X), x0)))),
		int(math.Floor(max(float64(b.Min.Y), min(float64(b.Max.Y), y0)))),
		int(math.Ceil(max(float64(b.Min.X), min(float64(b.Max.X), x1)))),
		int(math.Ceil(max(float64(b.Min.Y), min(float64(b.Max.Y), y1)))))
	if bounds.Empty() {
		return
	}
	r := vector.NewRasterizer(bounds.Dx(), bounds.Dy())
	originX, originY := float64(bounds.Min.X), float64(bounds.Min.Y)
	for _, cmd := range path {
		var p [3]point
		for i, v := range cmd.p[:pathArity(cmd.op)] {
			x, y := m.point(v.x, v.y)
			p[i] = point{max(-1e6, min(1e6, x-originX)), max(-1e6, min(1e6, y-originY))}
		}
		switch cmd.op {
		case 'M':
			r.MoveTo(float32(p[0].x), float32(p[0].y))
		case 'L':
			r.LineTo(float32(p[0].x), float32(p[0].y))
		case 'Q':
			r.QuadTo(float32(p[0].x), float32(p[0].y), float32(p[1].x), float32(p[1].y))
		case 'B':
			r.CubeTo(float32(p[0].x), float32(p[0].y), float32(p[1].x), float32(p[1].y), float32(p[2].x), float32(p[2].y))
		case 'C':
			r.ClosePath()
		}
	}
	r.Draw(dst, bounds, image.NewUniform(c), image.Point{})
}

func strokeOutline(commands []pathCommand, width float64) []pathCommand {
	if width <= 0 {
		return nil
	}
	var out []pathCommand
	var last, start point
	h := width / 2
	line := func(next point) {
		dx, dy := next.x-last.x, next.y-last.y
		if length := math.Hypot(dx, dy); length > 0 {
			x, y := -dy*h/length, dx*h/length
			out = append(out,
				pathCommand{op: 'M', p: [3]point{{last.x + x, last.y + y}}},
				pathCommand{op: 'L', p: [3]point{{last.x - x, last.y - y}}},
				pathCommand{op: 'L', p: [3]point{{next.x - x, next.y - y}}},
				pathCommand{op: 'L', p: [3]point{{next.x + x, next.y + y}}}, pathCommand{op: 'C'})
		}
		last = next
	}
	for _, cmd := range commands {
		switch cmd.op {
		case 'M':
			last, start = cmd.p[0], cmd.p[0]
		case 'L':
			line(cmd.p[0])
		case 'C':
			line(start)
		case 'Q', 'B':
			first := last
			for i := 1; i <= 8; i++ {
				t := float64(i) / 8
				u := 1 - t
				p := cmd.p
				if cmd.op == 'Q' {
					line(point{u*u*first.x + 2*u*t*p[0].x + t*t*p[1].x, u*u*first.y + 2*u*t*p[0].y + t*t*p[1].y})
				} else {
					line(point{u*u*u*first.x + 3*u*u*t*p[0].x + 3*u*t*t*p[1].x + t*t*t*p[2].x,
						u*u*u*first.y + 3*u*u*t*p[0].y + 3*u*t*t*p[1].y + t*t*t*p[2].y})
				}
			}
		}
	}
	return out
}
