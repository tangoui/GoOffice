package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: perffixtures OUTPUT_DIR")
	}
	dir := os.Args[1]
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatal(err)
	}
	for _, item := range []struct {
		name  string
		write func(string) error
	}{
		{"200-pages.docx", writeWord}, {"100000-rows.xlsx", writeSheet},
		{"100-slides.pptx", writeSlides}, {"500-pages.pdf", writePDF},
	} {
		if err := item.write(filepath.Join(dir, item.name)); err != nil {
			log.Fatalf("%s: %v", item.name, err)
		}
	}
}

func writeWord(path string) error {
	d := docx.New()
	for i := range 200 {
		p := &docx.Paragraph{Props: docx.ParaProps{PageBreakBefore: i > 0}}
		for j := range 10 {
			p.Inlines = append(p.Inlines, &docx.Run{Text: fmt.Sprintf("Page %03d, entry %02d. OnePage Office benchmark text with mixed Latin and 中文 characters. ", i+1, j+1)})
		}
		d.InsertParagraph(i, p)
	}
	return d.Save(context.Background(), path)
}

func writeSheet(path string) error {
	f := excelize.NewFile()
	defer f.Close()
	stream, err := f.NewStreamWriter("Sheet1")
	if err != nil {
		return err
	}
	for i := 1; i <= 100_000; i++ {
		if err := stream.SetRow(fmt.Sprintf("A%d", i), []any{i, "OnePage Office row", i * 3, i % 7, i % 99}); err != nil {
			return err
		}
	}
	if err := stream.Flush(); err != nil {
		return err
	}
	return f.SaveAs(path)
}

func writeSlides(path string) error {
	p := pptx.New()
	picture := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := range picture.Rect.Dy() {
		for x := range picture.Rect.Dx() {
			picture.SetRGBA(x, y, color.RGBA{R: byte((x + y) % 251), G: byte(x % 199), B: byte(y % 193), A: 255})
		}
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, picture); err != nil {
		return err
	}
	for i := range 100 {
		slide := p.Slides[0]
		if i > 0 {
			slide = p.AddSlide(p.Layouts[4], i)
		}
		slide.AddShape(&pptx.SpShape{Name: "Title", Xfrm: dml.Xfrm{OffX: 635000, OffY: 381000, ExtCX: 10_000_000, ExtCY: 762000}, Geom: "rect",
			Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: fmt.Sprintf("OnePage Office stress slide %03d", i+1)}}}}}})
		_, err := slide.AddPicture(pngBytes.Bytes(), "Benchmark picture", dml.Xfrm{OffX: 1_321_000, OffY: 1_270_000, ExtCX: 9_550_000, ExtCY: 5_371_875})
		if err != nil {
			return err
		}
	}
	return p.Save(context.Background(), path)
}

func writePDF(path string) error {
	const pages = 500
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 4+2*pages)
	object := func(n int, content string) {
		offsets[n] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", n, content)
	}
	object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	var kids bytes.Buffer
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", 4+2*i)
	}
	object(2, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids.String()))
	object(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := range pages {
		id := 4 + 2*i
		object(id, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", id+1))
		var stream bytes.Buffer
		stream.WriteString("BT /F1 12 Tf 40 785 Td 19 TL\n")
		for j := range 30 {
			fmt.Fprintf(&stream, "(OnePage Office benchmark page %03d line %02d with selectable text.) Tj T*\n", i+1, j+1)
		}
		stream.WriteString("ET\n")
		object(id+1, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", stream.Len(), stream.String()))
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, at := range offsets[1:] {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", at)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return os.WriteFile(path, pdf.Bytes(), 0644)
}
