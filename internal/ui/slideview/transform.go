package slideview

import (
	"math"

	"onepage-office/internal/core/ooxml/dml"
)

type Point struct{ X, Y float64 }

func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) Sub(q Point) Point { return Point{p.X - q.X, p.Y - q.Y} }

func rotate(p Point, degrees float64) Point {
	s, c := math.Sincos(degrees * math.Pi / 180)
	return Point{p.X*c - p.Y*s, p.X*s + p.Y*c}
}

type Frame struct {
	X, Y, W, H float64
	Rotation   float64
}

func FrameOf(x dml.Xfrm) Frame {
	return Frame{float64(x.OffX), float64(x.OffY), float64(x.ExtCX), float64(x.ExtCY), float64(x.RotDeg60k) / 60000}
}

func (f Frame) Write(x *dml.Xfrm) {
	x.OffX, x.OffY = int64(math.Round(f.X)), int64(math.Round(f.Y))
	x.ExtCX, x.ExtCY = int64(math.Round(f.W)), int64(math.Round(f.H))
	x.RotDeg60k = int(math.Round(f.Rotation * 60000))
}

func (f Frame) Center() Point { return Point{f.X + f.W/2, f.Y + f.H/2} }

func (f Frame) World(p Point) Point {
	return f.Center().Add(rotate(p.Sub(Point{f.W / 2, f.H / 2}), f.Rotation))
}

func (f Frame) Local(p Point) Point {
	return rotate(p.Sub(f.Center()), -f.Rotation).Add(Point{f.W / 2, f.H / 2})
}

func (f Frame) Contains(p Point) bool {
	p = f.Local(p)
	return p.X >= 0 && p.X <= f.W && p.Y >= 0 && p.Y <= f.H
}

func (f Frame) Bounds() Frame {
	angle := f.Rotation * math.Pi / 180
	sin, cos := math.Sincos(angle)
	w := math.Abs(cos)*f.W + math.Abs(sin)*f.H
	h := math.Abs(sin)*f.W + math.Abs(cos)*f.H
	center := f.Center()
	return Frame{X: center.X - w/2, Y: center.Y - h/2, W: w, H: h}
}

func Union(a, b Frame) Frame {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return Frame{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}

type Handle struct{ Horizontal, Vertical int }

var Handles = []Handle{{-1, -1}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}}

func (h Handle) Point(f Frame) Point {
	return f.World(Point{float64(h.Horizontal+1) * f.W / 2, float64(h.Vertical+1) * f.H / 2})
}

func Resize(initial Frame, h Handle, target Point, proportional bool, minimum Point) Frame {
	anchor := (Handle{-h.Horizontal, -h.Vertical}).Point(initial)
	delta := rotate(target.Sub(anchor), -initial.Rotation)
	xSign, ySign := float64(h.Horizontal), float64(h.Vertical)
	w, height := initial.W, initial.H
	if xSign != 0 {
		w = max(minimum.X, delta.X*xSign)
	}
	if ySign != 0 {
		height = max(minimum.Y, delta.Y*ySign)
	}
	if proportional && initial.W > 0 && initial.H > 0 {
		factor := max(w/initial.W, height/initial.H)
		if xSign == 0 {
			factor = height / initial.H
		}
		if ySign == 0 {
			factor = w / initial.W
		}
		factor = max(factor, minimum.X/initial.W, minimum.Y/initial.H)
		w, height = initial.W*factor, initial.H*factor
	}
	center := anchor.Add(rotate(Point{w * xSign / 2, height * ySign / 2}, initial.Rotation))
	return Frame{X: center.X - w/2, Y: center.Y - height/2, W: w, H: height, Rotation: initial.Rotation}
}

func Rotate(frame Frame, pointer Point, snap bool) float64 {
	d := pointer.Sub(frame.Center())
	degrees := math.Atan2(d.Y, d.X)*180/math.Pi + 90
	step := 1.0
	if snap {
		step = 15
	}
	return math.Mod(math.Round(degrees/step)*step+360, 360)
}
