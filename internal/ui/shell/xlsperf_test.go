package shell

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSRibbonPaintsDisabledActionsWithoutOpacityLayers(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	doc := s.ws.Active()
	doc.RibbonTab = "ribbon.tab.page"
	doc.Payload = newXLSDocument(doc, sheet.NewWorkbook())
	s.activeXLS().calculating = true
	defer s.releaseXLS(doc)
	driver := ui.NewDriver(func(c *ui.Context) {
		ui.Column(c, func() { s.drawRibbon(c, doc) }, layout.Fill())
	}, ui.DriverOptions{Width: 1400, Height: 108, Accessibility: true})
	driver.Settle()
	item, ok := driver.A11yFind(a11y.RoleButton, "打印标题")
	if !ok || item.States&a11y.Disabled == 0 {
		t.Fatal("print titles button must be disabled while calculating")
	}
	for _, op := range driver.Runner().List().Ops {
		if _, ok := op.(paint.PushOpacity); ok {
			t.Fatal("disabled ribbon actions should not create opacity layers")
		}
	}
}

func TestXLSChromeOpacityIsClippedToItsRow(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	s.ws.New(kind.XLS)
	d := driverFor(s)
	defer s.releaseXLS(s.ws.Active())
	var clips []float32
	height := d.ContentSize().H
	for _, op := range d.Runner().List().Ops {
		switch value := op.(type) {
		case paint.PushClip:
			clips = append(clips, height)
			height = min(height, value.Rect.H)
		case paint.PushOpacity:
			if height > 86 {
				t.Fatalf("top-level control opacity %.2f covers %.0f pixels", value.Alpha, height)
			}
			clips = append(clips, height)
		case paint.PushTransform:
			clips = append(clips, height)
		case paint.Pop:
			height = clips[len(clips)-1]
			clips = clips[:len(clips)-1]
		}
	}
}

func TestXLSViewportTiming(t *testing.T) {
	if testing.Short() {
		t.Skip("full workbook timing")
	}
	s := newTestShell(t, kind.Home)
	path := filepath.Join("..", "..", "core", "sheet", "testdata", "big.xlsx")
	s.OpenPaths([]string{path})
	if x := s.activeXLS(); x == nil {
		t.Fatal("large fixture did not open")
	}
	defer s.releaseXLS(s.ws.Active())
	start := time.Now()
	var buildWall time.Duration
	d := ui.NewDriver(func(c *ui.Context) {
		start := time.Now()
		s.Draw(c)
		buildWall += time.Since(start)
	}, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	first := time.Since(start)
	grid, ok := d.A11yFind(a11y.RoleGrid, "工作表网格")
	if !ok {
		t.Fatal("large grid was not presented")
	}
	point := geom.Pt(grid.Bounds.X+80, grid.Bounds.Y+60)
	d.Click(point)
	d.Inject(input.TextInput{Text: "华"})
	buildWall = 0
	start = time.Now()
	d.Frame()
	typed := time.Since(start)
	inputBuild := buildWall
	if _, ok := d.A11yFind(a11y.RoleTextbox, "单元格编辑"); !ok {
		t.Fatal("input did not open the cell editor")
	}
	d.Key(input.KeyEscape, 0)
	samples := make([]time.Duration, 100)
	profile := os.Getenv("ONEPAGE_XLS_PROFILE") == "1"
	probe := paint.NewCPU()
	var build, raster, noShadows, noText, noRects time.Duration
	var noGroups time.Duration
	for i := range samples {
		d.Inject(input.Scroll{Pos: point, DY: 125})
		buildWall = 0
		start = time.Now()
		d.Frame()
		samples[i] = time.Since(start)
		build += buildWall
		if profile {
			list := d.Runner().List()
			if i == 0 {
				counts := map[float32]int{}
				for _, op := range list.Ops {
					if group, ok := op.(paint.PushOpacity); ok {
						counts[group.Alpha]++
					}
				}
				t.Logf("opacity groups by alpha: %v", counts)
			}
			size, scale := d.Runner().FrameMetrics()
			replay := func(skip func(paint.Op) bool, dropGroups bool) time.Duration {
				frame := *list
				if skip != nil || dropGroups {
					frame.Ops = make([]paint.Op, 0, len(list.Ops))
					var groups []bool
					for _, op := range list.Ops {
						if dropGroups {
							switch op.(type) {
							case paint.PushOpacity:
								groups = append(groups, true)
								continue
							case paint.PushClip, paint.PushTransform:
								groups = append(groups, false)
							case paint.Pop:
								last := groups[len(groups)-1]
								groups = groups[:len(groups)-1]
								if last {
									continue
								}
							}
						}
						if skip == nil || !skip(op) {
							frame.Ops = append(frame.Ops, op)
						}
					}
				}
				start := time.Now()
				if err := probe.Render(&frame, size, scale); err != nil {
					t.Fatal(err)
				}
				return time.Since(start)
			}
			raster += replay(nil, false)
			noShadows += replay(func(op paint.Op) bool { _, ok := op.(paint.ShadowRect); return ok }, false)
			noText += replay(func(op paint.Op) bool { _, ok := op.(paint.Text); return ok }, false)
			noRects += replay(func(op paint.Op) bool { _, ok := op.(paint.FillRect); return ok }, false)
			noGroups += replay(nil, true)
		}
	}
	n := len(samples)
	slices.Sort(samples)
	median, p95 := samples[(n-1)/2], samples[(n-1)*95/100]
	t.Logf("first settled frame %s, scroll frame min/median/p95/max %s/%s/%s/%s, first frame after text input %s",
		first, samples[0], median, p95, samples[n-1], typed)
	t.Logf("scroll mean Shell build %s, input Shell build %s", build/time.Duration(n), inputBuild)
	if profile {
		t.Logf("CPU display list replay per frame: full %s, without shadows %s, without text %s, without rectangle fills %s, without opacity groups %s",
			raster/time.Duration(n), noShadows/time.Duration(n), noText/time.Duration(n), noRects/time.Duration(n), noGroups/time.Duration(n))
	}
	if os.Getenv("ONEPAGE_XLS_PERF") == "1" {
		if median > 8*time.Millisecond || p95 > 16*time.Millisecond {
			t.Errorf("scroll frame budget exceeded: median %s, p95 %s", median, p95)
		}
		if typed > 16*time.Millisecond {
			t.Errorf("first input frame budget exceeded: %s", typed)
		}
	}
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
