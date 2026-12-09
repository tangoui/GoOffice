package slideview

import "math"

type Guide struct {
	At      float64
	Spacing bool
}

type Guides struct {
	X, Y   *Guide
	DX, DY float64
}

func Snap(moving Frame, others []Frame, w, h float64) Guides {
	moving = moving.Bounds()
	x, y := make([]interval, 0, len(others)), make([]interval, 0, len(others))
	for _, f := range others {
		f = f.Bounds()
		x = append(x, interval{f.X, f.X + f.W})
		y = append(y, interval{f.Y, f.Y + f.H})
	}
	gx, dx := axisSnap(interval{moving.X, moving.X + moving.W}, x, w)
	gy, dy := axisSnap(interval{moving.Y, moving.Y + moving.H}, y, h)
	return Guides{X: gx, Y: gy, DX: dx, DY: dy}
}

type interval struct{ start, end float64 }

func (in interval) anchors() [3]float64 { return [3]float64{in.start, (in.start + in.end) / 2, in.end} }

func axisSnap(moving interval, others []interval, size float64) (*Guide, float64) {
	var best *Guide
	delta := size * .009
	candidate := func(at, from float64, spacing bool) {
		if math.Abs(at-from) < math.Abs(delta) {
			best, delta = &Guide{At: at, Spacing: spacing}, at-from
		}
	}
	align := func(anchors [3]float64) {
		for _, at := range anchors {
			for _, from := range moving.anchors() {
				candidate(at, from, false)
			}
		}
	}
	align([3]float64{0, size / 2, size})
	for _, other := range others {
		align(other.anchors())
	}
	for _, a := range others {
		for _, b := range others {
			gap := b.start - a.end
			if gap <= 0 {
				continue
			}
			candidate(b.end+gap, moving.start, true)
			candidate(a.start-gap, moving.end, true)
			if gap > moving.end-moving.start {
				candidate((a.end+b.start)/2, (moving.start+moving.end)/2, true)
			}
		}
	}
	if best == nil {
		return nil, 0
	}
	return best, delta
}
