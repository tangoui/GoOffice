package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTRibbonEquation(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	v := testPresentation(t)
	tab.Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.equation"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.insert.newEquation"))
	click(t, d, a11y.RoleTextbox, i18n.T("word.equation.linearInput"))
	d.Type(`x = \frac{1}{2}`)
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	if !ok || shape.Equation == nil || !tab.Dirty {
		t.Fatal("formula was not inserted")
	}
	if dir := os.Getenv("ONEPAGE_PPT_WPS_CAPTURE_DIR"); dir != "" {
		if err := d.SavePNG(filepath.Join(dir, "equation.png")); err != nil {
			t.Fatal(err)
		}
	}
	node, ok := d.A11yFind(a11y.RoleGroup, i18n.T("slides.stage.slideEditingArea"))
	if !ok {
		t.Fatal("slide editing area not found")
	}
	b := node.Bounds
	r, scale := v.stageRect(geom.R(b.X, b.Y, b.W, b.H), tab.Zoom)
	pos := pptScreen(v.view().Frame(shape.ID).Center(), r, scale)
	d.Inject(input.Pointer{Kind: input.Move, Pos: pos})
	d.Inject(input.Pointer{Kind: input.Press, Pos: pos, Button: input.ButtonLeft, Clicks: 2})
	d.Inject(input.Pointer{Kind: input.Release, Pos: pos, Button: input.ButtonLeft, Clicks: 2})
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleDialog, i18n.T("ribbon.toolbar.equation")); !ok {
		t.Fatal("double-click did not open formula editor")
	}
	click(t, d, a11y.RoleButton, i18n.T("word.equation.radical"))
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	path := filepath.Join(t.TempDir(), "formula.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	shapes := deck.Slides[0].Shapes
	got := shapes[len(shapes)-1].(*pptx.SpShape)
	if got.Equation == nil || got.Equation.Linear() != `x = \frac{1}{2}\sqrt{x}` {
		t.Fatalf("reopened edited formula = %+v", got.Equation)
	}
	if dir := os.Getenv("ONEPAGE_PPT_WPS_FIXTURE_DIR"); dir != "" {
		if err := deck.Save(t.Context(), filepath.Join(dir, "equation.pptx")); err != nil {
			t.Fatal(err)
		}
	}
}
