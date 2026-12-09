package shell

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"gooffice/internal/kind"
	"gooffice/internal/sheet"
)

func TestXLSViewportTiming(t *testing.T) {
	if testing.Short() {
		t.Skip("full workbook timing")
	}
	s := newTestShell(t, kind.Home)
	path := filepath.Join("..", "sheet", "testdata", "big.xlsx")
	s.OpenPaths([]string{path})
	if x := s.activeXLS(); x == nil {
		t.Fatal("large fixture did not open")
	}
	defer s.releaseXLS(s.ws.Active())
	start := time.Now()
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	first := time.Since(start)
	grid, ok := d.A11yFind(a11y.RoleGrid, "工作表网格")
	if !ok {
		t.Fatal("large grid was not presented")
	}
	point := geom.Pt(grid.Bounds.X+80, grid.Bounds.Y+60)
	samples := make([]time.Duration, 20)
	for i := range samples {
		d.Inject(input.Scroll{Pos: point, DY: 125})
		start = time.Now()
		d.Frame()
		samples[i] = time.Since(start)
	}
	d.Click(point)
	d.Inject(input.TextInput{Text: "华"})
	start = time.Now()
	d.Frame()
	typed := time.Since(start)
	if _, ok := d.A11yFind(a11y.RoleTextbox, "单元格编辑"); !ok {
		t.Fatal("input did not open the cell editor")
	}
	slices.Sort(samples)
	t.Logf("first settled frame %s, scroll frame min/median/p95/max %s/%s/%s/%s, first frame after text input %s",
		first, samples[0], samples[9], samples[18], samples[19], typed)
}

func BenchmarkXLSRecalculation(b *testing.B) {
	book := sheet.NewWorkbook()
	defer book.Close()
	cells := make([][]sheet.Cell, 10000)
	for i := range cells {
		cells[i] = []sheet.Cell{{Formula: "A$1*2"}}
	}
	if err := book.Do(sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Col: 1}, Cells: cells}); err != nil {
		b.Fatal(err)
	}
	for i := 1; b.Loop(); i++ {
		b.StopTimer()
		if err := book.Do(sheet.SetCells{Sheet: "Sheet1", Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: float64(i)}}}}}); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		if err := book.Recalc(b.Context(), []sheet.Ref{{Sheet: "Sheet1"}}); err != nil {
			b.Fatal(err)
		}
	}
}
