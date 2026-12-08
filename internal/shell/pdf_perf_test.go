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

	"gooffice/internal/kind"
	"gooffice/internal/pdf/ops"
)

func TestM1PDF500Performance(t *testing.T) {
	if os.Getenv("GOOFFICE_PDF_PERF") != "1" {
		t.Skip("set GOOFFICE_PDF_PERF=1 for the CPU rendering measurement")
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
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900})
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
	for i := range 50 {
		for range len(posted) {
			(<-posted)()
		}
		delta := float32(8000 + 10*i)
		d.Inject(input.Scroll{Pos: geom.Pt(700, 450), DY: delta})
		for frame := 0; frame < 4 && d.NeedsFrame(); frame++ {
			t0 := time.Now()
			d.Frame()
			frames = append(frames, time.Since(t0))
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
	slices.Sort(frames)
	fmt.Printf("500 pages: first=%s scroll frames=%d median=%s p95=%s peak sample heap=%.1f MiB final page=%d\n",
		first, len(frames), frames[len(frames)/2], frames[len(frames)*95/100], float64(maxHeap)/(1<<20), v.Current+1)
}
