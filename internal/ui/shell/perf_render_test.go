package shell

import (
	"bytes"
	"image/color"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestPaperShadowMatchesFullComposite(t *testing.T) {
	size := geom.Size{W: 320, H: 240}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, rect := range []geom.Rect{geom.R(40, 50, 240, 150), geom.R(40.3, -20.7, 240.4, 220.6), geom.R(-60, 50, 400, 240)} {
			for _, radius := range []float32{0, 2} {
				old := &paint.List{Background: color.NRGBA{R: 210, G: 217, B: 220, A: 255}}
				next := &paint.List{Background: old.Background}
				old.Shadows(rect, geom.Rad(radius), paperShadow())
				paintExposedPaperShadow(next, rect, size, scale, radius, paperShadow())
				paper := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
				old.Fill(rect, geom.Rad(0), paper)
				next.Fill(rect, geom.Rad(0), paper)
				a, b := paint.NewCPU(), paint.NewCPU()
				if err := a.Render(old, size, scale); err != nil {
					t.Fatal(err)
				}
				if err := b.Render(next, size, scale); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(a.Image().Pix, b.Image().Pix) {
					t.Fatalf("pixels differ for scale %v, page %+v, shadow radius %v", scale, rect, radius)
				}
			}
		}
	}
}

func TestPDFZoomDoesNotUseScrollDebounce(t *testing.T) {
	if got := pdfImageDelay(100, 110); got >= 45*time.Millisecond {
		t.Fatalf("zoom render delayed %v", got)
	}
	if got := pdfImageDelay(100, 100); got != 45*time.Millisecond {
		t.Fatalf("scroll render delayed %v", got)
	}
}

func BenchmarkPaperShadow(b *testing.B) {
	size := geom.Size{W: 1400, H: 900}
	for _, paper := range []struct {
		name   string
		rect   geom.Rect
		radius float32
		layers []paint.Shadow
	}{
		{"word", geom.R(280, 124, 595, 842), 0, paperShadow()},
		{"slides", geom.R(320, 192, 880, 495), 2,
			[]paint.Shadow{{Y: 2, Blur: 6, Color: color.NRGBA{A: 38}}, {Y: 16, Blur: 40, Spread: -16, Color: color.NRGBA{A: 89}}}},
	} {
		for _, clipped := range []bool{false, true} {
			name := "full"
			if clipped {
				name = "clipped"
			}
			b.Run(paper.name+"/"+name, func(b *testing.B) {
				ops := &paint.List{}
				if clipped {
					paintExposedPaperShadow(ops, paper.rect, size, 1, paper.radius, paper.layers)
				} else {
					ops.Shadows(paper.rect, geom.Rad(paper.radius), paper.layers)
				}
				ops.Fill(paper.rect, geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
				cpu := paint.NewCPU()
				if err := cpu.Render(ops, size, 1); err != nil {
					b.Fatal(err)
				}
				for b.Loop() {
					if err := cpu.Render(ops, size, 1); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
