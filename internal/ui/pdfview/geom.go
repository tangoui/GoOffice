package pdfview

import (
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/pdf/engine"
)

type Point = engine.Point

// PageAt returns the point from the top-left corner of the unrotated page.
// This is the coordinate system used by the prototype's pgPct.
func (l Layout) PageAt(p geom.Point) (page int, local Point, ok bool) {
	for i := l.firstPossible(p.Y); i < len(l.Pages); i++ {
		b := l.Pages[i]
		if b.Y > p.Y {
			break
		}
		if !geom.R(b.X, b.Y, b.W, b.H).Contains(p) {
			continue
		}
		x, y := float64((p.X-b.X)/b.W), float64((p.Y-b.Y)/b.H)
		w, h := b.pointWidth, b.pointHeight
		switch b.Rotation {
		case 90:
			x, y, w, h = y, 1-x, h, w
		case 180:
			x, y = 1-x, 1-y
		case 270:
			x, y, w, h = 1-y, x, h, w
		}
		return b.Index, Point{X: x * w, Y: y * h}, true
	}
	return -1, Point{}, false
}

// ToView maps an unrotated PDF point into the scrolling canvas.
func ToView(b PageBox, p Point) geom.Point {
	x, y := p.X/b.pointWidth, p.Y/b.pointHeight
	switch b.Rotation {
	case 90:
		x, y = 1-p.Y/b.pointWidth, p.X/b.pointHeight
	case 180:
		x, y = 1-x, 1-y
	case 270:
		x, y = p.Y/b.pointWidth, 1-p.X/b.pointHeight
	}
	return geom.Pt(b.X+float32(x)*b.W, b.Y+float32(y)*b.H)
}

// DisplayPoint maps local view geometry to the engine's rotated page points.
func (b PageBox) DisplayPoint(x, y float32) Point {
	return Point{
		X: float64(min(1, max(0, x/b.W))) * b.pointWidth,
		Y: float64(min(1, max(0, y/b.H))) * b.pointHeight,
	}
}

func (b PageBox) DisplayRect(r geom.Rect, box engine.Rect) geom.Rect {
	xScale, yScale := b.W/float32(b.pointWidth), b.H/float32(b.pointHeight)
	return geom.R(r.X+float32(box.Min.X)*xScale, r.Y+float32(box.Min.Y)*yScale,
		float32(box.Max.X-box.Min.X)*xScale, float32(box.Max.Y-box.Min.Y)*yScale)
}
