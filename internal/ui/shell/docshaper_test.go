package shell

import (
	"math"
	"testing"

	"gooffice/internal/ui/layout"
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
