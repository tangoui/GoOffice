package odf

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/sheet"
)

func TestOdtRoundTrip(t *testing.T) {
	ctx := context.Background()
	doc := docx.New()
	doc.ReplaceBlocks(0, len(doc.Body), []docx.Block{
		&docx.Paragraph{Props: docx.ParaProps{Align: "center"}, Inlines: []docx.Inline{
			&docx.Run{Text: "项目  概要\t下一项", Props: docx.RunProps{Bold: true, SizeHalfPt: 28, Color: "112233"}},
		}},
		&docx.Table{Rows: []docx.Row{{Cells: []docx.TableCell{{Blocks: []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "合计"}}}}}}}}},
	})
	path := filepath.Join(t.TempDir(), "doc.odt")
	if err := SaveText(ctx, path, doc); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenText(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	p := reopened.Body[0].(*docx.Paragraph)
	if p.Text() != "项目  概要\t下一项" || p.Props.Align != "center" {
		t.Fatalf("paragraph = %#v, %q", p.Props, p.Text())
	}
	r := p.Inlines[0].(*docx.Run)
	if !r.Props.Bold || r.Props.SizeHalfPt != 28 || r.Props.Color != "112233" {
		t.Fatalf("run props = %#v", r.Props)
	}
	table := reopened.Body[1].(*docx.Table)
	if got := table.Rows[0].Cells[0].Blocks[0].(*docx.Paragraph).Text(); got != "合计" {
		t.Fatalf("table text = %q", got)
	}
}

func TestOdsFormulasRoundTrip(t *testing.T) {
	ctx := context.Background()
	input := fixture(t, "spreadsheet", `<table:table table:name="Input"><table:table-row><table:table-cell office:value-type="float" office:value="3"/><table:table-cell table:formula="of:=SUM([.A1];2)" office:value-type="float" office:value="5"/></table:table-row></table:table>`)
	first := filepath.Join(t.TempDir(), "input.ods")
	if err := os.WriteFile(first, input, 0600); err != nil {
		t.Fatal(err)
	}
	book, err := OpenSheet(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	out := filepath.Join(t.TempDir(), "out.ods")
	if err := SaveSheet(ctx, out, book); err != nil {
		t.Fatal(err)
	}
	got, err := OpenSheet(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	defer got.Close()
	cell := got.Sheet("Input").Cell(0, 1)
	if strings.TrimPrefix(cell.Formula, "=") != "SUM(A1,2)" || cell.Value.Kind != sheet.Number || cell.Value.Num != 5 {
		t.Fatalf("formula cell = %#v", cell)
	}
}

func TestOdpSlidesRoundTrip(t *testing.T) {
	ctx := context.Background()
	deck := pptx.New()
	for i, title := range []string{"第一页", "第二页"} {
		if i > 0 {
			deck.AddSlide(deck.Layouts[4], i)
		}
		deck.Slides[i].AddShape(&pptx.SpShape{Geom: "rect", Xfrm: dml.Xfrm{OffX: 360000, ExtCX: 720000, ExtCY: 360000},
			Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: title, Bold: true, SizeHundredthPt: 1800}}}}}})
	}
	path := filepath.Join(t.TempDir(), "deck.odp")
	if err := SavePresentation(ctx, path, deck); err != nil {
		t.Fatal(err)
	}
	got, err := OpenPresentation(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Slides) != 2 || len(got.Masters) == 0 || got.Slides[1].Layout.Master == nil {
		t.Fatalf("slides = %d, masters = %d", len(got.Slides), len(got.Masters))
	}
	obj := got.Slides[1].Shapes[0].(*pptx.SpShape)
	run := obj.Text.Paras[0].Runs[0]
	if run.Text != "第二页" || !run.Bold || run.SizeHundredthPt != 1800 || obj.Xfrm.OffX != 360000 {
		t.Fatalf("shape = %#v, run = %#v", obj, run)
	}
}

func fixture(t testing.TB, body, content string) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	entry, err := z.Create("content.xml")
	if err != nil {
		t.Fatal(err)
	}
	const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:of="urn:oasis:names:tc:opendocument:xmlns:of:1.2"`
	xml := "<office:document-content " + ns + "><office:body><office:" + body + ">" + content + "</office:" + body + "></office:body></office:document-content>"
	if _, err := entry.Write([]byte(xml)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func FuzzOdfRead(f *testing.F) {
	f.Add(fixture(f, "spreadsheet", `<table:table table:name="Sheet1"/>`))
	f.Add(fixture(f, "text", ""))
	f.Add(fixture(f, "presentation", ""))
	f.Add([]byte("PK"))
	f.Fuzz(func(t *testing.T, data []byte) {
		pkg, err := readArchive(context.Background(), bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		switch {
		case pkg.body("text") != nil:
			_, _ = pkg.document()
		case pkg.body("spreadsheet") != nil:
			if book, err := pkg.workbook(context.Background()); err == nil {
				book.Close()
			}
		case pkg.body("presentation") != nil:
			_, _ = pkg.presentation()
		}
	})
}
