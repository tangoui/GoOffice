package layout

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/opc"
)

func layoutWordFixture(t *testing.T, body, styleDefaults string) Page {
	t.Helper()
	data, err := os.ReadFile("../../core/ooxml/testdata/basic.docx")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := opc.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	pkg.Part("word/document.xml").SetData([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
		<w:body>` + body + `<w:sectPr><w:pgSz w:w="4000" w:h="4000"/>
		<w:pgMar w:left="100" w:right="100" w:top="100" w:bottom="100"/></w:sectPr></w:body></w:document>`))
	if styleDefaults != "" {
		pkg.Part("word/styles.xml").SetData([]byte(`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
			<w:docDefaults><w:pPrDefault><w:pPr>` + styleDefaults + `</w:pPr></w:pPrDefault></w:docDefaults></w:styles>`))
	}
	var output bytes.Buffer
	if err := pkg.Save(&output); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "layout.docx")
	if err := os.WriteFile(path, output.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return LayoutDoc(doc, fakeShaper{}, Options{}).Pages[0]
}

func TestWordTableAlignsWithGridWidth(t *testing.T) {
	page := layoutWordFixture(t, `<w:tbl>
		<w:tblPr><w:tblW w:type="auto" w:w="0"/><w:jc w:val="center"/></w:tblPr>
		<w:tblGrid><w:gridCol w:w="1200"/></w:tblGrid>
		<w:tr><w:tc><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr>
	</w:tbl>`, "")
	table := page.Body[0].(TableBox)
	if table.Frame.X != 70 || table.Frame.W != 60 {
		t.Fatalf("table occupies %+v, want 60 points centered in a 200 point page", table.Frame)
	}
}

func TestWordExplicitZeroOverridesDefaultParagraphSpacing(t *testing.T) {
	page := layoutWordFixture(t, `<w:p><w:pPr><w:spacing w:before="0" w:after="0"/></w:pPr>
		<w:r><w:t>First</w:t></w:r></w:p><w:p><w:r><w:t>Second</w:t></w:r></w:p>`,
		`<w:spacing w:before="200" w:after="240"/>`)
	first := page.Body[0].(ParaBox)
	if first.Lines[0].Y != 0 || first.Height != first.Lines[0].Height {
		t.Fatalf("direct zero spacing kept the defaults: %+v", first)
	}
}
