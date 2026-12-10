package sheet

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestWorksheetObjectsRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	shape := Ref{Row: 1, Col: 2}
	text := Ref{Row: 5, Col: 2}
	cell := Ref{Row: 0, Col: 1}
	if err := w.Do(
		InsertSheetShape{Sheet: "Sheet1", At: shape, Preset: "ellipse"},
		InsertSheetShape{Sheet: "Sheet1", At: text, Preset: "rect", Text: "备注文字", TextBox: true, Vertical: true},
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
		items[1].Anchor != text || items[1].Text != "备注文字" || !items[1].Vertical {
		t.Fatalf("shapes after reopen: %+v", items)
	}
	link, note := reopened.SheetLink("Sheet1", cell), reopened.SheetNote("Sheet1", cell)
	if link != "https://example.com/" || note != "这是批注" {
		t.Fatalf("cell link %q, note %q", link, note)
	}
}

func TestBatchPicturesAndPDF(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, InsertSheetPictures{Pictures: []InsertSheetPicture{
		{Sheet: "Sheet1", Data: raw.Bytes()},
		{Sheet: "Sheet1", At: Ref{Row: 5}, Data: raw.Bytes()},
	}})
	copy := reopenAdvancedWorkbook(t, w)
	items := copy.DrawingObjects("Sheet1")
	if len(items) != 2 || items[1].Anchor.Row != 5 || len(items[1].Picture) == 0 {
		t.Fatalf("batch drawings did not survive reopen: %v", items)
	}
	path := filepath.Join(t.TempDir(), "pictures.pdf")
	if err := PicturesToPDF(t.Context(), path, [][]byte{raw.Bytes(), raw.Bytes()}); err != nil {
		t.Fatal(err)
	}
	output, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	if pages, err := api.PageCount(t.Context(), output, nil); err != nil || pages != 2 {
		t.Fatalf("picture PDF pages = %d, %v", pages, err)
	}
}
