package fidelity

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// PageSimilarity weights differences by ink rather than by page area, so
// white margins cannot hide missing or mispositioned content. Pages are
// compared from the top left and keep their individual aspect ratios.
func PageSimilarity(a, b image.Image) float64 {
	const side = 256
	page := func(src image.Image) *image.RGBA {
		out := image.NewRGBA(image.Rect(0, 0, side, side))
		draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		bounds := src.Bounds()
		dx, dy := bounds.Dx(), bounds.Dy()
		scale := float64(side) / float64(max(dx, dy, 1))
		dst := image.Rect(0, 0, int(math.Round(float64(dx)*scale)), int(math.Round(float64(dy)*scale)))
		draw.BiLinear.Scale(out, dst, src, bounds, draw.Over, nil)
		return out
	}
	left, right := page(a), page(b)
	diff, ink := 0, 0
	for i, v := range left.Pix {
		if i%4 == 3 {
			continue
		}
		l, r := int(v), int(right.Pix[i])
		diff += max(l, r) - min(l, r)
		ink += 255 - min(l, r)
	}
	if ink == 0 {
		return 1
	}
	return 1 - float64(diff)/float64(ink)
}
