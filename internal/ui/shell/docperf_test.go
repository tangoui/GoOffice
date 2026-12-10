package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
)

// TestMeasureWordView is invoked explicitly for local M3 performance evidence.
func TestMeasureWordView(t *testing.T) {
	if os.Getenv("ONEPAGE_M3_MEASURE") != "1" {
		t.Skip("explicit local performance measurement")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "100页.docx")
	d := docx.New()
	for i := 0; i < 100; i++ {
		model := &docx.Paragraph{Props: docx.ParaProps{PageBreakBefore: i > 0}}
		for range 15 {
			model.Inlines = append(model.Inlines, &docx.Run{Text: "GoOffice 文字排版测试 与 English 单词混排，包含标点和字体回退。 "})
		}
		d.InsertParagraph(i, model)
	}
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	var first, full, paint, keys, incremental []time.Duration
	for range 5 {
		now := time.Now()
		model, err := docx.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		e := docview.New(model, docShaper{}, layout.Options{OnPage: func(i int, _ layout.Page) {
			if i == 0 {
				first = append(first, time.Since(now))
			}
		}})
		full = append(full, time.Since(now))
		if len(e.Layout.Pages) != 100 {
			t.Fatalf("pages=%d", len(e.Layout.Pages))
		}
		testShell := newTestShell(t, kind.DOC)
		tab := testShell.ws.Active()
		tab.Payload = &wordDocument{editor: e}
		driverFor(testShell)
		paint = append(paint, time.Since(now))

		driver := driverFor(testShell)
		driver.Click(geom.Pt(480, 300))
		for range 10 {
			start := time.Now()
			driver.Type("字")
			keys = append(keys, time.Since(start))
		}
		start := time.Now()
		e.Paste(strings.Repeat("中文文字与 English 单词混排。\n", 520))
		incremental = append(incremental, time.Since(start))
		added := len(e.Layout.Pages) - 100
		if added < 9 || added > 12 {
			t.Fatalf("paste added %d pages", added)
		}
	}
	for _, item := range []struct {
		name   string
		values []time.Duration
	}{{"parse + page 1 model", first}, {"parse + all 100 pages", full}, {"parse + full layout + offscreen first view", paint},
		{"input + offscreen paint", keys}, {"ten-page paste + relayout", incremental}} {
		slices.Sort(item.values)
		p50 := item.values[len(item.values)/2]
		p95 := item.values[(len(item.values)*95+99)/100-1]
		t.Logf("%s n=%d p50=%s p95=%s", item.name, len(item.values), p50, p95)
	}
}
