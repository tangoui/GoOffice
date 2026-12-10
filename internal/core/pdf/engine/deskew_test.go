package engine_test

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestDeskewProjection(t *testing.T) {
	for _, angle := range []float64{-8, -2.5, 0, 4, 12.5} {
		im := image.NewGray(image.Rect(0, 0, 380, 290))
		for i := range im.Pix {
			im.Pix[i] = 255
		}
		for row := 45; row < 245; row += 19 {
			for x := 35; x < 350-row%57; x++ {
				if (x+row)%13 >= 8 {
					continue
				}
				y := row + int(math.Round(math.Tan(angle*math.Pi/180)*float64(x-190)))
				for k := range 4 {
					im.SetGray(x, y+k, color.Gray{Y: 22})
				}
			}
		}
		got, err := engine.EstimateDeskew(t.Context(), im)
		if err != nil || math.Abs(got+angle) > .35 {
			t.Errorf("skew %v: correction %v, %v", angle, got, err)
		}
	}
}

func TestDeskewDifferentPagesAfterSave(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "simple")
	data, err := engine.ApplyDeskew(ctx, doc, []engine.DeskewPage{{Page: 0, Angle: 7}, {Page: 1, Angle: -5}})
	if err != nil {
		t.Fatal(err)
	}
	derived, err := engine.OpenDerived(ctx, doc, data)
	if err != nil {
		t.Fatal(err)
	}
	defer derived.Close()
	path := filepath.Join(t.TempDir(), "deskew.pdf")
	if err := derived.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for page, want := range []float64{-7, 5} {
		im, err := reopened.Render(ctx, page, 1.5, engine.RenderOpt{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := engine.EstimateDeskew(ctx, im)
		if err != nil || math.Abs(got-want) > 1 {
			t.Errorf("page %d: correction %v, want %v (%v)", page, got, want, err)
		}
	}
}
