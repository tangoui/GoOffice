package legacydoc

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
)

func textParagraph(text string) *docx.Paragraph {
	return &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: text}}}
}

func writeFixture(t *testing.T) *docx.Document {
	t.Helper()
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aX2QAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	doc := docx.New()
	image := &docx.Image{RelID: doc.AddImage(png, "png"), WidthEMU: 635000, HeightEMU: 317500}
	cell := func(text string) docx.TableCell {
		return docx.TableCell{Blocks: []docx.Block{textParagraph(text)}}
	}
	first := &docx.Paragraph{Props: docx.ParaProps{Align: "center", SpacingAfterTwips: 180}, Inlines: []docx.Inline{
		&docx.Run{Text: "兼容𠀀 abc", Props: docx.RunProps{Bold: true, SizeHalfPt: 36, Color: "A03060", FontASCII: "Arial"}},
		&docx.Run{Text: " italic", Props: docx.RunProps{Italic: true}}, image,
	}}
	tab := &docx.Table{Grid: []int{1600, 2200}, Rows: []docx.Row{
		{Header: true, Cells: []docx.TableCell{cell("行一"), cell("first row")}},
		{Cells: []docx.TableCell{cell("行二"), cell("second row")}},
	}}
	doc.ReplaceBlocks(0, len(doc.Body), []docx.Block{first, tab, textParagraph("次节起始")})
	var previous = doc.Sections[0]
	next := previous
	previous.EndBlock, next.PageWTwips, next.Landscape = 2, 16000, true
	next.Cols, next.ColumnGapTwips = 2, 600
	doc.SetSections([]docx.Section{previous, next})
	return doc
}

