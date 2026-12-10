package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTShowDropdowns(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.slideShow"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.setUpSlideShow"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.show.manual"))
	path := filepath.Join(t.TempDir(), "manual.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if deck.UseShowTimings() {
		t.Fatal("manual show timing did not round-trip")
	}
	v.goTo(1, false)
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.rehearseTimings"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.show.rehearseCurrent"))
	if v.show == nil || len(v.show.state.Slides) != 1 || v.show.state.Slides[0] != v.current() || v.show.media.mode != pptShowRehearsal {
		t.Fatal("rehearsal did not start on just the current slide")
	}
}
