package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/ops"
)

func TestM1PDF500Performance(t *testing.T) {
	if os.Getenv("ONEPAGE_PDF_PERF") != "1" {
		t.Skip("set ONEPAGE_PDF_PERF=1 for the CPU rendering measurement")
	}
	ctx := t.Context()
	dir := t.TempDir()
	files := make([]string, 167)
	for i := range files {
		files[i] = pdfFixture("simple")
	}
	full := filepath.Join(dir, "501.pdf")
	if err := ops.Merge(ctx, full, files...); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "500.pdf")
	if err := ops.Delete(ctx, full, path, []int{501}); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.Home)
	posted := make(chan func(), 128)
	s.pdf.post = func(fn func()) { posted <- fn }
	var buildWall time.Duration
	d := ui.NewDriver(func(c *ui.Context) { start := time.Now(); s.Draw(c); buildWall += time.Since(start) }, ui.DriverOptions{Width: 1400, Height: 900})
	d.Settle()
	start := time.Now()
	s.OpenPaths([]string{path})
	limit := time.NewTimer(10 * time.Second)
	defer limit.Stop()
	var first time.Duration
	for first == 0 {
		select {
		case fn := <-posted:
			fn()
			d.Frame()
			if v := s.activePDF(); v != nil && s.pdfImage(v, 0) != nil {
				first = time.Since(start)
			}
		case <-limit.C:
			t.Fatal("first page timed out")
		}
	}
	if n := len(s.activePDF().Sizes); n != 500 {
		t.Fatalf("fixture has %d pages", n)
	}
	frames := make([]time.Duration, 0, 100)
	var maxHeap uint64
	measureHeap := func() {
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		maxHeap = max(maxHeap, stats.HeapAlloc)
	}
	var imageWall, shadowWall, paintWall, totalBuild time.Duration
	probe := paint.NewCPU()
	profile := os.Getenv("ONEPAGE_PDF_PROFILE") == "1"
	for i := range 50 {
		for range len(posted) {
			(<-posted)()
		}
		delta := float32(8000 + 10*i)
		d.Inject(input.Scroll{Pos: geom.Pt(700, 450), DY: delta})
		for frame := 0; frame < 4 && d.NeedsFrame(); frame++ {
			buildWall = 0
			t0 := time.Now()
			d.Frame()
			frames = append(frames, time.Since(t0))
			totalBuild += buildWall
			if profile {
				frameList := d.Runner().List()
				size, scale := d.Runner().FrameMetrics()
				timed := func(skip func(paint.Op) bool) time.Duration {
					list := *frameList
					list.Ops = nil
					for _, op := range frameList.Ops {
						if !skip(op) {
							list.Ops = append(list.Ops, op)
						}
					}
					t0 := time.Now()
					if err := probe.Render(&list, size, scale); err != nil {
						t.Fatal(err)
					}
					return time.Since(t0)
				}
				paintWall += timed(func(paint.Op) bool { return false })
				imageWall += timed(func(op paint.Op) bool { _, ok := op.(paint.Image); return ok })
				shadowWall += timed(func(op paint.Op) bool { _, ok := op.(paint.ShadowRect); return ok })
			}
		}
		measureHeap()
	}
	settled := time.NewTimer(2 * time.Second)
	defer settled.Stop()
	v := s.activePDF()
	for s.pdfImage(v, v.Current) == nil {
		select {
		case fn := <-posted:
			fn()
			d.Frame()
			measureHeap()
		case <-settled.C:
			t.Fatal("final page timed out")
		}
	}
	if profile {
		t.Logf("wall time per frame: shell build=%s CPU paint=%s without images=%s without shadows=%s", totalBuild/time.Duration(len(frames)), paintWall/time.Duration(len(frames)), imageWall/time.Duration(len(frames)), shadowWall/time.Duration(len(frames)))
	}
	slices.Sort(frames)
	fmt.Printf("500 pages: first=%s scroll frames=%d median=%s p95=%s peak sample heap=%.1f MiB final page=%d\n",
		first, len(frames), frames[len(frames)/2], frames[len(frames)*95/100], float64(maxHeap)/(1<<20), v.Current+1)
	if !profile && (frames[len(frames)/2] > 8*time.Millisecond || frames[len(frames)*95/100] > 16*time.Millisecond) {
		t.Error("500-page scroll exceeded the frame budget")
	}
}
