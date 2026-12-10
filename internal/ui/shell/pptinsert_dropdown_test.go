package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTInsertQRCodeDropdownRoundTrip(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	if _, visible := d.A11yFind(a11y.RoleButton, i18n.T("slides.dropdown.insert.moreObjects")); !visible {
		click(t, d, a11y.RoleButton, i18n.T("ribbonview.moreCommands"))
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.dropdown.insert.moreObjects"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.insert.qrcode"))
	click(t, d, a11y.RoleTextbox, i18n.T("ribbon.toolbar.text"))
	d.Type("https://example.org")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	pic, ok := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
	if !ok {
		t.Fatal("code was not inserted as a picture")
	}
	path := filepath.Join(t.TempDir(), "code.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, shape := range reopened.Slides[v.index].Shapes {
		if item, ok := shape.(*pptx.Pic); ok && item.ID == pic.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("code image did not round-trip")
	}
}
