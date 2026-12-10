package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTAnimationDeleteDropdown(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.insertText("Animation", false)
	effect := pptx.Effect{Shape: v.view().Selected[0], Kind: "entr", Preset: "1", DurMs: 500}
	v.current().Timing = &pptx.Timing{Effects: []pptx.Effect{effect}}
	v.p.Slides[1].Timing = &pptx.Timing{Effects: []pptx.Effect{effect}}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.animations"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.removeAnimation"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.animation.slide"))
	if v.current().Timing != nil || v.p.Slides[1].Timing == nil {
		t.Fatal("current slide deletion used the wrong scope")
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.removeAnimation"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.animation.deck"))
	path := filepath.Join(t.TempDir(), "animations.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for _, slide := range reopened.Slides {
		if slide.Timing != nil {
			t.Fatal("save restored deleted animations")
		}
	}
}
