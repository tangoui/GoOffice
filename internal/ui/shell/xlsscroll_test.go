package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestXLSScrollbarsPanTheGrid(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	grid, ok := d.A11yFind(a11y.RoleGrid, i18n.T("sheet.grid.worksheetGrid"))
	if !ok {
		t.Fatal("grid missing")
	}
	_, v := s.activeXLS().current()
	b := grid.Bounds
	r := geom.R(b.X, b.Y, b.W, b.H)
	vbar := r.Right() + xlsBarSize/2
	hbar := r.Bottom() + xlsBarSize/2

	// A click on the track below the thumb pages down one screen.
	d.Click(geom.Pt(vbar, r.Bottom()-20))
	if v.ScrollRow == 0 {
		t.Fatal("vertical track click did not page")
	}
	paged := v.ScrollRow

	// Dragging the thumb back to the top returns to row 1.
	_, visible, total := xlsBarModel(s.activeXLS().book.ActiveSheet(), v, true)
	pos, size := xlsThumb(r.H+xlsBarSize-4, v.ScrollRow, visible, total)
	thumb := geom.Pt(vbar, r.Y+2+pos+size/2)
	d.Drag(thumb, geom.Pt(vbar, r.Y-200))
	if v.ScrollRow != 0 || v.bar != nil {
		t.Fatalf("thumb drag ended at row %d (paged to %d), drag state %+v", v.ScrollRow, paged, v.bar)
	}

	// The horizontal bar pans columns.
	d.Click(geom.Pt(r.Right()-20, hbar))
	if v.ScrollCol == 0 {
		t.Fatal("horizontal track click did not page")
	}

	// The wheel still pans both axes.
	v.ScrollTo(true, 0)
	v.ScrollTo(false, 0)
	d.Scroll(geom.Pt(r.X+300, r.Y+300), 400)
	if v.ScrollRow == 0 {
		t.Fatal("wheel did not scroll rows")
	}
}
