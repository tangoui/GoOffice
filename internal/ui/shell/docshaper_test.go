package shell

import (
	"math"
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
)

func TestDocumentShaperMeasuresClusters(t *testing.T) {
	word := []rune("Wi 汉字 e\u0301 ")
	glyphs := docShaper{}.Shape(word, layout.FontSpec{Family: "A family that does not exist", EastAsia: "Songti SC"}, 12)
	var total float64
	for _, glyph := range glyphs {
		if glyph.Cluster < 0 || glyph.Cluster >= len(word) || glyph.Advance < 0 || math.IsNaN(glyph.Advance) {
			t.Fatalf("invalid cluster %+v", glyph)
		}
		total += glyph.Advance
	}
	if len(glyphs) == 0 || total <= 0 || glyphs[len(glyphs)-1].Cluster != len(word)-1 {
		t.Fatalf("missing visible advance or trailing space: %+v", glyphs)
	}
}

func TestMissingFontAppearsInDocumentStatus(t *testing.T) {
	d := docx.New()
	d.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{
		&docx.Run{Text: "Regular office text", Props: docx.RunProps{FontASCII: "Unavailable GoOffice Test Family"}},
	}})
	view := &wordDocument{}
	view.editor = docview.New(d, docShaper{replaced: &view.fontsReplaced}, layout.Options{})
	if got := documentFontStatus(&workspace.Doc{Kind: kind.DOC, Payload: view}); got != "已替换缺失字体" {
		t.Fatalf("font status = %q", got)
	}
	if got := documentFontStatus(&workspace.Doc{Kind: kind.DOC, Payload: newWordDocument()}); got != "" {
		t.Fatalf("unaffected document status = %q", got)
	}
}
