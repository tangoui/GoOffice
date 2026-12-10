package shell

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
)

type parityOCRRecognizer func(context.Context, image.Image, string) ([]engine.TextOverlay, error)

func (f parityOCRRecognizer) Recognize(ctx context.Context, im image.Image, lang string) ([]engine.TextOverlay, error) {
	return f(ctx, im, lang)
}

func TestPDFParityOCRCurrentDocumentAndSelection(t *testing.T) {
	s := openPDFParityFixture(t)
	v := s.activePDF()
	s.applyPDFPageOp(v, v.Session.InsertBlank(0))
	var inputs []image.Rectangle
	s.pdf.ocrRecognizer = func(context.Context, string) (ocr.Recognizer, error) {
		return parityOCRRecognizer(func(_ context.Context, im image.Image, _ string) ([]engine.TextOverlay, error) {
			inputs = append(inputs, im.Bounds())
			return []engine.TextOverlay{{Text: "Recognized content", Bounds: engine.Rect{
				Min: engine.Point{X: 30, Y: 35}, Max: engine.Point{X: 300, Y: 60},
			}}}, nil
		}), nil
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "转换")
	click(t, d, a11y.RoleButton, "双层 PDF")
	click(t, d, a11y.RoleButton, "开始识别")
	if v.pictureOCR.open || len(inputs) != 1 {
		t.Fatalf("current PDF OCR = %+v, recognition inputs = %v", v.pictureOCR, inputs)
	}
	out := filepath.Join(t.TempDir(), "searchable.pdf")
	if err := v.Session.WriteCopy(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := eng.Open(t.Context(), out, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	text, err := reopened.Text(t.Context(), 0)
	if err != nil || !strings.Contains(strings.Join(strings.Fields(string(text.Runes)), " "), "Recognized content") {
		t.Fatalf("searchable layer = %q, %v", string(text.Runes), err)
	}
	click(t, d, a11y.RoleButton, "图片转文字")
	click(t, d, a11y.RoleButton, "框选页面区域")
	d.Drag(geom.Pt(530, 325), geom.Pt(790, 470))
	d.Settle()
	if !v.pictureOCR.open || len(inputs) != 2 || inputs[1].Dx() >= inputs[0].Dx() || inputs[1].Dy() >= inputs[0].Dy() {
		t.Fatalf("region OCR = %+v, recognition inputs = %v", v.pictureOCR, inputs)
	}
	click(t, d, a11y.RoleButton, "复制")
	if d.Clipboard() != "Recognized content" {
		t.Fatalf("clipboard = %q", d.Clipboard())
	}
	if dir := os.Getenv("ONEPAGE_PDF_RIBBON_CAPTURE"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := d.SavePNG(filepath.Join(dir, "15-region-ocr.png")); err != nil {
			t.Fatal(err)
		}
	}
}
