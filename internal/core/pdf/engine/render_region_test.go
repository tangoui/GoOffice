package engine_test

import (
	"bytes"
	"image"
	"image/draw"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestRenderPixelClipMatchesPage(t *testing.T) {
	for _, fixture := range []string{"simple", "rotated", "annots"} {
		t.Run(fixture, func(t *testing.T) {
			doc := open(t, fixture)
			opt := engine.RenderOpt{Annotations: true, PixelSize: image.Pt(1501, 1907)}
			full, err := doc.Render(t.Context(), 0, 2, opt)
			if err != nil {
				t.Fatal(err)
			}
			clip := image.Rect(11, 24, 871, 719)
			want := image.NewRGBA(image.Rectangle{Max: clip.Size()})
			draw.Draw(want, want.Bounds(), full, clip.Min, draw.Src)
			opt.PixelClip, opt.MaxPixels = clip, clip.Dx()*clip.Dy()
			got, err := doc.Render(t.Context(), 0, 2, opt)
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != want.Bounds() || !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("region %v (%v) differs from full-page crop", clip, got.Bounds())
			}
		})
	}
}
