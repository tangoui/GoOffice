package shell

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
)

func TestPPTWindowTiles(t *testing.T) {
	for _, item := range []struct {
		area screen.Rect
		want []screen.Rect
	}{
		{screen.Rect{X: -1400, Y: 36, Width: 1400, Height: 860}, []screen.Rect{
			{X: -1400, Y: 36, Width: 700, Height: 860}, {X: -700, Y: 36, Width: 700, Height: 860},
		}},
		{screen.Rect{X: 1920, Y: -100, Width: 601, Height: 1201}, []screen.Rect{
			{X: 1920, Y: -100, Width: 601, Height: 600}, {X: 1920, Y: 500, Width: 601, Height: 601},
		}},
	} {
		if got := pptWindowTiles(item.area, 2); !slices.Equal(got, item.want) {
			t.Fatalf("tiles for %+v = %+v, want %+v", item.area, got, item.want)
		}
	}
}

func TestPPTRibbonWindows(t *testing.T) {
	first, second := newTestShell(t, kind.PPT), newTestShell(t, kind.Home)
	doc := first.ws.Active()
	v := testPresentation(t)
	doc.Payload, doc.Dirty = v, true
	first.pptWindows.open = func(shared *workspace.Doc) {
		if !second.ws.Share(shared) {
			t.Fatal("new window did not attach the shared document")
		}
	}
	arranged := false
	first.pptWindows.arrange = func(shared *workspace.Doc) { arranged = shared == doc }
	d := driverFor(first)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.newWindow"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.arrangeWindows"))
	if !arranged || second.ws.Active() != doc || second.activePPT() != v || doc.ViewCount() != 2 {
		t.Fatal("window commands did not use the shared presentation")
	}
	if dir := os.Getenv("ONEPAGE_PPT_WPS_CAPTURE_DIR"); dir != "" {
		if err := d.SavePNG(filepath.Join(dir, "windows.png")); err != nil {
			t.Fatal(err)
		}
	}
	second.activePPT().setNotes("Text edited in the second window")
	first.close(doc.ID)
	if first.closeOpen || doc.ViewCount() != 1 {
		t.Fatal("closing a shared view prompted for or closed the document")
	}
	if second.allowPPTWindowClose() || !second.closeOpen {
		t.Fatal("closing the last unsaved view did not prompt")
	}
	path := filepath.Join(t.TempDir(), "windows.pptx")
	second.pptSave.pick = func(string) (string, error) { return path, nil }
	later := driverFor(second)
	click(t, later, a11y.RoleButton, i18n.T("shell.commands.save"))
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.ViewCount() != 0 || doc.Dirty || deck.Slides[0].Notes != "Text edited in the second window" {
		t.Fatal("the last view did not save the current presentation")
	}
}
