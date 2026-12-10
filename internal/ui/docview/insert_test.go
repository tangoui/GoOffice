package docview

import (
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func textOf(boxes []layout.Box) string {
	var parts []string
	for _, b := range boxes {
		if p, ok := b.(layout.ParaBox); ok {
			parts = append(parts, (layout.Para{Runs: p.Runs}).Text())
		}
	}
	return strings.Join(parts, "\n")
}

func TestImageWrapChangesLayout(t *testing.T) {
	e := editor(strings.Repeat("段落测试", 50))
	im := &docx.Image{WidthEMU: 1270000, HeightEMU: 635000}
	e.InsertInline(im)
	p := e.Layout.Pages[0].Body[0].(layout.ParaBox)
	if len(p.Images) != 1 {
		t.Fatal("missing inline image")
	}
	e.UpdateImage(im, func(p *docx.Image) { p.Floating, p.Wrap = true, "square" })
	p = e.Layout.Pages[0].Body[1].(layout.ParaBox)
	if p.Lines[0].X <= 0 || p.Lines[len(p.Lines)-1].X != 0 {
		t.Fatal("wrap did not change the neighboring line widths")
	}
}

func TestHeaderEditPageNumber(t *testing.T) {
	e := editor("正文")
	if err := e.SetHeaderFooter(0, "default", false, "页眉 ", true); err != nil {
		t.Fatal(err)
	}
	if got := textOf(e.Layout.Pages[0].Header); got != "页眉 1" {
		t.Fatalf("header = %q", got)
	}
	d := roundTrip(t, e)
	if got := textOf(layout.LayoutDoc(d, fixedWidth{}, layout.Options{}).Pages[0].Header); got != "页眉 1" {
		t.Fatalf("reopened header = %q", got)
	}
}

func TestFootnoteJump(t *testing.T) {
	e := editor("正文")
	e.SetCaret(at(0, 2), false)
	id := e.InsertNote(false, "脚注正文")
	page, anchor, found := e.NoteLocation(id, false)
	if !found || page != 0 || Compare(anchor, at(0, 2)) != 0 {
		t.Fatalf("note jump = %d / %#v / %v", page, anchor, found)
	}
	if got := textOf(e.Layout.Pages[0].Footnotes); got != "1 脚注正文" {
		t.Fatalf("note = %q", got)
	}
	if got := roundTrip(t, e).Footnotes[id][0].(*docx.Paragraph).Text(); got != "脚注正文" {
		t.Fatalf("reopened note = %q", got)
	}
}

func TestTOCUpdate(t *testing.T) {
	e := editor("目录之前", "第一个标题", "第二个标题")
	e.SetCaret(at(1, 0), false)
	e.ApplyStyle("Heading1")
	e.SetCaret(at(2, 0), false)
	e.ApplyStyle("Heading2")
	e.SetCaret(at(0, 0), false)
	e.InsertTOC(2)
	e.UpdateTOC()
	got := textOf(e.Layout.Pages[0].Body)
	if !strings.Contains(got, "第一个标题\t1\n第二个标题\t1") {
		t.Fatalf("TOC in %q", got)
	}
}

func TestSectionBreakLandscape(t *testing.T) {
	e := editor("前一节", "下一节")
	e.SetCaret(at(0, 0), false)
	e.InsertSection(true)
	if len(e.Layout.Pages) != 2 || e.Layout.Pages[1].Size.W <= e.Layout.Pages[1].Size.H {
		t.Fatal("landscape section did not start on another page")
	}
	d := roundTrip(t, e)
	if len(d.Sections) != 2 || !d.Sections[1].Landscape || d.Sections[0].EndBlock != 1 {
		t.Fatalf("reopened sections = %+v", d.Sections)
	}
}

func roundTrip(t *testing.T, e *Editor) *docx.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.docx")
	if err := e.Document.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	d, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestTableRectangularMergeRoundTrip(t *testing.T) {
	e := editor("正文")
	e.InsertTable(3, 3, false)
	e.SetCaret(Pos{Path: []int{1, 0, 0, 0}}, false)
	e.Type("左上", timeZero)
	e.SetCaret(Pos{Path: []int{1, 1, 1, 0}}, false)
	e.Type("右下", timeZero)
	e.SetCaret(Pos{Path: []int{1, 0, 0, 0}}, false)
	e.SetCaret(Pos{Path: []int{1, 1, 1, 0}, Offset: 2}, true)
	e.TableCommand("merge")
	table := roundTrip(t, e).Body[1].(*docx.Table)
	if table.Rows[0].Cells[0].VMerge != "restart" || table.Rows[1].Cells[0].VMerge != "continue" ||
		table.Rows[0].Cells[0].GridSpan != 2 || table.Rows[1].Cells[0].GridSpan != 2 {
		t.Fatalf("merge did not produce a 2×2 region: %+v", table.Rows)
	}
	e.SetCaret(Pos{Path: []int{1, 0, 0, 0}}, false)
	e.TableCommand("split")
	table = roundTrip(t, e).Body[1].(*docx.Table)
	if len(table.Rows[0].Cells) != 3 || len(table.Rows[1].Cells) != 3 || table.Rows[1].Cells[0].VMerge != "" {
		t.Fatalf("split did not restore the rectangular grid: %+v", table.Rows)
	}
}
