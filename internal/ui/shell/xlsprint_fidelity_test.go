package shell

import (
	"context"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestXLSPrintUsesWorkbookRowHeightAndCellBorder(t *testing.T) {
	file := excelize.NewFile()
	defer file.Close()
	ws := "Sheet1"
	style, err := file.NewStyle(&excelize.Style{
		Border: []excelize.Border{{Type: "bottom", Color: "FF0000", Style: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		file.SetCellValue(ws, "A1", "A"),
		file.SetCellStyle(ws, "A1", "A1", style),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "border.xlsx")
	if err := file.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	doc, err := InspectFidelity(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	page, err := doc.Render(0)
	if err != nil {
		t.Fatal(err)
	}
	// A default 15-point row is 20 px, below the 72 px top margin.
	for _, x := range []int{70, 120} {
		pixel := color.NRGBAModel.Convert(page.At(x, 91)).(color.NRGBA)
		if pixel.R < 220 || pixel.G > 130 || pixel.B > 130 {
			t.Errorf("missing red border at (%d,91): %v", x, pixel)
		}
	}
	if pixel := color.NRGBAModel.Convert(page.At(135, 91)); pixel != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("default 8.43-character column extends beyond 64 px: %v", pixel)
	}
}
