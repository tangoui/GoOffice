package pdf_test

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/convert/pdf"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/pdf/engine"

	"github.com/xuri/excelize/v2"
)

func sample(t *testing.T) engine.Doc {
	t.Helper()
	type line struct {
		x, y, size int
		value      string
	}
	lines := []line{
		{40, 745, 24, "Quarterly figures"},
		{48, 690, 12, "The first column begins with a full sentence."},
		{310, 690, 12, "The second column begins with another sentence."},
		{48, 672, 12, "The first column continues below this point."},
		{310, 672, 12, "The second column continues below this point."},
		{72, 570, 12, "Product"}, {200, 570, 12, "Revenue"},
		{72, 544, 12, "Alpha"}, {200, 544, 12, "12"},
		{72, 518, 12, "Bravo"}, {200, 518, 12, "19"},
		{40, 22, 11, "Page 1"},
	}
	var content strings.Builder
	content.WriteString("q 45 0 0 50 55 330 cm /Im1 Do Q\n0 G 72 502 230 84 re S 180 502 m 180 586 l S 72 530 m 302 530 l S 72 558 m 302 558 l S\n")
	for _, l := range lines {
		fmt.Fprintf(&content, "BT /F1 %d Tf %d %d Td (%s) Tj ET\n", l.size, l.x, l.y, l.value)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 620 780] /Resources << /Font << /F1 4 0 R >> /XObject << /Im1 6 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", content.Len(), content.String()),
		"<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /ASCIIHexDecode /Length 25 >>\nstream\nFF000000FF000000FFFFFFFF>\nendstream",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	e, err := engine.New(engine.Options{Interpreter: true, Instances: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	d, err := e.OpenBytes(t.Context(), b.Bytes(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestPdfToDocxStructure(t *testing.T) {
	d := sample(t)
	file := filepath.Join(t.TempDir(), "converted.docx")
	if _, err := pdf.Convert(t.Context(), d, file, pdf.Options{Kind: pdf.Word}); err != nil {
		t.Fatal(err)
	}
	out, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	var table *docx.Table
	var picture bool
	for _, b := range out.Body {
		switch v := b.(type) {
		case *docx.Paragraph:
			for _, in := range v.Inlines {
				if r, ok := in.(*docx.Run); ok {
					texts = append(texts, r.Text)
				} else if img, ok := in.(*docx.Image); ok && len(out.ImageData(img)) > 0 {
					picture = true
				}
			}
		case *docx.Table:
			table = v
		}
	}
	if len(texts) == 0 || texts[0] != "Quarterly figures" {
		t.Fatalf("title paragraph = %v", texts)
	}
	all := strings.Join(texts, " ")
	if strings.Index(all, "first column continues") > strings.Index(all, "second column begins") {
		t.Fatalf("wrong reading order: %s", all)
	}
	if table == nil || len(table.Rows) != 3 || len(table.Rows[0].Cells) != 2 {
		t.Fatalf("table = %#v", table)
	}
	if !picture {
		t.Fatal("embedded page image is missing from the Word output")
	}
	if len(out.Footers) == 0 {
		t.Fatal("page footer became ordinary body text")
	}
}

func TestPdfTablesToXlsx(t *testing.T) {
	d := sample(t)
	file := filepath.Join(t.TempDir(), "converted.xlsx")
	if _, err := pdf.Convert(t.Context(), d, file, pdf.Options{Kind: pdf.Excel}); err != nil {
		t.Fatal(err)
	}
	w, err := excelize.OpenFile(file)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	names := w.GetSheetList()
	if len(names) != 1 {
		t.Fatalf("table sheet list = %v", names)
	}
	value, err := w.GetCellValue(names[0], "B3")
	if err != nil || value != "19" {
		t.Fatalf("B3 = %q, %v", value, err)
	}
}

func TestPdfToImagesDPI(t *testing.T) {
	d := sample(t)
	out, err := pdf.Convert(t.Context(), d, filepath.Join(t.TempDir(), "page.png"), pdf.Options{Kind: pdf.Images, DPI: 150})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil || c.Width != 1292 || c.Height != 1625 {
		t.Fatalf("dimensions = %+v, %v", c, err)
	}
}
