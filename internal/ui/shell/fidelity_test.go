package shell

import (
	"context"
	"image"
	"image/color"

	"github.com/xuri/excelize/v2"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectFidelityUsesExistingLayout(t *testing.T) {
	for _, file := range []string{"ooxml/testdata/basic.docx", "sheet/testdata/basic.xlsx", "ooxml/testdata/basic.pptx"} {
		t.Run(file, func(t *testing.T) {
			doc, err := InspectFidelity(context.Background(), filepath.Join("../../core", file))
			if err != nil {
				t.Fatal(err)
			}
			if doc.Pages < 1 || strings.TrimSpace(doc.Text) == "" {
				t.Fatalf("pages=%d text=%q", doc.Pages, doc.Text)
			}
			page, err := doc.Render(0)
			if err != nil {
				t.Fatal(err)
			}
			if page.Bounds().Empty() {
				t.Fatal("empty image")
			}
		})
	}
}

// The absolute bounds follow a US Letter landscape page with 1-inch left
// and half-inch top margins, rasterized at 96 DPI.
func TestFidelityXlsxPrintAreaMatchesReference(t *testing.T) {
	file := excelize.NewFile()
	defer file.Close()
	ws := "Sheet1"
	red, err := file.NewStyle(&excelize.Style{Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FF0000"}}})
	if err != nil {
		t.Fatal(err)
	}
	letter, orientation, scale := 1, "landscape", uint(50)
	left, top := 1.0, 0.5
	for _, err := range []error{
		file.SetCellValue(ws, "A1", "excluded from print area"),
		file.SetCellValue(ws, "B2", "first"),
		file.SetCellValue(ws, "B3", "second"),
		file.SetCellStyle(ws, "B2", "B3", red),
		file.SetRowHeight(ws, 2, 15),
		file.SetRowHeight(ws, 3, 15),
		file.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Area", RefersTo: "'Sheet1'!$B$2:$B$3", Scope: ws}),
		file.SetPageLayout(ws, &excelize.PageLayoutOptions{Size: &letter, Orientation: &orientation, AdjustTo: &scale}),
		file.SetPageMargins(ws, &excelize.PageLayoutMarginsOptions{Left: &left, Top: &top}),
		file.InsertPageBreak(ws, "B3"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "print-area.xlsx")
	if err := file.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	doc, err := InspectFidelity(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Pages != 2 {
		t.Fatalf("pages=%d, want 2 pages split at B3", doc.Pages)
	}
	for i := range doc.Pages {
		page, err := doc.Render(i)
		if err != nil {
			t.Fatal(err)
		}
		if page.Bounds() != image.Rect(0, 0, 1056, 816) {
			t.Fatalf("page %d bounds=%v, want landscape Letter", i+1, page.Bounds())
		}
		for _, point := range []image.Point{{95, 48}, {96, 47}, {96, 60}, {140, 48}} {
			if got := color.NRGBAModel.Convert(page.At(point.X, point.Y)); got != (color.NRGBA{255, 255, 255, 255}) {
				t.Errorf("page %d, %v=%v, want paper outside the scaled print area", i+1, point, got)
			}
		}
		if got := color.NRGBAModel.Convert(page.At(97, 49)).(color.NRGBA); got.R < 220 || got.G != 0 || got.B != 0 {
			t.Errorf("page %d color at print origin=%v, want the B-cell fill", i+1, got)
		}
	}
}
