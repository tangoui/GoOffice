package shell

import (
	"math"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

// The opaque page overwrites the interior of its own shadow. Keep a pixel
// inside each edge for fractional coverage and clip on device-pixel boundaries.
func paintExposedPaperShadow(l *paint.List, page geom.Rect, size geom.Size, scale, radius float32, shadows []paint.Shadow) {
	left := max(0, float32(math.Ceil(float64(page.X*scale)))+1)
	top := max(0, float32(math.Ceil(float64(page.Y*scale)))+1)
	width := float32(math.Ceil(float64(size.W * scale)))
	height := float32(math.Ceil(float64(size.H * scale)))
	right := min(width, float32(math.Floor(float64(page.Right()*scale)))-1)
	bottom := min(height, float32(math.Floor(float64(page.Bottom()*scale)))-1)
	if right <= left || bottom <= top {
		l.Shadows(page, geom.Rad(radius), shadows)
		return
	}
	for _, strip := range [...]geom.Rect{
		geom.R(0, 0, width, top),
		geom.R(0, bottom, width, height-bottom),
		geom.R(0, top, left, bottom-top),
		geom.R(right, top, width-right, bottom-top),
	} {
		if strip.Empty() {
			continue
		}
		l.Clip(geom.R(strip.X/scale, strip.Y/scale, strip.W/scale, strip.H/scale), geom.Rad(0))
		l.Shadows(page, geom.Rad(radius), shadows)
		l.Pop()
	}
}
