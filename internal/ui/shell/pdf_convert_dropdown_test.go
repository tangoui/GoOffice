package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
)

func TestPDFConversionSignatureDropdown(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "转换")
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "签名"))
	assertPDFMenuOrder(t, d, "新建签名")
	click(t, d, a11y.RoleMenuItem, "新建签名")
	if !s.activePDF().signature.open {
		t.Fatal("new signature dialog did not open")
	}
}
