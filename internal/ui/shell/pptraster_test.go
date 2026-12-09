package shell

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestPPTImageRasterMatchesUncached(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 180))
	for y := range 180 {
		for x := range 300 {
			src.SetRGBA(x, y, color.RGBA{R: byte(x), G: byte(y), B: byte(x + y), A: 255})
		}
	}
	for _, scale := range []float32{1, 2} {
		base := paint.List{Background: color.NRGBA{R: 25, G: 76, B: 110, A: 255}}
		base.Transform(geom.Translate(27.3, 15.8))
		base.DrawImage(src, geom.R(0, 0, 160.3, 105.6), geom.Rad(0))
		base.Pop()
		cached := base
		var cache pptImageRaster
		cache.replace(&cached, 0, scale, nil)
		if len(cached.Ops) == len(base.Ops) {
			t.Fatal("image did not use cached raster")
		}
		a, b := paint.NewCPU(), paint.NewCPU()
		size := geom.Size{W: 240, H: 180}
		if err := a.Render(&base, size, scale); err != nil {
			t.Fatal(err)
		}
		if err := b.Render(&cached, size, scale); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Image().Pix, b.Image().Pix) {
			t.Fatalf("cached raster changed pixels at %.1f scale", scale)
		}
	}
}
