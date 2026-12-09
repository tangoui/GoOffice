package shell

import (
	"image/color"
	"math"
	"sync"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

// brandLogoLayer is one shape of icon.svg (100-unit box).
type brandLogoLayer struct {
	path  *paint.Path
	color color.NRGBA
}

// brandLogoLayers redraws icon.svg (stacked document sheets) as paths so the
// home sidebar shows the same mark as the app icon.
var brandLogoLayers = sync.OnceValue(func() []brandLogoLayer {
	sheet := "M36 22h28a6 6 0 0 1 6 6v40a6 6 0 0 1-6 6H36a6 6 0 0 1-6-6V28a6 6 0 0 1 6-6z"
	page := "M36 22h22l12 12v34a6 6 0 0 1-6 6H36a6 6 0 0 1-6-6V28a6 6 0 0 1 6-6z"
	fold := "M58 22v8a4 4 0 0 0 4 4h8z"
	lines := "M39 44h20a2 2 0 0 1 0 4H39a2 2 0 0 1 0-4zM39 53h20a2 2 0 0 1 0 4H39a2 2 0 0 1 0-4zM39 62h11a2 2 0 0 1 0 4H39a2 2 0 0 1 0-4z"
	at := func(deg float64) geom.Affine {
		return geom.Translate(0, -2).Mul(geom.RotateAround(deg*math.Pi/180, geom.Pt(50, 84)))
	}
	layer := func(d string, deg float64, hex uint32, alpha uint8) brandLogoLayer {
		c := color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: alpha}
		return brandLogoLayer{path: paint.MustSVGPath(d).Transform(at(deg)), color: c}
	}
	return []brandLogoLayer{
		layer(sheet, -24, 0xe5484d, 255),
		layer(sheet, -9, 0xf08a24, 255),
		layer(sheet, 6, 0x18a058, 255),
		layer(page, 20, 0x2f6bff, 255),
		layer(fold, 20, 0x9db8ff, 255),
		layer(lines, 20, 0xffffff, 235),
	}
})

// paintBrandLogo draws the app mark into r on a rounded light tile.
func paintBrandLogo(l *paint.List, r geom.Rect, radius float32) {
	size := min(r.W, r.H)
	box := geom.Rect{X: r.X + (r.W-size)/2, Y: r.Y + (r.H-size)/2, W: size, H: size}
	l.Path(paint.NewPath().RRect(box, geom.Rad(radius)), color.NRGBA{R: 0xec, G: 0xef, B: 0xfa, A: 0xff})
	l.Transform(geom.Translate(box.X, box.Y).Mul(geom.Scale(size/100, size/100)))
	defer l.Pop()
	for _, layer := range brandLogoLayers() {
		l.Path(layer.path, layer.color)
	}
}
