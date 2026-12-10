package engine_test

import (
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestEditablePDFTableRoundTrip(t *testing.T) {
	ctx := t.Context()
	base := open(t, "simple")
	table := engine.PDFTable{
		Bounds: engine.Rect{Min: engine.Point{X: 70, Y: 200}, Max: engine.Point{X: 270, Y: 300}},
		Rows:   2, Columns: 2, Cells: []engine.PDFTableCell{{RowSpan: 1, ColumnSpan: 2, Text: "合计", Font: "Noto Sans SC", Size: 14, Align: "center"}},
	}
	data, err := engine.WritePDFTable(ctx, base, 0, table)
	if err != nil {
		t.Fatal(err)
	}
	added, err := engine.OpenDerived(ctx, base, data)
	if err != nil {
		t.Fatal(err)
	}
	defer added.Close()
	saved, err := engine.PDFTables(ctx, added, 0)
	if err != nil || len(saved) != 1 || saved[0].ID == "" || saved[0].Cells[0].ColumnSpan != 2 {
		t.Fatalf("tables = %+v, %v", saved, err)
	}
	im, err := added.Render(ctx, 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	white := color.RGBA{255, 255, 255, 255}
	if im.RGBAAt(170, 205) != white || im.RGBAAt(170, 280) == white {
		t.Fatal("middle rule should appear only in the second row")
	}
	table = saved[0]
	if err := table.ChangeAxis(false, 1, true); err != nil {
		t.Fatal(err)
	}
	if err := table.ChangeAxis(true, 1, false); err != nil {
		t.Fatal(err)
	}
	table.Cells[0].Text = "Revised"
	data, err = engine.WritePDFTable(ctx, added, 0, table)
	if err != nil {
		t.Fatal(err)
	}
	revised, err := engine.OpenDerived(ctx, base, data)
	if err != nil {
		t.Fatal(err)
	}
	defer revised.Close()
	path := filepath.Join(t.TempDir(), "table.pdf")
	if err := revised.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	tables, err := engine.PDFTables(ctx, reopened, 0)
	if err != nil || len(tables) != 1 || tables[0].Rows != 3 || tables[0].Columns != 1 || tables[0].Cells[0].Text != "Revised" {
		t.Fatalf("edited tables = %+v, %v", tables, err)
	}
	text, err := reopened.Text(ctx, 0)
	if err != nil || !strings.Contains(string(text.Runes), "Revised") || strings.Contains(string(text.Runes), "合计") {
		t.Fatalf("page text = %q (%v)", string(text.Runes), err)
	}
}