func TestDocWriteRoundTrip(t *testing.T) {
	ctx := context.Background()
	doc := writeFixture(t)
	var raw bytes.Buffer
	if err := Write(ctx, &raw, doc); err != nil {
		t.Fatal(err)
	}
	read, err := Read(ctx, bytes.NewReader(raw.Bytes()), int64(raw.Len()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := read.Document
	first := got.Body[0].(*docx.Paragraph)
	r := first.Inlines[0].(*docx.Run)
	if r.Text != "兼容𠀀 abc" || !r.Props.Bold || r.Props.FontASCII != "Arial" || r.Props.Color != "A03060" || r.Props.SizeHalfPt != 36 ||
		first.Props.Align != "center" || first.Props.SpacingAfterTwips != 180 || !first.Inlines[1].(*docx.Run).Props.Italic {
		t.Fatalf("first paragraph did not round-trip: %+v %+v", first.Props, r)
	}
	im := first.Inlines[2].(*docx.Image)
	if im.WidthEMU != 635000 || im.HeightEMU != 317500 || !bytes.Equal(got.ImageData(im), doc.ImageData(doc.Body[0].(*docx.Paragraph).Inlines[2].(*docx.Image))) {
		t.Fatalf("image did not round-trip: %+v", im)
	}
	table := got.Body[1].(*docx.Table)
	if len(table.Rows) != 2 || !table.Rows[0].Header || len(table.Rows[1].Cells) != 2 ||
		table.Grid[0] != 1600 || table.Grid[1] != 2200 || !strings.Contains(bodyText(table.Rows[1].Cells[0].Blocks), "行二") {
		t.Fatalf("table did not round-trip: %+v", table)
	}
	if len(got.Sections) != 2 || got.Sections[1].PageWTwips != 16000 || !got.Sections[1].Landscape ||
		got.Sections[1].Cols != 2 || got.Sections[1].ColumnGapTwips != 600 || !strings.Contains(bodyText(got.Body), "次节起始") {
		t.Fatalf("sections did not round-trip: %+v", got.Sections)
	}
}

func TestDocWriteMultipleFKPs(t *testing.T) {
	doc := docx.New()
	var paragraphs []docx.Block
	for range 123 {
		paragraphs = append(paragraphs, &docx.Paragraph{Inlines: []docx.Inline{
			&docx.Run{Text: "ASCII", Props: docx.RunProps{Bold: true}},
			&docx.Run{Text: "中文", Props: docx.RunProps{Italic: true}},
		}})
	}
	doc.ReplaceBlocks(0, len(doc.Body), paragraphs)
	var raw bytes.Buffer
	if err := Write(context.Background(), &raw, doc); err != nil {
		t.Fatal(err)
	}
	result, err := Read(context.Background(), bytes.NewReader(raw.Bytes()), int64(raw.Len()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Document.Body) != len(paragraphs) || !result.Document.Body[122].(*docx.Paragraph).Inlines[1].(*docx.Run).Props.Italic {
		t.Fatal("formatting at the end of a multipage FKP stream was lost")
	}
}

func TestDocWriteLibreOffice(t *testing.T) {
	soffice := os.Getenv("ONEPAGE_TEST_SOFFICE")
	if soffice == "" {
		t.Skip("set ONEPAGE_TEST_SOFFICE to the LibreOffice executable")
	}
	work := t.TempDir()
	docPath := filepath.Join(work, "legacy.doc")
	if err := Save(context.Background(), docPath, writeFixture(t)); err != nil {
		t.Fatal(err)
	}
	profile := "file://" + filepath.ToSlash(filepath.Join(work, "profile"))
	cmd := exec.Command(soffice, "-env:UserInstallation="+profile, "--headless", "--convert-to", "docx", "--outdir", work, docPath)
	cmd.Env = append(os.Environ(), "TANGO_LAUNCH_BACKGROUND=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("LibreOffice: %v\n%s", err, out)
	}
	reopened, err := docx.Open(context.Background(), filepath.Join(work, "legacy.docx"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bodyText(reopened.Body), "兼容𠀀 abc") || !strings.Contains(bodyText(reopened.Body), "次节起始") || len(reopened.Sections) != 2 {
		t.Fatalf("LibreOffice reopened text %q with %d sections", bodyText(reopened.Body), len(reopened.Sections))
	}
	if !reopened.Sections[1].Landscape || reopened.Sections[1].PageWTwips != 16000 || reopened.Sections[1].Cols != 2 {
		t.Fatalf("LibreOffice changed the second section settings: %+v", reopened.Sections[1])
	}
	var tables, images int
	var centered, bold, italic bool
	for _, block := range reopened.Body {
		switch block := block.(type) {
		case *docx.Paragraph:
			for _, inline := range block.Inlines {
				switch value := inline.(type) {
				case *docx.Image:
					if len(reopened.ImageData(value)) > 0 {
						images++
					}
				case *docx.Run:
					if strings.Contains(value.Text, "abc") {
						bold, centered = value.Props.Bold, block.Props.Align == "center"
					}
					if strings.Contains(value.Text, "italic") {
						italic = value.Props.Italic
					}
				}
			}
		case *docx.Table:
			if len(block.Rows) == 2 && len(block.Rows[0].Cells) == 2 && strings.Contains(bodyText(block.Rows[1].Cells[1].Blocks), "second row") {
				tables++
			}
		}
	}
	if tables != 1 || images != 1 {
		t.Fatalf("LibreOffice reopened %d tables and %d images", tables, images)
	}
	if !bold || !italic || !centered {
		t.Fatalf("LibreOffice reopened bold=%t italic=%t centered=%t", bold, italic, centered)
	}
}

func TestDocWriteLongRowAndHeaders(t *testing.T) {
	ctx := context.Background()
	doc := docx.New()
	table := &docx.Table{Rows: []docx.Row{{Header: true}}}
	for i := range 18 {
		table.Grid = append(table.Grid, 500+i)
		table.Rows[0].Cells = append(table.Rows[0].Cells, docx.TableCell{Blocks: []docx.Block{textParagraph("单元格")}})
	}
	doc.ReplaceBlocks(0, len(doc.Body), []docx.Block{table, textParagraph("结尾")})
	if err := doc.SetHeaderFooter(0, "default", false, []docx.Block{textParagraph("页眉")}); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetHeaderFooter(0, "default", true, []docx.Block{textParagraph("页脚")}); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	if err := Write(ctx, &raw, doc); err != nil {
		t.Fatal(err)
	}
	reopened, err := Read(ctx, bytes.NewReader(raw.Bytes()), int64(raw.Len()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Document
	loadedTable := got.Body[0].(*docx.Table)
	if len(loadedTable.Rows[0].Cells) != 18 || len(loadedTable.Grid) != 18 || loadedTable.Grid[17] != 517 {
		t.Fatalf("large-row PAPX did not round-trip: %+v", loadedTable)
	}
	s := got.Sections[0]
	if !strings.Contains(bodyText(got.Headers[s.HeaderRefs["default"]]), "页眉") ||
		!strings.Contains(bodyText(got.Footers[s.FooterRefs["default"]]), "页脚") {
		t.Fatalf("header/footer did not round-trip: %+v", s)
	}
}

func TestDocWriteFailurePreservesTarget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.doc")
	original := []byte("original")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	doc := docx.New()
	doc.ReplaceBlocks(0, len(doc.Body), []docx.Block{&docx.Paragraph{
		Props: docx.ParaProps{NumID: 1}, Inlines: []docx.Inline{&docx.Run{Text: "list item"}},
	}})
	if err := Save(context.Background(), path, doc); err == nil {
		t.Fatal("unsupported list was saved without its numbering")
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatalf("failed save changed destination: %q %v", data, err)
	}
}
