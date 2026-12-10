package engine_test

import (
	"image/color"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestPDFGraphicRoundTrip(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "simple")
	graphic := engine.Graphic{
		Shape: "line", Width: 8, RoundCap: true,
		From: engine.Point{X: 40, Y: 170}, To: engine.Point{X: 200, Y: 170},
		Color: color.NRGBA{R: 210, G: 31, B: 29, A: 255},
	}
	data, err := engine.AddPDFGraphic(ctx, doc, 0, graphic)
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine.OpenDerived(ctx, doc, data)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	bitmap, err := out.Render(ctx, 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	got := color.NRGBAModel.Convert(bitmap.At(120, 170)).(color.NRGBA)
	if got != graphic.Color {
		t.Fatalf("stroke pixel = %v, want %v", got, graphic.Color)
	}
}
