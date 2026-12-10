package shell

import (
	"testing"

	"onepage-office/internal/core/kind"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

// At 100% the pages fit the window, so the page area must not scroll
// sideways (it used to be the 1 px dividers wider than its viewport).
func TestWordPagesDoNotScrollHorizontallyWhenTheyFit(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	if v == nil {
		t.Fatal("no active document")
	}
	at := geom.Pt(700, 600)
	d.Move(at)
	for range 3 {
		d.Inject(input.Scroll{Pos: at, DX: 200})
		d.Settle()
	}
	if v.scrollX != 0 {
		t.Fatalf("pages scrolled sideways by %v px at 100%%", v.scrollX)
	}
}
