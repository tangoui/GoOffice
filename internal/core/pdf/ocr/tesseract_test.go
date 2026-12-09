package ocr

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func TestWASMTesseract(t *testing.T) {
	dir := os.Getenv("GOOFFICE_TEST_OCR_MODELS")
	if dir == "" {
		t.Skip("set GOOFFICE_TEST_OCR_MODELS to the verified local model directory")
	}
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 45, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	im := image.NewRGBA(image.Rect(0, 0, 800, 180))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	d := font.Drawer{Dst: im, Src: image.NewUniform(color.Black), Face: face, Dot: fixed.P(40, 90)}
	d.DrawString("GoOffice budget report")
	ocr := Tesseract{Models: NewModels(dir)}
	lines, err := ocr.Recognize(t.Context(), im, "eng")
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for _, l := range lines {
		values = append(values, l.Text)
	}
	if got := strings.Join(values, "\n"); !strings.Contains(strings.ToLower(got), "budget report") {
		t.Fatalf("OCR text = %q", got)
	}
}
