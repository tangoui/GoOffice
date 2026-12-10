package sheet

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestSheetBackgroundAndWatermarkRoundTrip(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	var data bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 20, 24))
	img.SetNRGBA(5, 7, color.NRGBA{R: 30, G: 61, B: 94, A: 200})
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	mustDo(t, book, SetSheetBackground{Sheet: "Sheet1", Data: data.Bytes(), Watermark: true})
	copy := reopenAdvancedWorkbook(t, book)
	ws := copy.ActiveSheet()
	if bg := ws.Background(); bg == nil || bg.Bounds() != img.Bounds() || !copy.SheetHasWatermark(ws.Name()) {
		t.Fatal("watermark background did not persist")
	}
	mustDo(t, copy, SetSheetBackground{Sheet: ws.Name(), Watermark: true})
	if ws.Background() != nil || copy.SheetHasWatermark(ws.Name()) {
		t.Fatal("removing watermark left the image in the worksheet")
	}
	if !copy.Undo() || ws.Background() == nil {
		t.Fatal("undo did not restore the background")
	}
}
