package docx

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/opc"
)

func openFixture(t testing.TB, name string) *Document {
	t.Helper()
	d, err := Open(context.Background(), filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestReadBasic(t *testing.T) {
	d := openFixture(t, "basic.docx")
	heading := d.Body[0].(*Paragraph)
	if heading.Props.StyleID != "Heading1" || !heading.Props.KeepNext || heading.Text() != "Heading" ||
		d.Styles.ByID["Heading1"].Name != "heading 1" {
		t.Fatalf("heading: %+v", heading)
	}
	p := d.Body[1].(*Paragraph)
	if p.Props.Align != "center" || p.Props.IndentLeftTwips != 720 || p.Props.IndentRightTwips != 120 ||
		p.Props.IndentFirstTwips != 360 || p.Props.SpacingBeforeTwips != 120 ||
		p.Props.SpacingAfterTwips != 240 || p.Props.Line != 360 || p.Props.LineRule != "auto" {
		t.Fatalf("paragraph props: %+v", p.Props)
	}
	run := p.Inlines[0].(*Run)
	if run.Text != " Formatted " || run.Props != (RunProps{FontASCII: "Aptos", FontEastAsia: "SimSun",
		Bold: true, Italic: true, Underline: "single", Color: "336699", SizeHalfPt: 28}) {
		t.Fatalf("run: %+v", run)
	}
	for i, fmt := range []string{"decimal", "bullet"} {
		props := d.Body[i+2].(*Paragraph).Props
		if props.NumID != i+1 || d.Numbering.Level(props.NumID, props.NumLevel).Format != fmt {
			t.Fatalf("list %d: %+v", i, props)
		}
	}
	tbl := d.Body[4].(*Table)
	if len(tbl.Grid) != 3 || len(tbl.Rows) != 2 || len(tbl.Rows[0].Cells) != 2 ||
		tbl.Rows[0].Cells[0].GridSpan != 2 || len(tbl.Rows[1].Cells) != 3 ||
		tbl.Rows[0].Cells[0].Shading != "E0ECFF" {
		t.Fatalf("table: %+v", tbl)
	}
	for i, wrap := range []string{"inline", "square"} {
		img := d.Body[5+i].(*Paragraph).Inlines[0].(*Image)
		if img.Wrap != wrap || img.Floating != (i == 1) || img.WidthEMU != 914400 ||
			img.HeightEMU != 457200 || img.RelID != "rIdImage" || (i == 1 && img.OffsetXEMU != 182880) {
			t.Fatalf("image: %+v", img)
		}
	}
	if len(d.Sections) != 2 || !d.Sections[1].Landscape || d.Sections[1].Cols != 2 ||
		d.Sections[0].PageWTwips != 12240 || d.Sections[0].Margins[0] != 1440 {
		t.Fatalf("sections: %+v", d.Sections)
	}
	if d.Headers[d.Sections[0].HeaderRefs["default"]][0].(*Paragraph).Text() != "Header" ||
		d.Footers[d.Sections[0].FooterRefs["default"]][0].(*Paragraph).Inlines[0].(*Field).Instruction != " PAGE " {
		t.Fatal("header or footer missing")
	}
	n := d.Body[8].(*Paragraph)
	if n.Inlines[0].(*FootnoteRef).Endnote || !n.Inlines[1].(*FootnoteRef).Endnote ||
		d.Footnotes[1][0].(*Paragraph).Text() != "Footnote text" ||
		d.Endnotes[1][0].(*Paragraph).Text() != "Endnote text" {
		t.Fatal("footnote or endnote missing")
	}
	if field := d.Body[9].(*SDT).Blocks[0].(*Paragraph).Inlines[0].(*Field); field.Instruction != " TOC \\o \"1-3\" " {
		t.Fatalf("TOC: %+v", field)
	}
	if len(d.Comments) != 1 || d.Comments[0].Text != "Check wording" ||
		d.Body[10].(*Paragraph).Inlines[0].(*CommentRange).ID != d.Comments[0].ID {
		t.Fatal("comment missing")
	}
	revs := d.Body[11].(*Paragraph).Inlines
	if revs[0].(*Ins).Author != "Ada" || revs[1].(*Del).Inlines[0].(*Run).Text != "Removed" {
		t.Fatal("inline revisions missing")
	}
}

func savedDocument(t testing.TB, d *Document) *Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "saved.docx")
	if err := d.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	out, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func partData(p *opc.Package) map[string][]byte {
	m := make(map[string][]byte)
	for _, part := range p.Parts() {
		m[part.Name] = part.Data()
	}
	return m
}

func TestRoundTripIdentity(t *testing.T) {
	for _, name := range []string{"basic.docx", "ext.docx", "big.docx"} {
		t.Run(name, func(t *testing.T) {
			d := openFixture(t, name)
			if !maps.EqualFunc(partData(d.pkg), partData(savedDocument(t, d).pkg), bytes.Equal) {
				t.Fatal("part bytes changed")
			}
		})
	}
}

func TestEditKeepsRaw(t *testing.T) {
	d := openFixture(t, "ext.docx")
	before := partData(d.pkg)
	p := d.Body[0].(*Paragraph)
	if len(p.Raw) != 1 {
		t.Fatalf("unknown paragraph children: %+v", p.Raw)
	}
	p.SetText(" New text ")
	out := savedDocument(t, d)
	if got := out.Body[0].(*Paragraph).Text(); got != " New text " {
		t.Fatalf("text = %q", got)
	}
	main := out.pkg.Part("word/document.xml").Data()
	for _, raw := range []string{
		`<w:p w14:paraId="01AB0001">`, `<w:r w14:textId="01AB00AA">`,
		`<w:p w14:paraId="01AB0002"><w:r><w:t>Untouched</w:t></w:r></w:p>`,
		`<mc:Choice Requires="w14"><w:r><w:t>Choice</w:t></w:r></mc:Choice>`,
	} {
		if !bytes.Contains(main, []byte(raw)) {
			t.Errorf("lost %s", raw)
		}
	}
	for name, data := range before {
		if name != "word/document.xml" && !bytes.Equal(data, out.pkg.Part(name).Data()) {
			t.Errorf("changed %s", name)
		}
	}
}

func TestNewDocument(t *testing.T) {
	d := New()
	p := &Paragraph{}
	p.SetText("hello")
	p.Inlines[0].(*Run).SetProps(RunProps{Bold: true, SizeHalfPt: 22})
	d.InsertParagraph(0, p)
	d.InsertParagraph(0, &Paragraph{})
	d.DeleteBlock(0)
	id := d.AddImage([]byte{1, 2, 3}, "png")
	out := savedDocument(t, d)
	if id == "" || len(out.Body) != 1 || out.Body[0].(*Paragraph).Text() != "hello" || !out.Body[0].(*Paragraph).Inlines[0].(*Run).Props.Bold {
		t.Fatal("new content not persisted")
	}
	for _, r := range out.pkg.Rels(out.main.name) {
		if r.ID == id && out.pkg.Part(opc.Resolve(out.main.name, r.Target)).ContentType == "image/png" {
			return
		}
	}
	t.Fatal("new image relationship missing")
}

func TestCanceledSaveKeepsOriginal(t *testing.T) {
	d := New()
	path := filepath.Join(t.TempDir(), "existing.docx")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Save(ctx, path); err != context.Canceled {
		t.Fatalf("save returned %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "original" {
		t.Fatalf("original changed: %q, %v", b, err)
	}
}

func TestAddImageToExistingParagraph(t *testing.T) {
	d := openFixture(t, "ext.docx")
	id := d.AddImage([]byte{1, 2, 3}, "png")
	p := d.Body[0].(*Paragraph)
	p.Inlines = append(p.Inlines, &Image{RelID: id, WidthEMU: 914400, HeightEMU: 457200})
	out := savedDocument(t, d)
	items := out.Body[0].(*Paragraph).Inlines
	img, ok := items[len(items)-1].(*Image)
	if id == "" || !ok || img.RelID != id || img.WidthEMU != 914400 {
		t.Fatalf("new image missing: %+v", items)
	}
}

func TestInlineContentControlTextAndRoundTrip(t *testing.T) {
	p := openFixture(t, "basic.docx").pkg
	xml, err := os.ReadFile("testdata/inline-sdt.xml")
	if err != nil {
		t.Fatal(err)
	}
	p.Part("word/document.xml").SetData(xml)
	path := filepath.Join(t.TempDir(), "control.docx")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = p.Save(file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("fixture write: %v, close: %v", err, closeErr)
	}
	d, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	para := d.Body[0].(*Paragraph)
	if got := para.Text(); got != "before inside after" {
		t.Fatalf("visible text = %q", got)
	}
	control, ok := para.Inlines[1].(*Field)
	if !ok || !control.Inlines[0].(*Run).Props.Bold {
		t.Fatalf("formatted control = %#v", para.Inlines[1])
	}
	control.Inlines[0].(*Run).setText("edited")
	saved := savedDocument(t, d)
	body := saved.pkg.Part("word/document.xml").Data()
	for _, expected := range []string{`w:val="Original label"`, `w:val="control-id"`, `<w:sdtContent>`} {
		if !bytes.Contains(body, []byte(expected)) {
			t.Errorf("lost control markup %s", expected)
		}
	}
	if got := saved.Body[0].(*Paragraph).Text(); got != "before edited after" {
		t.Fatalf("saved text = %q", got)
	}
}
