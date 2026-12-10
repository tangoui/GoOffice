package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
)

func TestPDFReceiptAssistantDropdown(t *testing.T) {
	s := openPDFParityFixture(t)
	s.pdf.print = func([]byte, int) error { return nil }
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "工具")
	click(t, d, a11y.RoleButton, "票据助手")
	assertPDFMenuOrder(t, d, "批量打印")
	click(t, d, a11y.RoleMenuItem, "批量打印")
	v := s.activePDF()
	if !v.ribbonBatch.open || v.ribbonBatch.mode != "batchPrint" {
		t.Fatal("batch printing did not open")
	}
}
