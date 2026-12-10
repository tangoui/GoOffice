package shell

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestPPTDesignBackgroundDropdown(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.design"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.background"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.design.fill"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.blue"))
	if got := color.NRGBAModel.Convert(renderPPTBackground(v).At(0, 0)); got != (color.NRGBA{R: 30, G: 79, B: 216, A: 255}) {
		t.Fatalf("exported background pixel = %v", got)
	}
}
