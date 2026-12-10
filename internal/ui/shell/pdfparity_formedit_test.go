package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
)

func TestPDFParityEditRotatedFormDate(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("rotated")})
	d := driverFor(s)
	v := s.activePDF()
	v.Jump(1, 0, false)
	d.Settle()
	click(t, d, a11y.RoleTab, "表单编辑")
	click(t, d, a11y.RoleButton, "添加域")
	d.Drag(geom.Pt(560, 360), geom.Pt(750, 395))
	d.Settle()
	click(t, d, a11y.RoleTextbox, "域名称")
	d.Type("Due")
	click(t, d, a11y.RoleCombobox, "域类型")
	click(t, d, a11y.RoleOption, "日期域")
	if dir := os.Getenv("ONEPAGE_PDF_RIBBON_CAPTURE"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := d.SavePNG(filepath.Join(dir, "12-form-date.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(t, d, a11y.RoleButton, "确定")
	if v.formEditor.open {
		t.Fatalf("date creation error = %q", v.formEditor.err)
	}
	click(t, d, a11y.RoleButton, "字体")
	click(t, d, a11y.RoleTextbox, "字号")
	d.Key(input.KeyA, input.ModCtrl|input.ModMeta)
	d.Type("16")
	click(t, d, a11y.RoleButton, "确定")
	if v.formEditor.open {
		t.Fatalf("style error = %q", v.formEditor.err)
	}
	click(t, d, a11y.RoleTab, "编辑")
	click(t, d, a11y.RoleButton, "填写表单")
	click(t, d, a11y.RoleTextbox, "Due")
	d.Type("2026-12-10")
	click(t, d, a11y.RoleButton, "确定")
	path := filepath.Join(t.TempDir(), "date.pdf")
	if err := v.Session.WriteCopy(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := eng.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	form, err := engine.ReadFillableForm(t.Context(), doc)
	if err != nil || len(form.Forms) != 1 || len(form.Forms[0].DateFields) != 1 || form.Forms[0].DateFields[0].Value != "2026-12-10" {
		t.Fatalf("reopened form = %+v, %v", form, err)
	}
	fields, err := engine.PDFFields(t.Context(), doc, 1)
	if err != nil || len(fields) != 1 || fields[0].Style.Size != 16 || doc.PageRotation(1) != 90 {
		t.Fatalf("reopened widgets = %+v, rotation=%d, err=%v", fields, doc.PageRotation(1), err)
	}
}
