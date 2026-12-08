package layout

import (
	"path/filepath"
	"testing"

	"gooffice/internal/ooxml/docx"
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
