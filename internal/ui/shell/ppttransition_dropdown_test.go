package shell

import (
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestPPTTransitionPreviewDropdown(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.transitions"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.preview"))
	click(t, d, a11y.RoleMenuItemRadio, i18n.T("slides.dropdown.autoPreview"))
	v.anim.transition = time.Time{}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.fade"))
	if !v.anim.transition.IsZero() || v.current().Transition.Kind != "fade" {
		t.Fatal("choosing a transition should change the slide with automatic preview off")
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.preview"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.previewTransition"))
	if v.anim.transition.IsZero() {
		t.Fatal("manual preview did not start")
	}
}
