package slidepaint

import (
	"image"
	"image/color"
	"math"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

func (a painter) outerShadow(paths []shapePath, fill, line dml.Paint, effect *xmlx.Node, ns string, location geom.Affine) {
	ink := color.NRGBA{A: 77}
	offset, blur := geom.Pt(0, 3*a.scale), 3.6*a.scale
	if effect != nil {
		ink = ResolveColor(dml.ReadColor(effect, ns), a.theme, a.mapping)
		direction := float64(effect.Int("", "dir")) * angleUnit
		distance := a.px(effect.Int64("", "dist"))
		offset = geom.Pt(float32(math.Cos(direction))*distance, float32(math.Sin(direction))*distance)
		if v := effect.Get("", "rotWithShape"); v == "0" || v == "false" {
			location.E, location.F = 0, 0
			if inverse, ok := location.Invert(); ok {
				offset = inverse.Apply(offset)
			}
		}
		blur = a.px(effect.Int64("", "blurRad"))
	}
	if ink.A == 0 {
		return
	}

	var mask paint.List
	var bounds geom.Rect
	opaque := color.NRGBA{A: 255}
	lineWidth := max(a.scale, a.px(line.WidthEMU))
	for _, shape := range paths {
		path := tangoPath(shape.Ops)
		if shape.Fill != "none" && fill.Kind != "noFill" && (fill.Kind == "gradFill" || ResolveColor(fill.Color, a.theme, a.mapping).A > 0) {
			bounds = bounds.Union(path.Bounds())
			mask.Path(path, opaque)
		}
		if shape.Stroke && line.Kind != "noFill" && ResolveColor(line.Color, a.theme, a.mapping).A > 0 {
			outline := paint.StrokeToFill(path, paint.StrokeStyle{Width: lineWidth})
			bounds = bounds.Union(outline.Bounds())
			mask.Path(outline, opaque)
		}
	}
	if bounds.Empty() {
		return
	}

	if blur <= 0 {
		a.c.Transform(geom.Translate(offset.X, offset.Y))
		for _, op := range mask.Ops {
			a.c.Path(op.(paint.FillPath).Path, ink)
		}
		a.c.Pop()
		return
	}

	bounds = bounds.Expand(2 * blur)
	scale := min(1, 1024/max(bounds.W, bounds.H))
	w, h := int(math.Ceil(float64(bounds.W*scale))), int(math.Ceil(float64(bounds.H*scale)))
	var list paint.List
	list.Transform(geom.Scale(scale, scale).Mul(geom.Translate(-bounds.X, -bounds.Y)))
	list.Ops = append(list.Ops, mask.Ops...)
	list.Pop()
	cpu := paint.NewCPU()
	if err := cpu.Render(&list, geom.Size{W: float32(w), H: float32(h)}, 1); err != nil {
		return
	}
	img := cpu.Image()
	alpha := make([]byte, w*h)
	for y := range h {
		for x := range w {
			alpha[y*w+x] = img.RGBAAt(x, y).A
		}
	}
	radius := max(1, int(math.Round(float64(blur*scale/2))))
	temp := make([]byte, len(alpha))
	for range 3 {
		blurShadowAxis(temp, alpha, w, h, 1, w, radius)
		blurShadowAxis(alpha, temp, h, w, w, 1, radius)
	}
	result := image.NewNRGBA(img.Bounds())
	for i, opacity := range alpha {
		at := 4 * i
		result.Pix[at], result.Pix[at+1], result.Pix[at+2] = ink.R, ink.G, ink.B
		result.Pix[at+3] = uint8(uint16(opacity) * uint16(ink.A) / 255)
	}
	a.c.DrawImage(result, geom.R(bounds.X+offset.X, bounds.Y+offset.Y, float32(w)/scale, float32(h)/scale), geom.Rad(0))
}

func blurShadowAxis(dst, src []byte, length, lines, step, lineStep, radius int) {
	window := 2*radius + 1
	for line := range lines {
		base := line * lineStep
		sum := 0
		for i := range min(radius, length) {
			sum += int(src[base+i*step])
		}
		for i := range length {
			if add := i + radius; add < length {
				sum += int(src[base+add*step])
			}
			dst[base+i*step] = byte((sum + window/2) / window)
			if drop := i - radius; drop >= 0 {
				sum -= int(src[base+drop*step])
			}
		}
	}
}
