package shell

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"runtime"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestPDFBitmapStripsMatchOriginalPixels(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 160, 212))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for y := 5; y < 190; y += 20 {
		draw.Draw(img, image.Rect(20, y, 120, y+7), image.NewUniform(color.RGBA{R: 45, G: 92, B: 111, A: 255}), image.Point{}, draw.Src)
		img.SetRGBA(121, y, color.RGBA{R: 246, G: 248, B: 250, A: 255})
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		list := func() *paint.List {
			out := &paint.List{Background: color.NRGBA{R: 132, G: 120, B: 98, A: 255}}
			out.Clip(geom.R(15, 20, 127, 90), geom.Rad(0))
			return out
		}
		for _, height := range []float32{212 / scale, 225 / scale, 171.3 / scale} {
			r := geom.R(11.23, 30.7, 133.1/scale, height)
			a, b := list(), list()
			drawPDFBitmap(a, img, r, scale)
			drawPDFBitmapStrips(b, img, newPDFBitmapStrips(img), r, scale)
			wantClips := runtime.GOOS != "windows" && (scale == 1 || scale == 2)
			if clipped := len(b.Ops) > len(a.Ops); clipped != wantClips {
				t.Fatalf("clipped drawing at scale %v: got %t, want %t", scale, clipped, wantClips)
			}
			size := geom.Size{W: 200, H: 200}
			old, next := paint.NewCPU(), paint.NewCPU()
			if err := old.Render(a, size, scale); err != nil {
				t.Fatal(err)
			}
			if err := next.Render(b, size, scale); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(old.Image().Pix, next.Image().Pix) {
				t.Fatalf("pixel difference at scale %v, page height %v", scale, height)
			}
		}
	}
}
