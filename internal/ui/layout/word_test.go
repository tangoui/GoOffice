package layout

import (
	"bytes"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/xmlx"
)

func TestWordFlowRoundTrip(t *testing.T) {
	d := docx.New()
	d.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{
		&docx.Run{Text: "第一页\n第二页", BreakTypes: map[int]string{3: "page"}},
		&docx.TextBox{WidthEMU: 80 * emuPerPoint, HeightEMU: 50 * emuPerPoint, OffsetXEMU: 35 * emuPerPoint, Blocks: []docx.Block{paragraph("文本框")}},
	}})
	path := filepath.Join(t.TempDir(), "flow.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	d, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	pages := LayoutDoc(d, fakeShaper{}, Options{}).Pages
	if len(pages) != 2 || bodyText(pages[0]) != "第一页" || bodyText(pages[1]) != "第二页\ufffc" {
		t.Fatalf("manual page break lost: pages=%d", len(pages))
	}
	var found bool
	for _, b := range pages[1].Body {
		if box, ok := b.(TextBoxBox); ok {
			found = box.Frame.X == 107 && box.Frame.W == 80 && bodyText(Page{Body: box.Content}) == "文本框"
		}
	}
	if !found {
		t.Fatal("text box was not laid out on its anchor page")
	}
}

func TestExistingEquationIsVisibleAndKeepsXML(t *testing.T) {
	const source = `<m:oMath xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"><m:sSup><m:e><m:r><m:t>x</m:t></m:r></m:e><m:sup><m:r><m:t>2</m:t></m:r></m:sup></m:sSup></m:oMath>`
	node, err := xmlx.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	d := docx.New()
	d.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.RawInline{Node: *node}}})
	path := filepath.Join(t.TempDir(), "equation.docx")
	if err = d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	d, err = docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	p := d.Body[0].(*docx.Paragraph)
	if got := bodyText(LayoutDoc(d, fakeShaper{}, Options{}).Pages[0]); got != "x²" {
		t.Fatalf("equation display = %q", got)
	}
	p.SetText("公式 ")
	if err = d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	d, err = docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	eq := d.Body[0].(*docx.Paragraph).Inlines[1].(*docx.Equation)
	var xml bytes.Buffer
	if err = eq.Node.Encode(&xml); err != nil {
		t.Fatal(err)
	}
	if got := xml.String(); got != source {
		t.Fatalf("equation XML differs: %s", got)
	}
}
