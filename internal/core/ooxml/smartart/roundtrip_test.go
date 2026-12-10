package smartart_test

import (
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/slidepaint"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

const (
	a          = "http://schemas.openxmlformats.org/drawingml/2006/main"
	dgm        = "http://schemas.openxmlformats.org/drawingml/2006/diagram"
	dsp        = "http://schemas.microsoft.com/office/drawing/2008/diagram"
	drawingRel = "http://schemas.microsoft.com/office/2007/relationships/diagramDrawing"
	r          = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	w          = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	wp         = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	p          = "http://schemas.openxmlformats.org/presentationml/2006/main"
)

const textBody = `<a:bodyPr anchor="ctr"/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r><a:rPr sz="1800"><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>收集需求</a:t></a:r></a:p>`
const diagramData = `<dgm:dataModel xmlns:dgm="` + dgm + `" xmlns:dsp="` + dsp + `" xmlns:a="` + a + `"><dgm:ptLst>
<dgm:pt modelId="root" type="doc"/><dgm:pt modelId="content"><dgm:t>` + textBody + `</dgm:t></dgm:pt>
<dgm:pt modelId="label" type="pres"><dgm:prSet presAssocID="content"/></dgm:pt>
</dgm:ptLst><dgm:cxnLst><dgm:cxn modelId="map" type="presOf" srcId="content" destId="label"/></dgm:cxnLst>
<dgm:extLst><a:ext uri="diagram-cache"><dsp:dataModelExt relId="rIdDrawing"/></a:ext></dgm:extLst></dgm:dataModel>`
const diagramDrawing = `<dsp:drawing xmlns:dsp="` + dsp + `" xmlns:a="` + a + `"><dsp:spTree><dsp:nvGrpSpPr/><dsp:grpSpPr/>
<dsp:sp modelId="label"><dsp:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1270000" cy="635000"/></a:xfrm>
<a:prstGeom prst="roundRect"/><a:solidFill><a:srgbClr val="1862AB"/></a:solidFill></dsp:spPr><dsp:txBody>` + textBody + `</dsp:txBody></dsp:sp>
<dsp:sp modelId="connector"><dsp:spPr><a:xfrm><a:off x="1270000" y="190500"/><a:ext cx="635000" cy="254000"/></a:xfrm>
<a:prstGeom prst="rightArrow"/><a:solidFill><a:srgbClr val="20834E"/></a:solidFill></dsp:spPr></dsp:sp>
</dsp:spTree></dsp:drawing>`
const graphic = `<a:graphic><a:graphicData uri="` + dgm + `"><dgm:relIds r:dm="rIdData"/></a:graphicData></a:graphic>`

func addDiagram(pkg *opc.Package, owner, folder string) {
	pkg.AddPart(folder+"/data.xml", "application/vnd.openxmlformats-officedocument.drawingml.diagramData+xml", []byte(diagramData))
	pkg.AddPart(folder+"/drawing.xml", "application/vnd.ms-office.drawingml.diagramDrawing+xml", []byte(diagramDrawing))
	pkg.AddRelationship(owner, opc.Rel{ID: "rIdData", Type: r + "/diagramData", Target: "/" + folder + "/data.xml"})
	pkg.AddRelationship(folder+"/data.xml", opc.Rel{ID: "rIdDrawing", Type: drawingRel, Target: "drawing.xml"})
}

func wordFixture(t *testing.T) string {
	t.Helper()
	pkg := opc.New()
	const part = "word/document.xml"
	pkg.AddPart(part, "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml", []byte(`<w:document xmlns:w="`+w+`" xmlns:a="`+a+`" xmlns:wp="`+wp+`" xmlns:dgm="`+dgm+`" xmlns:r="`+r+`"><w:body>
<w:p><w:r><w:drawing><wp:inline><wp:extent cx="1905000" cy="635000"/><wp:docPr id="1" name="流程图"/>`+graphic+`</wp:inline></w:drawing></w:r></w:p>
<w:sectPr/></w:body></w:document>`))
	pkg.AddRel("", r+"/officeDocument", part)
	addDiagram(pkg, part, "word/diagrams")
	path := filepath.Join(t.TempDir(), "smartart.docx")
	if err := opc.SaveFile(path, pkg); err != nil {
		t.Fatal(err)
	}
	return path
}

func slideFixture(t *testing.T) string {
	t.Helper()
	pkg := opc.New()
	const main = "ppt/presentation.xml"
	const slide = "ppt/slides/slide.xml"
	pkg.AddPart(main, "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml", []byte(`<p:presentation xmlns:p="`+p+`" xmlns:a="`+a+`" xmlns:r="`+r+`"><p:sldIdLst><p:sldId id="256" r:id="rIdSlide"/></p:sldIdLst><p:sldSz cx="9144000" cy="5143500"/></p:presentation>`))
	pkg.AddRel("", r+"/officeDocument", main)
	pkg.AddPart(slide, "application/vnd.openxmlformats-officedocument.presentationml.slide+xml", []byte(`<p:sld xmlns:p="`+p+`" xmlns:a="`+a+`" xmlns:dgm="`+dgm+`" xmlns:r="`+r+`"><p:cSld><p:spTree>
<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>
<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="流程图"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>
<p:xfrm><a:off x="1270000" y="635000"/><a:ext cx="1905000" cy="635000"/></p:xfrm>`+graphic+`</p:graphicFrame>
</p:spTree></p:cSld></p:sld>`))
	pkg.AddRelationship(main, opc.Rel{ID: "rIdSlide", Type: r + "/slide", Target: "slides/slide.xml"})
	addDiagram(pkg, slide, "ppt/diagrams")
	path := filepath.Join(t.TempDir(), "smartart.pptx")
	if err := opc.SaveFile(path, pkg); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWordLoadsSmartArtAsDrawing(t *testing.T) {
	doc, err := docx.Open(t.Context(), wordFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	inline := doc.Body[0].(*docx.Paragraph).Inlines[0]
	if _, ok := inline.(*docx.Image); !ok {
		t.Fatalf("expected a laid-out drawing, got %T", inline)
	}
}

func slideText(slide *pptx.Slide, pres *pptx.Presentation) string {
	var list paint.List
	var labels strings.Builder
	slidepaint.Paint(&list, slide, pres, 1, slidepaint.Opt{DrawText: func(_ slidepaint.PaintTarget, span slidepaint.TextSpan) {
		labels.WriteString(span.Text)
	}})
	return labels.String()
}

func TestSlidePaintsSmartArtTextAndShape(t *testing.T) {
	pres, err := pptx.Open(t.Context(), slideFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	slide := pres.Slides[0]
	if got := slideText(slide, pres); got != "收集需求" {
		t.Fatalf("painted labels = %q", got)
	}
	thumbnail := slidepaint.Thumbnail(slide, pres, 720, 405, slidepaint.Opt{Origin: geom.Point{}})
	if blue := thumbnail.RGBAAt(115, 65); blue.B < 150 || blue.R > 40 {
		t.Fatalf("first shape fill = %v", blue)
	}
	if green := thumbnail.RGBAAt(217, 75); green.G < 100 || green.R > 50 {
		t.Fatalf("connector fill = %v", green)
	}
}

func TestSmartArtWordSaveReopen(t *testing.T) {
	doc, err := docx.Open(t.Context(), wordFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	para := doc.Body[0].(*docx.Paragraph)
	drawing := para.Inlines[0].(*docx.Image)
	edited, err := doc.EditSmartArt(drawing, []string{"准备发布\n下一步"})
	if err != nil {
		t.Fatal(err)
	}
	doc.EditParagraph(para, para.Props, []docx.Inline{edited})
	path := filepath.Join(t.TempDir(), "edited.docx")
	if err := doc.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	actual, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	diagram := actual.Body[0].(*docx.Paragraph).Inlines[0].(*docx.Image).SmartArt
	if got := diagram.Text()[0].Value; got != "准备发布\n下一步" {
		t.Fatalf("data text = %q", got)
	}
	_, drawingShapes := diagram.Drawing()
	if got := drawingShapes[0].Text.PlainText(); got != "准备发布\n下一步" {
		t.Fatalf("drawing cache = %q", got)
	}
}

func TestSmartArtSlideSaveReopenKeepsDuplicateIndependent(t *testing.T) {
	pres, err := pptx.Open(t.Context(), slideFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	pres.DuplicateSlide(0)
	slide := pres.Slides[0]
	frame := slide.Shapes[0].(*pptx.GraphicFrame)
	if err := slide.EditSmartArt(frame, []string{"准备发布"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "edited.pptx")
	if err := pres.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	pres, err = pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"准备发布", "收集需求"} {
		opened := pres.Slides[i]
		diagram := opened.Shapes[0].(*pptx.GraphicFrame).SmartArt
		if got := diagram.Text()[0].Value; got != want {
			t.Errorf("slide %d data = %q, want %q", i, got, want)
		}
		if got := slideText(opened, pres); got != want {
			t.Errorf("slide %d drawing = %q, want %q", i, got, want)
		}
	}
}

func TestSmartArtHostCacheSharedParagraphs(t *testing.T) {
	pkg := opc.New()
	const owner = "ppt/slides/slide.xml"
	const folder = "ppt/diagrams"
	pkg.AddPart(owner, "application/xml", []byte("<slide/>"))
	data := strings.Replace(diagramData, `</dgm:ptLst>`, `<dgm:pt modelId="child1"><dgm:t>`+strings.ReplaceAll(textBody, "收集需求", "第一项")+`</dgm:t></dgm:pt><dgm:pt modelId="child2"><dgm:t>`+strings.ReplaceAll(textBody, "收集需求", "第二项")+`</dgm:t></dgm:pt></dgm:ptLst>`, 1)
	data = strings.Replace(data, `<dgm:cxn modelId="map" type="presOf" srcId="content" destId="label"/>`,
		`<dgm:cxn modelId="map" type="presOf" srcId="child2" destId="label"/>
		<dgm:cxn type="parOf" srcId="content" destId="child1" srcOrd="0"/>
		<dgm:cxn type="parOf" srcId="content" destId="child2" srcOrd="1"/>`, 1)
	drawing := strings.Replace(diagramDrawing, textBody, `<a:bodyPr/><a:p><a:r><a:t>第一项</a:t></a:r></a:p><a:p><a:r><a:t>第二项</a:t></a:r></a:p>`, 1)
	pkg.AddPart(folder+"/data.xml", "application/xml", []byte(data))
	pkg.AddPart(folder+"/drawing.xml", "application/xml", []byte(drawing))
	pkg.AddRelationship(owner, opc.Rel{ID: "rIdData", Type: r + "/diagramData", Target: "../diagrams/data.xml"})
	pkg.AddRelationship(owner, opc.Rel{ID: "rIdDrawing", Type: drawingRel, Target: "../diagrams/drawing.xml"})
	graphicNode, err := xmlx.Parse([]byte(`<a:graphicData xmlns:a="` + a + `" xmlns:dgm="` + dgm + `" xmlns:r="` + r + `" uri="` + dgm + `"><dgm:relIds r:dm="rIdData"/></a:graphicData>`))
	if err != nil {
		t.Fatal(err)
	}
	diagram := smartart.Read(pkg, owner, r, smartart.References(graphicNode))
	edited, err := diagram.Edit(pkg, owner, r, []string{"收集需求", "调整第一项", "第二项"})
	if err != nil {
		t.Fatal(err)
	}
	edited.UpdateGraphic(graphicNode, r)
	opened := smartart.Read(pkg, owner, r, smartart.References(graphicNode))
	_, nodes := opened.Drawing()
	if got := nodes[0].Text.PlainText(); got != "调整第一项\n第二项" {
		t.Fatalf("shared drawing text = %q", got)
	}
}

func TestSmartArtWordEditorUndoRedo(t *testing.T) {
	doc, err := docx.Open(t.Context(), wordFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	editor := docview.New(doc, nil, layout.Options{})
	para := doc.Body[0].(*docx.Paragraph)
	current := func() *docx.Image { return para.Inlines[0].(*docx.Image) }
	if err := editor.EditSmartArt(current(), []string{"已完成"}); err != nil {
		t.Fatal(err)
	}
	if !editor.Dirty() || current().SmartArt.Text()[0].Value != "已完成" {
		t.Fatal("edit did not update the diagram and dirty state")
	}
	if !editor.Undo() || editor.Dirty() || current().SmartArt.Text()[0].Value != "收集需求" {
		t.Fatal("undo did not restore the original diagram")
	}
	if !editor.Redo() || !editor.Dirty() || current().SmartArt.Text()[0].Value != "已完成" {
		t.Fatal("redo did not restore the updated diagram")
	}
}
