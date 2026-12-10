package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
)

func TestOCRToolOpensFromHome(t *testing.T) {
	s := newTestShell(t, kind.Home)
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "扫描件识别")
	s.addPDFToolFiles([]string{pdfFixture("simple")})
	d.Settle()
	if s.pdf.tools.mode != "ocr" || len(s.currentPDFToolFiles()) != 1 {
		t.Fatal("the OCR tool did not load the selected file")
	}
	if _, ok := d.A11yFind(a11y.RoleButton, "开始识别"); !ok {
		t.Fatal("the OCR tool did not offer recognition")
	}
}
