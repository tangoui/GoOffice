package layout

import (
	"reflect"
	"strings"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
)

func TestRelayoutParagraphTextReusesStablePageBreak(t *testing.T) {
	blocks := make([]docx.Block, 8)
	for i := range blocks {
		p := paragraph("plain paragraph")
		p.Props.PageBreakBefore = i > 0
		blocks[i] = p
	}
	d := document(160, 150, blocks...)
	got := LayoutDoc(d, fakeShaper{}, Options{})
	reused := &got.Pages[1].Body[0]
	update := func(value string) {
		t.Helper()
		p := d.Body[0].(*docx.Paragraph)
		d.EditParagraph(p, p.Props, []docx.Inline{&docx.Run{Text: value}})
		got.RelayoutParagraphText(0)
		want := LayoutDoc(d, fakeShaper{}, Options{})
		if !reflect.DeepEqual(got.Pages, want.Pages) || !reflect.DeepEqual(got.checkpoints, want.checkpoints) {
			t.Fatal("text edit differs from full pagination")
		}
	}
	update("changed paragraph")
	if &got.Pages[1].Body[0] != reused {
		t.Fatal("the page after the explicit break was rebuilt")
	}
	update(strings.Repeat("wrapped words ", 300))
}

func paragraph(s string) *docx.Paragraph {
	return &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: s, Props: docx.RunProps{SizeHalfPt: 20}}}}
}

func document(width, height int, blocks ...docx.Block) *docx.Document {
	d := docx.New()
	d.Body = blocks
	d.Sections = []docx.Section{{PageWTwips: width * 20, PageHTwips: height * 20, Margins: [4]int{100, 100, 100, 100}}}
	return d
}

func bodyText(page Page) string {
	var text strings.Builder
	for _, box := range page.Body {
		if p, ok := box.(ParaBox); ok {
			for _, line := range p.Lines {
				runes := []rune(Para{Runs: p.Runs}.Text())
				text.WriteString(string(runes[line.Start:line.End]))
			}
		}
	}
	return text.String()
}

func TestPagination(t *testing.T) {
	first, second, third := paragraph("一"), paragraph("二"), paragraph("三")
	d := document(100, 60, first, second, third)
	third.Props.PageBreakBefore = true
	pages := LayoutDoc(d, fakeShaper{}, Options{}).Pages
	if len(pages) != 2 || bodyText(pages[0]) != "一二" || bodyText(pages[1]) != "三" {
		t.Fatalf("page break produced %+v", pages)
	}
	d.Sections = []docx.Section{
		{PageWTwips: 2000, PageHTwips: 1200, Margins: [4]int{100, 100, 100, 100}, EndBlock: 1},
		{PageWTwips: 2000, PageHTwips: 1200, Landscape: true, Margins: [4]int{100, 100, 100, 100}, Cols: 2},
	}
	pages = LayoutDoc(d, fakeShaper{}, Options{}).Pages
	if len(pages) != 3 || pages[1].Size.W != 100 || pages[1].Size.H != 60 || pages[1].Columns != 2 {
		t.Fatalf("section boundary or paper geometry was lost: %+v", pages)
	}
}

func TestKeepNextAndWidows(t *testing.T) {
	p1 := paragraph("先\n两\n行")
	heading := paragraph("标题")
	heading.Props.KeepNext = true
	p := paragraph("甲\n乙\n丙\n丁")
	d := document(100, 60, p1, heading, p)
	pages := LayoutDoc(d, fakeShaper{}, Options{}).Pages
	if len(pages) != 2 || bodyText(pages[0]) != "先两行" || bodyText(pages[1]) != "标题甲乙丙丁" {
		t.Fatalf("keep-next pages: %+v", pages)
	}
	d.Body = []docx.Block{p1, paragraph("一\n二\n三")}
	pages = LayoutDoc(d, fakeShaper{}, Options{}).Pages
	if len(pages) != 2 || bodyText(pages[0]) != "先两行" || bodyText(pages[1]) != "一二三" {
		t.Fatalf("widows pages: %+v", pages)
	}
}

func cell(text string) docx.TableCell {
	return docx.TableCell{GridSpan: 1, Blocks: []docx.Block{paragraph(text)}}
}

