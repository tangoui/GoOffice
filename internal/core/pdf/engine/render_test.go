package engine_test

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestRenderSize(t *testing.T) {
	img, err := open(t, "simple").Render(context.Background(), 0, 1.5, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(img.Bounds().Dx()-893)) > 1 || math.Abs(float64(img.Bounds().Dy()-1263)) > 1 {
		t.Errorf("size = %v", img.Bounds())
	}
}

func TestRenderHasInk(t *testing.T) {
	img, err := open(t, "simple").Render(context.Background(), 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	for y := 55; y < 90; y++ {
		for x := 65; x < 400; x++ {
			pixel := img.RGBAAt(x, y)
			if pixel.A == 255 && pixel.R < 192 {
				return
			}
		}
	}
	t.Fatal("no ink where the fixture text should appear")
}

func TestRenderPixelCap(t *testing.T) {
	doc := open(t, "big")
	ctx := context.Background()
	w, h := doc.PageSize(0)
	img, err := doc.Render(ctx, 0, 4, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	rw, rh := img.Bounds().Dx(), img.Bounds().Dy()
	if rw*rh > 64_000_000 || math.Abs(float64(rw)/float64(rh)-w/h) > 0.001 {
		t.Errorf("page %v × %v rendered at %d × %d", w, h, rw, rh)
	}
	img, err = doc.Render(ctx, 0, 4, engine.RenderOpt{MaxPixels: 9000})
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx()*img.Bounds().Dy() > 9000 {
		t.Errorf("custom pixel cap ignored: %v", img.Bounds())
	}
}

func TestRenderCancel(t *testing.T) {
	doc := open(t, "simple")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := doc.Render(ctx, 0, 1, engine.RenderOpt{}); !errors.Is(err, context.Canceled) {
		t.Errorf("Render = %v, want context.Canceled", err)
	}
}

func TestRenderBackgroundAndImageOwnership(t *testing.T) {
	doc := open(t, "simple")
	ctx := context.Background()
	opt := engine.RenderOpt{Background: color.NRGBA{R: 201, G: 77, B: 22, A: 255}}
	render := func(opt engine.RenderOpt) *image.RGBA {
		t.Helper()
		img, err := doc.Render(ctx, 0, 1, opt)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	a := render(opt)
	a.SetRGBA(0, 0, color.RGBA{})
	b := render(opt)
	if got := b.RGBAAt(0, 0); got != (color.RGBA{R: 201, G: 77, B: 22, A: 255}) {
		t.Errorf("background = %v", got)
	}
	if got := render(engine.RenderOpt{}).RGBAAt(0, 0); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("default background = %v", got)
	}
}
