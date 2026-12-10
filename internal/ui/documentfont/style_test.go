package documentfont

import (
	"testing"

	"github.com/tangoui/tango/ui/text"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"

	"onepage-office/internal/core/fontfallback"
)

func TestMissingFontNotItalic(t *testing.T) {
	const obliqueOnly = "GoOffice Test Oblique Only"
	const upright = "GoOffice Test Upright"
	for _, test := range []struct {
		family string
		data   []byte
	}{{obliqueOnly, goitalic.TTF}, {upright, goregular.TTF}} {
		if err := text.RegisterFont(test.family, test.data); err != nil {
			t.Fatal(err)
		}
	}
	original := text.Style{FontFamily: obliqueOnly}
	probe := text.Shape("Office", original, text.Options{NoWrap: true})
	if got := probe.Glyphs[0].Src.(*text.Face); !got.Italic {
		t.Fatalf("fixture did not reproduce the upright request choosing an italic face: %+v", got.Family)
	}
	for _, family := range []string{"GoOffice Test Missing Font", obliqueOnly} {
		fixed, changed := Resolve(text.Style{FontFamily: family}, fontfallback.Western, false)
		if !changed {
			t.Fatalf("%q did not report substitution", family)
		}
		layout := text.Shape("Office", fixed, text.Options{NoWrap: true})
		for _, glyph := range layout.Glyphs {
			if glyph.Src.(*text.Face).Italic || glyph.Skew != 0 {
				t.Fatalf("upright text still slanted with %q", fixed.FontFamily)
			}
		}
	}
	style, changed := Resolve(text.Style{FontFamily: obliqueOnly, Italic: true}, fontfallback.Western, false)
	if changed || !style.Italic {
		t.Fatalf("explicit italic request lost: %+v, changed=%v", style, changed)
	}
}
