package docx

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"testing"
)

func TestImageCropRoundTrip(t *testing.T) {
	d := New()
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 200, 120))); err != nil {
		t.Fatal(err)
	}
	crop := [4]int{15000, 12000, 10000, 8000}
	im := &Image{RelID: d.AddImage(pngData.Bytes(), "png"), WidthEMU: 1270000, HeightEMU: 900000, Crop: crop}
	d.ReplaceBlocks(0, len(d.Body), []Block{&Paragraph{Inlines: []Inline{im}}})
	file := filepath.Join(t.TempDir(), "crop.docx")
	if err := d.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	out, err := Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	got := out.Body[0].(*Paragraph).Inlines[0].(*Image)
	if got.Crop != crop || !bytes.Equal(out.ImageData(got), pngData.Bytes()) {
		t.Fatalf("crop = %v, original image changed = %v", got.Crop, !bytes.Equal(out.ImageData(got), pngData.Bytes()))
	}
}
