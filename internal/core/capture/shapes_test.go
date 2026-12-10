package capture

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestShapedCaptureMasksPixels(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 24, 24))
	draw.Draw(source, source.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for _, shape := range []string{"ellipse", "rounded", "polygon"} {
		t.Run(shape, func(t *testing.T) {
			vertices := []image.Point{{X: 4, Y: 4}, {X: 20, Y: 4}, {X: 12, Y: 20}}
			result, err := ShapedRegion(source, source.Bounds(), nil, shape, vertices)
			if err != nil {
				t.Fatal(err)
			}
			if got := result.RGBAAt(result.Bounds().Dx()/2, result.Bounds().Dy()/2).A; got != 255 {
				t.Fatalf("center alpha = %d", got)
			}
			if got := result.RGBAAt(result.Bounds().Dx()-1, result.Bounds().Dy()-1).A; got != 0 {
				t.Fatalf("corner alpha = %d", got)
			}
		})
	}
}
