package shell

import (
	"image"
	"testing"

	"onepage-office/internal/ui/pdfview"
)

func TestPDFClipKeepsNormalPageAcrossScroll(t *testing.T) {
	d := &pdfDocument{View: pdfview.View{ViewportW: 1280, ViewportH: 700, ScrollY: 550}}
	page := pdfview.PageBox{W: 600, H: 850}
	if clip := pdfPageClip(d, page, 1, image.Pt(600, 850)); !clip.Empty() {
		t.Fatalf("normal page replaced by a narrow clip %v", clip)
	}
	page.W, page.H = 2400, 2400
	if clip := pdfPageClip(d, page, 1, image.Pt(2400, 2400)); clip.Empty() {
		t.Fatal("large page raster did not use the viewport")
	}
}
