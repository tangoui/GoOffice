package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
)

func TestPDFPathAndCorrectionDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "编辑")
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "修正液"))
	assertPDFMenuOrder(t, d, "其他颜色", "吸管", "线条修正液", "矩形修正液")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "路径")
	assertPDFMenuOrder(t, d, "直线", "矩形", "圆角矩形", "椭圆")
	click(t, d, a11y.RoleMenuItem, "圆角矩形")
	v := s.activePDF()
	s.finishPDFGesture(v, &pdfGesture{
		tool: pdfTool(v), start: engine.Point{X: 70, Y: 160}, end: engine.Point{X: 210, Y: 260},
	})
	if !v.Session.Dirty() {
		t.Fatal("the selected drawing tool did not write native path content")
	}
}
