package shell

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTRibbonPaperMasters(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	v := testPresentation(t)
	tab.Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	cases := []struct {
		name, key, header, hex string
		master                 pptx.PaperMasterKind
		ink                    color.NRGBA
	}{
		{"handout", "handoutMaster", "Workbook handout", "F3EBCF", pptx.HandoutMaster, color.NRGBA{243, 235, 207, 255}},
		{"notes", "notesMaster", "Speaker notes", "DBEFF3", pptx.NotesMaster, color.NRGBA{219, 239, 243, 255}},
	}
	for _, item := range cases {
		click(t, d, a11y.RoleButton, i18n.T("slides.parity."+item.key))
		click(t, d, a11y.RoleTextbox, i18n.T("word.insert.header"))
		d.Type(item.header)
		click(t, d, a11y.RoleTextbox, i18n.T("m6d.backgroundHex"))
		d.Type(item.hex)
		click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
		if got := v.p.PaperMaster(item.master).Text("hdr"); got != item.header {
			t.Fatalf("%s header = %q", item.name, got)
		}
		if dir := os.Getenv("ONEPAGE_PPT_WPS_CAPTURE_DIR"); dir != "" {
			if err := d.SavePNG(filepath.Join(dir, item.name+"-master.png")); err != nil {
				t.Fatal(err)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "paper-masters.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range cases {
		if got := deck.PaperMaster(item.master).Text("hdr"); got != item.header {
			t.Fatalf("reopened %s header = %q", item.name, got)
		}
		frame := pptHandouts(newPPTDocument(deck), 3, item.master == pptx.NotesMaster)[0]
		cpu := paint.NewCPU()
		if err := cpu.Render(&frame.list, frame.size, 1); err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(cpu.Image().At(6, 6)); got != item.ink {
			t.Fatalf("printed %s background = %v, want %v", item.name, got, item.ink)
		}
	}
}
