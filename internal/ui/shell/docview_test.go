package shell

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/pdf/engine"
)

func TestOutlineView(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.Paste("目录标题")
	v.editor.ApplyStyle("Heading1")
	d.Settle()
	click(t, d, a11y.RoleTab, "视图")
	click(t, d, a11y.RoleButton, "大纲")
	if v.mode != wordOutline {
		t.Fatal("outline view did not open")
	}
	click(t, d, a11y.RoleButton, "降低级别")
	if v.editor.CurrentParagraph().StyleID != "Heading2" {
		t.Fatal("heading level unchanged")
	}
}

func TestPageSetupRelayout(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.Paste(strings.Repeat("需要换行的文本", 250))
	d.Settle()
	old := v.editor.Layout.Pages[0].Size
	s.changeWordPage(v, func(sec *docx.Section) { sec.Landscape = true; sec.Margins[3] = 720 })
	got := v.editor.Layout.Pages[0]
	if old.W == got.Size.W || got.Size.W <= got.Size.H || got.Margins.Left != 36 {
		t.Fatalf("page setup = %+v / %+v", got.Size, got.Margins)
	}
}

func TestEditSaveKeepsExtensions(t *testing.T) {
	src := filepath.Join("..", "..", "core", "ooxml", "testdata", "ext.docx")
	dest := filepath.Join(t.TempDir(), "ext.docx")
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{dest})
	v := s.activeDocument()
	v.editor.Type("保真 ", v.blinkStart)
	s.wordChanged(v)
	if !s.saveWord(s.ws.Active(), v, false, false, false) {
		t.Fatal("word save failed")
	}
	key := "word/document.xml"
	original, updated := readWordZip(t, src), readWordZip(t, dest)
	for member, value := range original {
		if member != key && !bytes.Equal(value, updated[member]) {
			t.Fatalf("member %s changed", member)
		}
	}
	for _, markup := range []string{"mc:AlternateContent", "w14:", "保真"} {
		if !bytes.Contains(updated[key], []byte(markup)) {
			t.Fatalf("lost %s", markup)
		}
	}
}

func readWordZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	out := map[string][]byte{}
	for _, entry := range z.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[entry.Name], err = io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestPrintUsesLayout(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	_ = driverFor(s)
	v := s.activeDocument()
	v.editor.Paste("真实打印")
	s.changeWordPage(v, func(sec *docx.Section) { sec.PageWTwips, sec.PageHTwips = 7800, 10900 })
	pages := wordPrintFrames(v, []int{1}, false)
	data, err := buildWordPrintPDF(t.Context(), pages, false)
	if err != nil {
		t.Fatal(err)
	}
	dims, err := api.PageDims(t.Context(), bytes.NewReader(data), nil)
	if err != nil || len(dims) != 1 || dims[0].Width != 390 || dims[0].Height != 545 {
		t.Fatalf("PDF paper dimensions = %+v, error = %v", dims, err)
	}
	pdfPath := filepath.Join(t.TempDir(), "打印预览.pdf")
	if err := os.WriteFile(pdfPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	pdfEngine, err := sharedPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := pdfEngine.Open(t.Context(), pdfPath, "")
	if err != nil {
		t.Fatal(err)
	}
	defer pdf.Close()
	image, err := pdf.Render(t.Context(), 0, 1, engine.RenderOpt{MaxPixels: 1_000_000})
	if err != nil {
		t.Fatal(err)
	}
	ink := 0
	for y := 60; y < 115; y++ {
		for x := 65; x < 125; x++ {
			if image.RGBAAt(x, y).R < 160 {
				ink++
			}
		}
	}
	if ink < 25 {
		t.Fatal("print layout lost the document glyphs")
	}
}
