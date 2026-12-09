// Run from the module root with go run ./internal/ooxml/testdata/gen.
package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	xmlDecl = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	typesNS = "http://schemas.openxmlformats.org/package/2006/content-types"
	relsNS  = "http://schemas.openxmlformats.org/package/2006/relationships"
	office  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	ct      = "application/vnd.openxmlformats-officedocument."
	wordNS  = ` xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	pptNS   = ` xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	drawNS  = ` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
	wpdNS   = ` xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"`
	picNS   = ` xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`
	rNS     = ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	mcNS    = ` xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
)

type fixture struct {
	files map[string]string
	types map[string]string
}

func newFixture() fixture { return fixture{map[string]string{}, map[string]string{}} }

func (f fixture) part(name, contentType, data string) {
	f.files[name] = xmlDecl + data
	f.types[name] = contentType
}

type rel struct{ id, kind, target string }

func (f fixture) rels(name string, links ...rel) {
	var b strings.Builder
	for _, r := range links {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s%s" Target="%s"/>`, r.id, office, r.kind, r.target)
	}
	f.files[name] = xmlDecl + `<Relationships xmlns="` + relsNS + `">` + b.String() + `</Relationships>`
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (f fixture) write(name string, contentTypes bool) (err error) {
	if contentTypes {
		var b strings.Builder
		for _, path := range sortedKeys(f.types) {
			fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="%s"/>`, path, f.types[path])
		}
		f.files["[Content_Types].xml"] = xmlDecl + `<Types xmlns="` + typesNS + `">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="png" ContentType="image/png"/>` + b.String() + `</Types>`
	}
	file, err := os.Create(filepath.Join("internal/core/ooxml/testdata", name))
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	z := zip.NewWriter(file)
	for _, path := range sortedKeys(f.files) {
		w, err := z.Create(path)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(f.files[path])); err != nil {
			return err
		}
	}
	return z.Close()
}

func word(body, extraNS string) fixture {
	f := newFixture()
	f.part("word/document.xml", ct+"wordprocessingml.document.main+xml",
		`<w:document`+wordNS+rNS+drawNS+wpdNS+picNS+extraNS+`><w:body>`+body+`</w:body></w:document>`)
	f.rels("_rels/.rels", rel{"rId1", "officeDocument", "word/document.xml"})
	return f
}

func wp(text string) string { return `<w:p><w:r><w:t>` + text + `</w:t></w:r></w:p>` }

func basicWord() fixture {
	f := word(`
<w:p><w:pPr><w:pStyle w:val="Heading1"/><w:keepNext/></w:pPr><w:r><w:t>Heading</w:t></w:r></w:p>
<w:p><w:pPr><w:jc w:val="center"/><w:ind w:left="720" w:right="120" w:firstLine="360"/><w:spacing w:before="120" w:after="240" w:line="360" w:lineRule="auto"/></w:pPr>
<w:r><w:rPr><w:rFonts w:ascii="Aptos" w:eastAsia="SimSun"/><w:b/><w:i/><w:color w:val="336699"/><w:sz w:val="28"/><w:u w:val="single"/></w:rPr><w:t xml:space="preserve"> Formatted </w:t></w:r></w:p>
<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>Numbered</w:t></w:r></w:p>
<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>Bullet</w:t></w:r></w:p>
<w:tbl><w:tblPr><w:tblW w:w="3600" w:type="dxa"/></w:tblPr><w:tblGrid><w:gridCol w:w="1200"/><w:gridCol w:w="1200"/><w:gridCol w:w="1200"/></w:tblGrid>
<w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/><w:shd w:fill="E0ECFF"/></w:tcPr>`+wp("A+B")+`</w:tc><w:tc>`+wp("C")+`</w:tc></w:tr>
<w:tr><w:tc>`+wp("D")+`</w:tc><w:tc>`+wp("E")+`</w:tc><w:tc>`+wp("F")+`</w:tc></w:tr></w:tbl>`+
		wordPicture(false)+wordPicture(true)+`
<w:p><w:pPr><w:sectPr><w:headerReference w:type="default" r:id="rIdHeader"/><w:footerReference w:type="default" r:id="rIdFooter"/><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr></w:pPr></w:p>
<w:p><w:r><w:footnoteReference w:id="1"/></w:r><w:r><w:endnoteReference w:id="1"/></w:r></w:p>
<w:sdt><w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr><w:sdtContent><w:p><w:fldSimple w:instr=" TOC \o &quot;1-3&quot; "><w:r><w:t>Contents</w:t></w:r></w:fldSimple></w:p></w:sdtContent></w:sdt>
<w:p><w:commentRangeStart w:id="0"/><w:r><w:t>Review</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r></w:p>
<w:p><w:ins w:id="1" w:author="Ada" w:date="2026-01-01T12:00:00Z"><w:r><w:t>Inserted</w:t></w:r></w:ins><w:del w:id="2" w:author="Ada" w:date="2026-01-01T12:01:00Z"><w:r><w:delText>Removed</w:delText></w:r></w:del></w:p>
<w:sectPr><w:pgSz w:w="15840" w:h="12240" w:orient="landscape"/><w:cols w:num="2"/></w:sectPr>`, "")
	f.part("word/styles.xml", ct+"wordprocessingml.styles+xml", `<w:styles`+wordNS+`><w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style></w:styles>`)
	f.part("word/numbering.xml", ct+"wordprocessingml.numbering+xml", `<w:numbering`+wordNS+`>
<w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl></w:abstractNum>
<w:abstractNum w:abstractNumId="1"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/></w:lvl></w:abstractNum>
<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num><w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num></w:numbering>`)
	f.part("word/header1.xml", ct+"wordprocessingml.header+xml", `<w:hdr`+wordNS+`>`+wp("Header")+`</w:hdr>`)
	f.part("word/footer1.xml", ct+"wordprocessingml.footer+xml", `<w:ftr`+wordNS+`><w:p><w:fldSimple w:instr=" PAGE "><w:r><w:t>1</w:t></w:r></w:fldSimple></w:p></w:ftr>`)
	f.part("word/footnotes.xml", ct+"wordprocessingml.footnotes+xml", `<w:footnotes`+wordNS+`><w:footnote w:id="1">`+wp("Footnote text")+`</w:footnote></w:footnotes>`)
	f.part("word/endnotes.xml", ct+"wordprocessingml.endnotes+xml", `<w:endnotes`+wordNS+`><w:endnote w:id="1">`+wp("Endnote text")+`</w:endnote></w:endnotes>`)
	f.part("word/comments.xml", ct+"wordprocessingml.comments+xml", `<w:comments`+wordNS+`><w:comment w:id="0" w:author="Ada">`+wp("Check wording")+`</w:comment></w:comments>`)
	f.part("word/settings.xml", ct+"wordprocessingml.settings+xml", `<w:settings`+wordNS+`><w:defaultTabStop w:val="720"/></w:settings>`)
	f.files["word/media/pixel.png"] = pixel
	f.rels("word/_rels/document.xml.rels",
		rel{"rIdStyles", "styles", "styles.xml"}, rel{"rIdNum", "numbering", "numbering.xml"},
		rel{"rIdHeader", "header", "header1.xml"}, rel{"rIdFooter", "footer", "footer1.xml"},
		rel{"rIdFootnote", "footnotes", "footnotes.xml"}, rel{"rIdEndnote", "endnotes", "endnotes.xml"},
		rel{"rIdComments", "comments", "comments.xml"}, rel{"rIdSettings", "settings", "settings.xml"},
		rel{"rIdImage", "image", "media/pixel.png"})
	return f
}

const pixel = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\b\x04\x00\x00\x00\xb5\x1c\f\x02\x00\x00\x00\vIDATx\xdacd\xf8\x0f\x00\x01\x05\x01\x01'\x18\xe3f\x00\x00\x00\x00IEND\xaeB\x60\x82"

func wordPicture(floating bool) string {
	const extent = `<wp:extent cx="914400" cy="457200"/>`
	const drawing = `<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>
<pic:nvPicPr><pic:cNvPr id="0" name="Pixel"/><pic:cNvPicPr/></pic:nvPicPr>
<pic:blipFill><a:blip r:embed="rIdImage"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>
<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="914400" cy="457200"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>
</pic:pic></a:graphicData></a:graphic>`
	placement := `<wp:inline>` + extent + `<wp:docPr id="1" name="Inline image"/>` + drawing + `</wp:inline>`
	if floating {
		placement = `<wp:anchor simplePos="0" relativeHeight="1" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1">
<wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="column"><wp:posOffset>182880</wp:posOffset></wp:positionH>
<wp:positionV relativeFrom="paragraph"><wp:posOffset>91440</wp:posOffset></wp:positionV>` + extent +
			`<wp:wrapSquare wrapText="bothSides"/><wp:docPr id="2" name="Floating image"/>` + drawing + `</wp:anchor>`
	}
	return `<w:p><w:r><w:drawing>` + placement + `</w:drawing></w:r></w:p>`
}

func extendedWord() fixture {
	const diagram = "http://schemas.openxmlformats.org/drawingml/2006/diagram"
	f := word(`<w:p w14:paraId="01AB0001"><w:r w14:textId="01AB00AA"><w:t>Editable</w:t></w:r><mc:AlternateContent>
<mc:Choice Requires="w14"><w:r><w:t>Choice</w:t></w:r></mc:Choice><mc:Fallback><w:r><w:t>Fallback</w:t></w:r></mc:Fallback>
</mc:AlternateContent></w:p><w:p w14:paraId="01AB0002"><w:r><w:t>Untouched</w:t></w:r></w:p>
<w:p><w:r><w:drawing><wp:inline><wp:extent cx="914400" cy="914400"/><wp:docPr id="1" name="SmartArt"/><a:graphic>
<a:graphicData uri="`+diagram+`"><dgm:relIds r:dm="rIdDiagram"/></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`,
		mcNS+` xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" mc:Ignorable="w14" xmlns:dgm="`+diagram+`"`)
	f.part("word/diagrams/data1.xml", ct+"drawingml.diagramData+xml", `<dgm:dataModel xmlns:dgm="`+diagram+`"><dgm:ptLst/><dgm:cxnLst/></dgm:dataModel>`)
	f.part("customXml/item1.xml", "application/xml", `<custom xmlns="urn:fixture:custom"><value>preserve</value></custom>`)
	f.rels("word/_rels/document.xml.rels", rel{"rIdDiagram", "diagramData", "diagrams/data1.xml"}, rel{"rIdCustom", "customXml", "../customXml/item1.xml"})
	return f
}

func main() {
	big := strings.Builder{}
	for i := range 10_000 {
		fmt.Fprintf(&big, `<w:p><w:r><w:t>Paragraph %05d for the document benchmark.</w:t></w:r></w:p>`, i)
	}
	badRel := word(wp("Missing relationship target"), "")
	badRel.rels("word/_rels/document.xml.rels", rel{"rIdMissing", "image", "media/missing.png"})
	badXML := slides(false)
	badXML.files["ppt/slides/slide1.xml"] = `<p:sld` + pptNS + `><p:cSld></p:sld>`
	for _, sample := range []struct {
		name         string
		f            fixture
		contentTypes bool
	}{
		{"basic.docx", basicWord(), true}, {"ext.docx", extendedWord(), true},
		{"big.docx", word(big.String(), ""), true}, {"basic.pptx", slides(false), true}, {"ext.pptx", slides(true), true},
		{"nocontent.docx", word(wp("Missing content types"), ""), false},
		{"badrel.docx", badRel, true}, {"badxml.pptx", badXML, true},
	} {
		if err := sample.f.write(sample.name, sample.contentTypes); err != nil {
			panic(err)
		}
	}
}
