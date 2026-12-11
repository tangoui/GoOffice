package shell

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestPPTThumbnailRasterMatchesUncachedWhileScrolling(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 176, 99))
	for y := range 99 {
		for x := range 176 {
			src.SetRGBA(x, y, color.RGBA{R: byte(x), G: byte(y), B: byte(x + y), A: 255})
		}
	}
	for _, scale := range []float32{1, 2} {
		var cache pptThumbRasters
		for _, y := range []float32{67.3125, 52.3125, -4.6875} {
			r := geom.R(34.125, y, 150, 84.375)
			base := &paint.List{Background: color.NRGBA{R: 25, G: 76, B: 110, A: 255}}
			base.DrawImage(src, r, geom.Rad(2))
			cached := &paint.List{Background: base.Background}
			cache.draw(cached, src, r, scale, base.Background)
			a, b := paint.NewCPU(), paint.NewCPU()
			size := geom.Size{W: 250, H: 180}
			if err := a.Render(base, size, scale); err != nil {
				t.Fatal(err)
			}
			if err := b.Render(cached, size, scale); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(a.Image().Pix, b.Image().Pix) {
				for y := 0; y < a.Image().Rect.Dy(); y++ {
					for x := 0; x < a.Image().Rect.Dx(); x++ {
						want, got := a.Image().RGBAAt(x, y), b.Image().RGBAAt(x, y)
						if got != want {
							t.Fatalf("thumbnail pixel (%d,%d) changed at scale %g: %v != %v", x, y, scale, got, want)
						}
					}
				}
			}
		}
		if len(cache) != 1 {
			t.Fatalf("scroll should reuse one sample, cached %d", len(cache))
		}
	}
}

func TestPPTImageRasterMatchesUncached(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 180))
	for y := range 180 {
		for x := range 300 {
			src.SetRGBA(x, y, color.RGBA{R: byte(x*y + y), G: byte(y*23 + x), B: byte(x*x + y*y), A: 255})
		}
	}
	for _, scale := range []float32{1, 2} {
		base := paint.List{Background: color.NRGBA{R: 25, G: 76, B: 110, A: 255}}
		base.Transform(geom.Translate(27.3, 15.8))
		base.DrawImage(src, geom.R(0, 0, 160.3, 105.6), geom.Rad(0))
		base.Pop()
		cached := base
		var cache pptImageRaster
		cache.replace(&cached, 0, scale)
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

func TestPPTImageRasterReusesPreviousZoom(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 180))
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 255
	}
	var cache pptImageRaster
	rasterAt := func(width float32) image.Image {
		t.Helper()
		var list paint.List
		list.DrawImage(src, geom.R(13.25, 23.5, width, 112.5), geom.Rad(0))
		cache.replace(&list, 0, 1)
		for _, op := range list.Ops {
			if img, ok := op.(paint.Image); ok && img.Img != src {
				return img.Img
			}
		}
		t.Fatal("picture did not use a cached raster")
		return nil
	}
	first := rasterAt(167.25)
	rasterAt(197.75)
	if got := rasterAt(167.25); got != first {
		t.Fatal("returning to the previous zoom resampled the picture")
	}
}
