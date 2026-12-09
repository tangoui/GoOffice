package sheet

import (
	"context"
	"path/filepath"
	"testing"
)

func TestWorksheetObjectsRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	shape := Ref{Row: 1, Col: 2}
	text := Ref{Row: 5, Col: 2}
	cell := Ref{Row: 0, Col: 1}
	if err := w.Do(
		InsertSheetShape{Sheet: "Sheet1", At: shape, Preset: "ellipse"},
		InsertSheetShape{Sheet: "Sheet1", At: text, Preset: "rect", Text: "备注文字", TextBox: true},
		SetSheetLink{Sheet: "Sheet1", At: cell, Target: "https://example.com/"},
		SetSheetNote{Sheet: "Sheet1", At: cell, Text: "这是批注"},
	); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "objects.xlsx")
	if err := w.Save(context.Background(), name); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	items := reopened.DrawingObjects("Sheet1")
	if len(items) != 2 || items[0].Anchor != shape || items[0].Preset != "ellipse" ||
		items[1].Anchor != text || items[1].Text != "备注文字" {
		t.Fatalf("shapes after reopen: %+v", items)
	}
	link, note := reopened.SheetLink("Sheet1", cell), reopened.SheetNote("Sheet1", cell)
	if link != "https://example.com/" || note != "这是批注" {
		t.Fatalf("cell link %q, note %q", link, note)
	}
}