func TestTableSplitsAcrossPages(t *testing.T) {
	merge := cell("跨页合并")
	merge.GridSpan, merge.VMerge = 2, "restart"
	continuation := docx.TableCell{GridSpan: 2, VMerge: "continue"}
	table := &docx.Table{Grid: []int{700, 700, 1000}, Rows: []docx.Row{
		{Header: true, Cells: []docx.TableCell{cell("甲"), cell("乙"), cell("丙")}},
		{Cells: []docx.TableCell{merge, cell("A\nB\nC\nD\nE\nF\nG\nH")}},
		{Cells: []docx.TableCell{continuation, cell("I\nJ")}},
	}}
	d := document(130, 63, table)
	l := LayoutDoc(d, fakeShaper{}, Options{})
	if len(l.Pages) < 3 {
		t.Fatalf("expected a split row and repeated headers, got %d pages", len(l.Pages))
	}
	var mergedHeight float64
	var rowText strings.Builder
	fragments := 0
	for i, page := range l.Pages {
		tb, ok := page.Body[0].(TableBox)
		if !ok || len(tb.Rows) < 2 || !tb.Rows[0].Header || tb.Rows[0].Repeat != (i != 0) {
			t.Fatalf("page %d missing table header: %+v", i+1, page.Body)
		}
		if tb.Bounds().Y+tb.Bounds().H > 58 {
			t.Fatalf("table overflow on page %d: %+v", i+1, tb)
		}
		for _, c := range tb.Cells {
			if c.OriginRow == 1 && c.Column == 0 {
				if c.Bounds.W != 70 || c.ColumnSpan != 2 {
					t.Fatalf("merged geometry: %+v", c)
				}
				mergedHeight += c.Bounds.H
				fragments++
			}
			if c.OriginRow > 0 && c.Column == 2 {
				rowText.WriteString(bodyText(Page{Body: c.Content}))
			}
		}
	}
	if fragments < 2 || mergedHeight < 100 || rowText.String() != "ABCDEFGHIJ" {
		t.Fatalf("merged fragments=%d height=%v, text=%q", fragments, mergedHeight, rowText.String())
	}
}

func TestFloatImageWrapSquare(t *testing.T) {
	img := &docx.Image{Floating: true, Wrap: "square", WidthEMU: 30 * 12700, HeightEMU: 15 * 12700}
	p := paragraph("甲乙丙丁戊己庚辛壬癸天干地支")
	p.Inlines = append([]docx.Inline{img}, p.Inlines...)
	d := document(100, 100, p)
	page := LayoutDoc(d, fakeShaper{}, Options{}).Pages[0]
	image, ok := page.Body[0].(ImageBox)
	if !ok || image.Bounds().X != 5 || image.Bounds().W != 30 {
		t.Fatalf("float box: %+v", page.Body[0])
	}
	lines := page.Body[1].(ParaBox).Lines
	if len(lines) < 3 || lines[0].X < 30 || lines[2].X != 0 {
		t.Fatalf("square wrap lines: %+v", lines)
	}
	img.Wrap = "behind"
	pb := LayoutDoc(d, fakeShaper{}, Options{}).Pages[0].Body[1].(ParaBox)
	if pb.Lines[0].X != 0 {
		t.Fatalf("behind text narrowed line: %+v", pb.Lines[0])
	}
}

func TestInlineImageChangesLineHeight(t *testing.T) {
	p := paragraph("图")
	img := &docx.Image{WidthEMU: 25 * 12700, HeightEMU: 30 * 12700}
	p.Inlines = append(p.Inlines, img)
	box := LayoutDoc(document(70, 90, p), fakeShaper{}, Options{}).Pages[0].Body[0].(ParaBox)
	if len(box.Images) != 1 || box.Images[0].Bounds().X != 10 || box.Lines[0].Height < 30 {
		t.Fatalf("inline image geometry: %+v", box)
	}
}

func TestHeaderFooterPageNumbers(t *testing.T) {
	p2, p3 := paragraph("二"), paragraph("三")
	p2.Props.PageBreakBefore, p3.Props.PageBreakBefore = true, true
	d := document(100, 100, paragraph("一"), p2, p3)
	d.Sections[0].TitlePg = true
	d.Sections[0].HeaderRefs = map[string]string{"first": "first", "even": "even", "default": "default"}
	d.Sections[0].FooterRefs = map[string]string{"default": "footer"}
	d.Settings.EvenAndOddHeaders = true
	d.Headers["first"] = []docx.Block{paragraph("首页")}
	d.Headers["even"] = []docx.Block{paragraph("偶数页")}
	d.Headers["default"] = []docx.Block{paragraph("其他页")}
	d.Footers["footer"] = []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{
		&docx.Field{Instruction: "PAGE", Kind: "simple"},
		&docx.Run{Text: " / ", Props: docx.RunProps{SizeHalfPt: 20}},
		&docx.Field{Instruction: "NUMPAGES", Kind: "simple"},
	}}}
	d.Sections[0].FooterRefs["first"] = "footer"
	l := LayoutDoc(d, fakeShaper{}, Options{})
	for i, want := range []string{"首页", "偶数页", "其他页"} {
		if header := bodyText(Page{Body: l.Pages[i].Header}); header != want {
			t.Errorf("header %d = %q, want %q", i+1, header, want)
		}
	}
	if got := bodyText(Page{Body: l.Pages[1].Footer}); got != "2 / 3" {
		t.Fatalf("footer = %q", got)
	}
}

