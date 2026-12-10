package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/smartart"
)

func TestPPTRibbonSmartArtTemplates(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	v := newPPTDocument(pptx.New())
	tab.Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	for index, pattern := range smartart.Templates() {
		if index != 0 {
			v.p.AddSlide(v.p.Layouts[4], index)
			v.goTo(index, false)
			d.Settle()
		}
		click(t, d, a11y.RoleButton, i18n.T("slides.parity.smartArt"))
		click(t, d, a11y.RoleButton, i18n.T("slides.parity.smartArt."+string(pattern)))
		frame := v.view().Shape(v.view().Selected[0]).(*pptx.GraphicFrame)
		if frame.SmartArt.Template() != pattern {
			t.Fatalf("inserted layout = %q, wanted %q", frame.SmartArt.Template(), pattern)
		}
		node, ok := d.A11yFind(a11y.RoleGroup, i18n.T("slides.stage.slideEditingArea"))
		if !ok {
			t.Fatal("slide editing area not found")
		}
		b := node.Bounds
		r, scale := v.stageRect(geom.R(b.X, b.Y, b.W, b.H), tab.Zoom)
		at := pptScreen(v.view().Frame(frame.ID).Center(), r, scale)
		d.Inject(input.Pointer{Kind: input.Move, Pos: at})
		d.Inject(input.Pointer{Kind: input.Press, Pos: at, Button: input.ButtonLeft, Clicks: 2})
		d.Inject(input.Pointer{Kind: input.Release, Pos: at, Button: input.ButtonLeft, Clicks: 2})
		d.Settle()
		click(t, d, a11y.RoleButton, i18n.T("slides.parity.addSmartArtNode"))
		if len(v.smartArt.editor.values) != 4 {
			t.Fatal("add node did not add a fourth row")
		}
		click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.delete"))
		if len(v.smartArt.editor.values) != 3 {
			t.Fatal("delete node did not remove a row")
		}
		click(t, d, a11y.RoleTextbox, fmt.Sprintf(i18n.T("shell.smartart.text"), 1))
		d.Type("Edited")
		click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
		nodes := frame.SmartArt.Text()
		if len(nodes) != 3 || nodes[0].Value == i18n.T("slides.parity.smartArtNode") {
			t.Fatalf("edited %s nodes = %+v", pattern, nodes)
		}
		if dir := os.Getenv("ONEPAGE_PPT_WPS_CAPTURE_DIR"); dir != "" {
			if err := d.SavePNG(filepath.Join(dir, "smartart-"+string(pattern)+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "smartart.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for i, pattern := range smartart.Templates() {
		got := deck.Slides[i].Shapes[0].(*pptx.GraphicFrame).SmartArt
		if got.Template() != pattern || len(got.Text()) != 3 || got.Text()[0].Value == i18n.T("slides.parity.smartArtNode") {
			t.Fatalf("reopened %s nodes = %+v", pattern, got.Text())
		}
	}
	if dir := os.Getenv("ONEPAGE_PPT_WPS_FIXTURE_DIR"); dir != "" {
		if err := deck.Save(t.Context(), filepath.Join(dir, "smartart.pptx")); err != nil {
			t.Fatal(err)
		}
	}
}
