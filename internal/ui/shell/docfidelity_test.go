package shell

import (
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"golang.org/x/image/font/gofont/goregular"

	"onepage-office/internal/core/fontfallback"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/ui/documentfont"
	"onepage-office/internal/ui/layout"
)

func wordFidelityFixture(t *testing.T, body, styles, references, header, footer string) string {
	t.Helper()
	const word = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	const contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml."
	const main = "word/document.xml"
	pkg := opc.New()
	pkg.AddPart(main, contentType+"document.main+xml", []byte(
		`<w:document xmlns:w="`+word+`" xmlns:r="`+rel+`"><w:body>`+body+
			`<w:sectPr>`+references+`<w:pgSz w:w="4000" w:h="4000"/>
			<w:pgMar w:top="400" w:bottom="400" w:left="400" w:right="400" w:header="300" w:footer="300"/>
			</w:sectPr></w:body></w:document>`))
	pkg.AddRel("", rel+"/officeDocument", main)
	for _, part := range []struct{ name, tag, xml string }{
		{"styles", "styles", styles}, {"header", "hdr", header}, {"footer", "ftr", footer},
	} {
		if part.xml == "" {
			continue
		}
		name := part.name + ".xml"
		pkg.AddPart("word/"+name, contentType+part.name+"+xml", []byte(
			`<w:`+part.tag+` xmlns:w="`+word+`" xmlns:r="`+rel+
				`" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
				xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+
				part.xml+`</w:`+part.tag+`>`))
		pkg.AddRelationship(main, opc.Rel{ID: part.name, Type: rel + "/" + part.name, Target: name})
	}
	path := filepath.Join(t.TempDir(), "layout.docx")
	if err := opc.SaveFileContext(t.Context(), path, pkg); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDOCXFidelityTableBorders(t *testing.T) {
	const styles = `<w:style w:type="table" w:styleId="Grid">
		<w:tblPr><w:tblBorders><w:insideV w:val="single" w:color="FF0000" w:sz="16"/>
		<w:insideH w:val="single" w:color="FF00FF" w:sz="16"/>
		<w:left w:val="single" w:color="000000" w:sz="16"/>
		<w:right w:val="single" w:color="FF0000" w:sz="16"/></w:tblBorders></w:tblPr>
	</w:style><w:style w:type="table" w:styleId="Derived"><w:basedOn w:val="Grid"/></w:style>`
	path := wordFidelityFixture(t, `<w:tbl>
		<w:tblPr><w:tblStyle w:val="Derived"/><w:tblBorders>
			<w:right w:val="single" w:color="0000FF" w:sz="16"/>
		</w:tblBorders></w:tblPr>
		<w:tblGrid><w:gridCol w:w="1600"/><w:gridCol w:w="1600"/></w:tblGrid>
		<w:tr><w:trPr><w:trHeight w:val="600" w:hRule="exact"/></w:trPr>
			<w:tc><w:p/></w:tc><w:tc><w:p/></w:tc></w:tr>
		<w:tr><w:trPr><w:trHeight w:val="600" w:hRule="exact"/></w:trPr>
			<w:tc><w:tcPr><w:tcBorders><w:right w:val="nil"/></w:tcBorders></w:tcPr><w:p/></w:tc>
			<w:tc><w:p/></w:tc></w:tr>
		<w:tr><w:trPr><w:trHeight w:val="600" w:hRule="exact"/></w:trPr>
			<w:tc><w:tcPr><w:tcBorders><w:right w:val="single" w:color="00FF00" w:sz="16"/></w:tcBorders></w:tcPr><w:p/></w:tc>
			<w:tc><w:tcPr><w:tcBorders><w:left w:val="nil"/></w:tcBorders></w:tcPr><w:p/></w:tc></w:tr>
		<w:tr><w:trPr><w:trHeight w:val="600" w:hRule="exact"/></w:trPr>
			<w:tc><w:tcPr><w:tcBorders><w:end w:val="single" w:color="FF0000" w:sz="8"/></w:tcBorders></w:tcPr><w:p/></w:tc>
			<w:tc><w:tcPr><w:tcBorders><w:start w:val="thick" w:color="0000FF" w:sz="24"/></w:tcBorders></w:tcPr><w:p/></w:tc></w:tr>
	</w:tbl>`, styles, "", "", "")
	d, err := InspectFidelity(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	page, err := d.Render(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		label string
		point image.Point
		want  color.NRGBA
	}{
		{"inherited insideV", image.Pt(79, 28), color.NRGBA{R: 255, A: 255}},
		{"inherited insideH", image.Pt(40, 39), color.NRGBA{R: 255, B: 255, A: 255}},
		{"nil masks inherited insideV", image.Pt(79, 52), color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
		{"visible neighbor survives nil", image.Pt(79, 76), color.NRGBA{G: 255, A: 255}},
		{"direct table edge wins", image.Pt(143, 28), color.NRGBA{B: 255, A: 255}},
		{"style outer edge", image.Pt(16, 28), color.NRGBA{A: 255}},
		{"shared edge selects stronger border", image.Pt(79, 100), color.NRGBA{B: 255, A: 255}},
	} {
		got := color.NRGBAModel.Convert(page.At(test.point.X, test.point.Y)).(color.NRGBA)
		// The 0.8x fidelity rasterizer antialiases the single-pixel edges.
		near := func(got, want uint8) bool { return int(got)-int(want) <= 55 && int(want)-int(got) <= 55 }
		if !near(got.R, test.want.R) || !near(got.G, test.want.G) || !near(got.B, test.want.B) || got.A != test.want.A {
			t.Errorf("%s at %v = %v, want %v", test.label, test.point, got, test.want)
		}
	}
}

func TestDOCXFidelityMergedCellBorders(t *testing.T) {
	path := wordFidelityFixture(t, `<w:tbl>
		<w:tblPr><w:tblBorders><w:insideH w:val="single"/></w:tblBorders></w:tblPr>
		<w:tblGrid><w:gridCol w:w="1600"/><w:gridCol w:w="1600"/></w:tblGrid>
		<w:tr><w:trPr><w:trHeight w:val="600" w:hRule="exact"/></w:trPr>
			<w:tc><w:tcPr><w:vMerge w:val="restart"/><w:tcBorders>
				<w:right w:val="single" w:color="FF0000" w:sz="24"/>
			</w:tcBorders></w:tcPr><w:p/></w:tc><w:tc><w:p/></w:tc>
		</w:tr>
		<w:tr><w:trPr><w:trHeight w:val="600" w:hRule="exact"/></w:trPr>
			<w:tc><w:tcPr><w:vMerge/><w:tcBorders>
				<w:right w:val="none"/><w:bottom w:val="single" w:color="0000FF" w:sz="24"/>
			</w:tcBorders></w:tcPr><w:p/></w:tc><w:tc><w:p/></w:tc>
		</w:tr>
	</w:tbl>`, "", "", "", "")
	doc, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	table := layout.LayoutDoc(doc, docShaper{}, layout.Options{}).Pages[0].Body[0].(layout.TableBox)
	var redSide, blueBottom, inside bool
	for _, edge := range table.Edges {
		redSide = redSide || edge.X1 == 80 && edge.X2 == 80 && edge.Y1 == 0 && edge.Y2 == 30 && edge.Border.Color == "FF0000"
		blueBottom = blueBottom || edge.X1 == 0 && edge.X2 == 80 && edge.Y1 == 60 && edge.Y2 == 60 && edge.Border.Color == "0000FF"
		inside = inside || edge.X1 == 0 && edge.Y1 == 30 && edge.Y2 == 30 || edge.X1 == 80 && edge.X2 == 80 && edge.Y1 == 30
	}
	if !redSide || !blueBottom || inside {
		t.Errorf("merged cell edges: red side %v, blue bottom %v, removed edges present %v", redSide, blueBottom, inside)
	}
}

func TestDOCXFidelityRowHeight(t *testing.T) {
	const tallCell = `<w:tc><w:p><w:pPr><w:spacing w:line="600" w:lineRule="exact"/></w:pPr>
		<w:r><w:t>Unrelated fixture text</w:t></w:r></w:p></w:tc>`
	path := wordFidelityFixture(t, `<w:tbl>
		<w:tr><w:trPr><w:trHeight w:val="1000" w:hRule="atLeast"/></w:trPr>`+tallCell+`</w:tr>
		<w:tr><w:trPr><w:trHeight w:val="200" w:hRule="exact"/></w:trPr>`+tallCell+`</w:tr>
		<w:tr><w:trPr><w:trHeight w:val="2000" w:hRule="auto"/></w:trPr>`+tallCell+`</w:tr>
		<w:tr><w:trPr><w:trHeight w:val="1400"/></w:trPr>`+tallCell+`</w:tr>
	</w:tbl>`, "", "", "", "")
	d, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	pages := layout.LayoutDoc(d, docShaper{}, layout.Options{}).Pages
	rows := pages[0].Body[0].(layout.TableBox).Rows
	for i, want := range []float64{50, 10, 36} {
		if got := rows[i].Height; got != want {
			t.Errorf("row %d height = %g, want %g", i, got, want)
		}
	}
	if len(pages) != 2 || len(rows) != 3 {
		t.Fatalf("want last row to move to page 2, got %d pages and %d rows on page 1", len(pages), len(rows))
	}
	if last := pages[1].Body[0].(layout.TableBox).Rows[0]; last.Height != 70 || last.Index != 3 {
		t.Errorf("row on page 2 = %+v, want row 3 at 70 points", last)
	}
}

func TestDOCXFidelityCellLineBoundsAndAlignment(t *testing.T) {
	path := wordFidelityFixture(t, `<w:tbl>
		<w:tr><w:trPr><w:trHeight w:val="100" w:hRule="atLeast"/></w:trPr>
			<w:tc><w:p><w:pPr><w:spacing w:line="120" w:lineRule="exact"/></w:pPr>
				<w:r><w:rPr><w:sz w:val="36"/></w:rPr><w:t>Wide glyphs</w:t><w:br/><w:t>Second line</w:t></w:r>
			</w:p></w:tc></w:tr>
		<w:tr><w:trPr><w:trHeight w:val="1000" w:hRule="atLeast"/></w:trPr>
			<w:tc><w:tcPr><w:vAlign w:val="center"/></w:tcPr><w:p><w:r><w:t>Centered</w:t></w:r></w:p></w:tc></w:tr>
	</w:tbl>`, "", "", "", "")
	doc, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	table := layout.LayoutDoc(doc, docShaper{}, layout.Options{}).Pages[0].Body[0].(layout.TableBox)
	lines := table.Cells[0].Content[0].(layout.ParaBox).Lines
	if len(lines) != 2 || lines[0].Height <= 6 || lines[1].Height <= 6 || table.Rows[0].Height <= 18 {
		t.Errorf("atLeast row retained infeasible exact line spacing: row height %g, lines %+v", table.Rows[0].Height, lines)
	}
	cell := table.Cells[1]
	text := cell.Content[0].Bounds()
	if gap := (cell.Bounds.H-text.H)/2 - text.Y; gap < -.01 || gap > .01 {
		t.Errorf("vertical centering: paragraph=%+v cell=%+v", text, cell.Bounds)
	}
}

func TestDOCXFidelityManuscriptGridIsViewOnly(t *testing.T) {
	path := wordFidelityFixture(t, "", "", `<w:docGrid w:type="lines" w:linePitch="300"/>`, "", "")
	doc, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	view := newWordDocumentFor(doc)
	page := view.editor.Layout.Pages[0]
	rect := geom.R(0, 0, float32(page.Size.W), float32(page.Size.H))
	var list paint.List
	p := wordPainter{list: &list, view: view, scale: 1}
	p.pageAppearance(page, rect)
	if len(list.Ops) != 0 {
		t.Error("manuscript grid was visible by default")
	}
	p.showGrid = true
	p.pageAppearance(page, rect)
	if len(list.Ops) == 0 {
		t.Error("grid view did not paint manuscript lines")
	}
	print := wordPrintFrames(view, []int{1}, false)[0]
	if len(print.list.Ops) != 0 {
		t.Error("manuscript grid was printed")
	}
}

func TestDOCXFidelityHeaderFooterReserveSpace(t *testing.T) {
	const line = `<w:p><w:pPr><w:spacing w:line="600" w:lineRule="exact"/></w:pPr>
		<w:r><w:t>Fixture</w:t></w:r></w:p>`
	const floating = `<w:p><w:pPr><w:spacing w:line="200" w:lineRule="exact"/></w:pPr>
		<w:r><w:drawing><wp:anchor><wp:positionH relativeFrom="column"><wp:align>right</wp:align></wp:positionH>
		<wp:positionV relativeFrom="paragraph"><wp:posOffset>127000</wp:posOffset></wp:positionV>
		<wp:extent cx="254000" cy="381000"/><wp:wrapNone/><a:blip r:embed="fixture"/>
		</wp:anchor></w:drawing></w:r></w:p>`
	path := wordFidelityFixture(t, strings.Repeat(line, 4), "",
		`<w:headerReference w:type="default" r:id="header"/><w:footerReference w:type="default" r:id="footer"/>`,
		floating, line)
	d, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	pages := layout.LayoutDoc(d, docShaper{}, layout.Options{}).Pages
	first := pages[0]
	if got := first.Body[0].Bounds().Y; got != 55 {
		t.Errorf("body starts at %g, want 55 points", got)
	}
	if got := first.Header[0].Bounds(); got.X != 160 || got.Y != 25 {
		t.Errorf("floating header image = %+v, want X=160 Y=25", got)
	}
	if len(pages) != 2 || len(first.Body) != 3 {
		t.Errorf("want footer to push fourth paragraph to page 2, got %d pages and %d paragraphs on page 1", len(pages), len(first.Body))
	}
}

func TestDOCXFidelityInlineHeaderImageReservesSpace(t *testing.T) {
	const header = `<w:p><w:r><w:drawing><wp:inline>
		<wp:extent cx="254000" cy="635000"/><a:blip r:embed="fixture"/>
		</wp:inline></w:drawing></w:r></w:p>`
	path := wordFidelityFixture(t, `<w:p/>`, "", `<w:headerReference w:type="default" r:id="header"/>`, header, "")
	doc, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	page := layout.LayoutDoc(doc, docShaper{}, layout.Options{}).Pages[0]
	para := page.Header[0].(layout.ParaBox)
	if len(para.Images) != 1 || para.Images[0].Frame.H != 50 {
		t.Fatalf("want a 50-point inline image, got %+v", para.Images)
	}
	bottom := para.Y + para.Images[0].Frame.Y + para.Images[0].Frame.H
	if y := page.Body[0].Bounds().Y; y < bottom || y < 65 {
		t.Errorf("body starts at %g above bottom of inline header image at %g", y, bottom)
	}
}

func TestDOCXFidelityKaiTiUsesInstalledEquivalent(t *testing.T) {
	if err := text.RegisterFont("KaiTi", goregular.TTF); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"楷体", "KaiTi", "楷体_GB2312"} {
		style, replaced := documentfont.Resolve(text.Style{FontFamily: name}, fontfallback.Western, true)
		first, _, _ := strings.Cut(style.FontFamily, ",")
		if replaced || first != "KaiTi" {
			t.Errorf("resolve %q = %q, replaced %v, want KaiTi and no replacement", name, style.FontFamily, replaced)
		}
	}
}
