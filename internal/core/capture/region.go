// Package capture crops a desktop image and renders its annotations.
package capture

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
)

func Region(source image.Image, region image.Rectangle, marks []image.Rectangle) (*image.RGBA, error) {
	if source == nil {
		return nil, errors.New("capture: no source image")
	}
	region = region.Intersect(source.Bounds())
	if region.Empty() || int64(region.Dx())*int64(region.Dy()) > 50_000_000 {
		return nil, errors.New("capture: invalid region")
	}
	result := image.NewRGBA(image.Rect(0, 0, region.Dx(), region.Dy()))
	draw.Draw(result, result.Bounds(), source, region.Min, draw.Src)
	ink := image.NewUniform(color.NRGBA{R: 238, G: 66, B: 76, A: 255})
	for _, mark := range marks {
		r := mark.Sub(region.Min)
		for _, edge := range []image.Rectangle{
			image.Rect(r.Min.X, r.Min.Y, r.Max.X, min(r.Max.X, r.Min.Y+3)),
			image.Rect(r.Min.X, max(r.Min.Y, r.Max.Y-3), r.Max.X, r.Max.Y),
			image.Rect(r.Min.X, r.Min.Y, min(r.Max.X, r.Min.X+3), r.Max.Y),
			image.Rect(max(r.Min.X, r.Max.X-3), r.Min.Y, r.Max.X, r.Max.Y),
		} {
			draw.Draw(result, edge, ink, image.Point{}, draw.Over)
		}
	}
	return result, nil
}
