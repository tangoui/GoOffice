package shell

import (
	"bytes"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordInsertIconRoundTrip(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.icons"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.iconStar"))
	v := s.activeDocument()
	file := filepath.Join(t.TempDir(), "icon.docx")
	if err := v.editor.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	reopened, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	p := reopened.Body[0].(*docx.Paragraph)
	if len(p.Inlines) != 1 {
		t.Fatalf("document contains %d inlines", len(p.Inlines))
	}
	item, ok := p.Inlines[0].(*docx.Image)
	if !ok || item.WidthEMU != 36*12700 || item.HeightEMU != item.WidthEMU {
		t.Fatalf("unexpected icon image %+v", p.Inlines[0])
	}
	image, err := png.Decode(bytes.NewReader(reopened.ImageData(item)))
	if err != nil {
		t.Fatal(err)
	}
	bounds := image.Bounds()
	var colored int
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, alpha := image.At(x, y).RGBA(); alpha > 0 {
				colored++
			}
		}
	}
	if colored == 0 || colored == bounds.Dx()*bounds.Dy() {
		t.Fatal("stored icon has no visible strokes or transparent background")
	}
	if !v.editor.Undo() || len(v.editor.Document.Body[0].(*docx.Paragraph).Inlines) != 0 {
		t.Fatal("icon insertion did not participate in undo")
	}
}
