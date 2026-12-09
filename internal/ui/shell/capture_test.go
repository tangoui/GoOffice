package shell

import (
	"context"
	"image"
	"image/color"
	"testing"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/ooxml/docx"
)

func TestCaptureRegionInsert(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	s.ws.Active().Payload = newWordDocument()
	s.capture.source = func(context.Context) (image.Image, error) {
		img := image.NewRGBA(image.Rect(-5, -2, 35, 28))
		img.SetRGBA(3, 4, color.RGBA{B: 255, A: 255})
		return img, nil
	}
	s.openCapture()
	s.capture.region = image.Rect(3, 4, 20, 15)
	if err := s.insertCapture(); err != nil {
		t.Fatal(err)
	}
	v := s.activeDocument()
	var picture *docx.Image
	for _, block := range v.editor.Document.Body {
		if p, ok := block.(*docx.Paragraph); ok {
			for _, inline := range p.Inlines {
				if im, ok := inline.(*docx.Image); ok {
					picture = im
				}
			}
		}
	}
	if picture == nil || picture.HeightEMU != picture.WidthEMU*11/17 {
		t.Fatalf("inserted picture = %+v", picture)
	}
}

func TestCaptureRegionInsertPDF(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	if !s.pdfEditable() {
		t.Fatal("expected an editable PDF")
	}
	s.capture.snapshot = image.NewRGBA(image.Rect(0, 0, 30, 20))
	s.capture.region = image.Rect(4, 1, 28, 18)
	if err := s.insertCapture(); err != nil {
		t.Fatal(err)
	}
	v := s.activePDF()
	if len(v.annotations) != 1 || v.annotations[0].Type != "image" {
		t.Fatalf("expected one picture annotation, got %v", v.annotations)
	}
}
