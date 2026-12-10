package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/store"
)

func TestPPTCustomTextBoxDropdown(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	openCustom := func() {
		click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.textBox"))
		n, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T("slides.dropdown.textbox.custom"))
		if !ok {
			t.Fatal("custom text box submenu missing")
		}
		d.Move(center(n.Bounds))
		d.Settle()
	}
	openCustom()
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.textbox.add"))
	click(t, d, a11y.RoleTextbox, i18n.T("slides.dropdown.textbox.name"))
	d.Type("Callout")
	click(t, d, a11y.RoleTextbox, i18n.T("ribbon.toolbar.text"))
	d.Type("Reusable text")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	presets, warnings := store.Open(s.st.DataDir())
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	values, err := presets.PPTTextBoxPresets()
	if err != nil || len(values) != 1 || values[0].Text != "Reusable text" {
		t.Fatalf("presets = %v, error = %v", values, err)
	}
	openCustom()
	click(t, d, a11y.RoleMenuItem, "Callout")
	path := filepath.Join(t.TempDir(), "textbox.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range pptx.ShapeText(deck.Slides[v.index].Shapes) {
		if text == "Reusable text" {
			return
		}
	}
	t.Fatal("inserted preset text did not round-trip")
}