func TestFootnotesOnPage(t *testing.T) {
	p := paragraph("脚注在本页")
	p.Props.PageBreakBefore = true
	p.Inlines = append(p.Inlines, &docx.FootnoteRef{ID: 2}, &docx.FootnoteRef{ID: 5, Endnote: true})
	d := document(100, 110, paragraph("第一页"), p)
	d.Footnotes[2] = []docx.Block{paragraph("脚注正文")}
	d.Endnotes[5] = []docx.Block{paragraph("尾注正文")}
	l := LayoutDoc(d, fakeShaper{}, Options{})
	if len(l.Pages[0].Footnotes) != 0 || len(l.Pages[1].Footnotes) != 1 ||
		bodyText(Page{Body: l.Pages[1].Footnotes}) != "1 脚注正文" ||
		!strings.Contains(bodyText(l.Pages[len(l.Pages)-1]), "i 尾注正文") {
		t.Fatalf("note placement: %+v", l.Pages)
	}
}

func TestTOCPageNumbers(t *testing.T) {
	field := &docx.Paragraph{Inlines: []docx.Inline{&docx.Field{Instruction: "TOC \\o \"1-2\"", Kind: "simple"}}}
	heading1, heading2 := paragraph("第一章"), paragraph("第二章")
	heading1.Props.StyleID, heading2.Props.StyleID = "Heading1", "Heading2"
	heading1.Props.PageBreakBefore, heading2.Props.PageBreakBefore = true, true
	d := document(150, 100, field, heading1, heading2)
	l := LayoutDoc(d, fakeShaper{}, Options{})
	if got := bodyText(l.Pages[0]); got != "第一章\t2第二章\t3" {
		t.Fatalf("generated TOC = %q", got)
	}
	want := []Heading{{Text: "第一章", Level: 1, Page: 2, Path: []int{1}}, {Text: "第二章", Level: 2, Page: 3, Path: []int{2}}}
	if !reflect.DeepEqual(l.Headings, want) {
		t.Fatalf("heading locations: %+v", l.Headings)
	}
}

type countShaper struct {
	calls []string
}

func (s *countShaper) Shape(r []rune, f FontSpec, size float64) []Glyph {
	s.calls = append(s.calls, string(r))
	return fakeShaper{}.Shape(r, f, size)
}

func TestRelayoutIncremental(t *testing.T) {
	d := document(140, 60)
	for range 100 {
		d.Body = append(d.Body, paragraph("页面段落"))
	}
	shaper := &countShaper{}
	l := LayoutDoc(d, shaper, Options{})
	first := &l.Pages[0].Body[0]
	shaper.calls = nil
	d.Body[49].(*docx.Paragraph).SetText("更改后的段落")
	changed := l.Relayout([]int{49})
	if !reflect.DeepEqual(shaper.calls, []string{"更改后的段落"}) {
		t.Fatalf("reshaped %+v", shaper.calls)
	}
	if len(changed) == 0 || changed[0] != 9 || first != &l.Pages[0].Body[0] {
		t.Fatalf("unaffected pages were discarded: %v", changed)
	}
	if full := LayoutDoc(d, fakeShaper{}, Options{}); !reflect.DeepEqual(l.Pages, full.Pages) {
		t.Fatal("incremental layout diverged from clean layout")
	}
}

func BenchmarkLayout100Pages(b *testing.B) {
	d := document(595, 842)
	for i := 0; i < 100; i++ {
		p := paragraph(strings.Repeat("中文排版和可回退字体，与 English 字词混合。", 55))
		p.Props.PageBreakBefore = i != 0
		d.Body = append(d.Body, p)
	}
	b.ReportAllocs()
	for b.Loop() {
		LayoutDoc(d, fakeShaper{}, Options{})
	}
}

func TestFirstPageCallbackStopsAfterInitialLayout(t *testing.T) {
	d := document(100, 60, paragraph("首屏"))
	published := 0
	l := LayoutDoc(d, fakeShaper{}, Options{OnPage: func(_ int, _ Page) { published++ }})
	if published != 1 {
		t.Fatalf("initial layout published %d pages", published)
	}
	d.Body[0].(*docx.Paragraph).SetText("修改")
	l.Relayout([]int{0})
	if published != 1 {
		t.Fatalf("edit called the initial-load hook again %d times", published-1)
	}
}

func TestTableAutoWidthUsesGridTracks(t *testing.T) {
	table := &docx.Table{
		Props: docx.TableProps{WidthType: "auto"},
		Grid:  []int{400, 800},
		Rows:  []docx.Row{{Cells: []docx.TableCell{cell("A"), cell("B")}}},
	}
	d := document(200, 100, table)
	page := LayoutDoc(d, fakeShaper{}, Options{}).Pages[0]
	box := page.Body[0].(TableBox)
	if box.Frame.W != 60 || box.Cells[0].Bounds.W != 20 || box.Cells[1].Bounds.W != 40 {
		t.Fatalf("table width=%v and cell widths=%v, %v, want 60 with 20 and 40 point tracks",
			box.Frame.W, box.Cells[0].Bounds.W, box.Cells[1].Bounds.W)
	}
}
