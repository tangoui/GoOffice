package slidepaint

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPlaceholderUsesMasterTitleLevelStyle(t *testing.T) {
	data, err := os.ReadFile("../../core/ooxml/testdata/basic.pptx")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := opc.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	part := pkg.Part("ppt/slideMasters/slideMaster1.xml")
	part.SetData(bytes.Replace(part.Data(), []byte("</p:sldMaster>"), []byte(`
		<p:txStyles><p:titleStyle><a:lvl1pPr algn="ctr"><a:defRPr sz="4400">
		<a:solidFill><a:srgbClr val="123456"/></a:solidFill>
		</a:defRPr></a:lvl1pPr></p:titleStyle></p:txStyles></p:sldMaster>`), 1))
	var out bytes.Buffer
	if err := pkg.Save(&out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "master-title.pptx")
	if err := os.WriteFile(path, out.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	slide := p.Slides[0]
	shape := InheritPlaceholder(slide, slide.Shapes[0].(*pptx.SpShape))
	para := shape.Text.Paras[0]
	if para.Align != "ctr" || para.Runs[0].SizeHundredthPt != 4400 || para.Runs[0].Color.Value != "123456" {
		t.Fatalf("title did not inherit master level style: %+v", para)
	}
}
