package shell

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"gooffice/internal/ui/layout"

	"github.com/tangoui/tango/ui/text"
)

const docEastAsiaFonts = "Songti SC, STSong, SimSun, Noto Serif CJK SC, Noto Serif SC"
const docWesternFonts = "Times New Roman, Liberation Serif, Noto Serif"

type docShaper struct{}

func docTextStyle(font layout.FontSpec, sizePt float64, eastAsia bool) text.Style {
	family := font.Family
	fallback := docWesternFonts
	if eastAsia {
		if font.EastAsia != "" {
			family = font.EastAsia
		}
		fallback = docEastAsiaFonts
	}
	if family == "" {
		family = fallback
	} else {
		family = strings.Join([]string{family, fallback}, ", ")
	}
	style := text.Style{Size: float32(sizePt), FontFamily: family, Italic: font.Italic}
	if font.Bold {
		style.Weight = text.Bold
	}
	return style
}

func docEastAsian(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo) ||
		r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef
}

func (docShaper) Shape(runes []rune, font layout.FontSpec, sizePt float64) []layout.Glyph {
	glyphs := make([]layout.Glyph, 0, len(runes))
	for first := 0; first < len(runes); {
		east := docEastAsian(runes[first])
		end := first + 1
		for end < len(runes) && (docEastAsian(runes[end]) == east || unicode.IsMark(runes[end])) {
			end++
		}
		chunk := runes[first:end]
		shaped := text.Shape(string(chunk), docTextStyle(font, sizePt, east), text.Options{NoWrap: true})
		clusters := make([]int, 1, len(chunk)+1)
		for _, at := range shaped.GlyphCluster {
			if at > 0 && int(at) < len(chunk) {
				clusters = append(clusters, int(at))
			}
		}
		sort.Ints(clusters)
		clusters = append(clusters, len(chunk))
		for i, at := range clusters[:len(clusters)-1] {
			next := clusters[i+1]
			if next == at {
				continue
			}
			startX, _, _ := shaped.Caret(at)
			endX, _, _ := shaped.Caret(next)
			glyphs = append(glyphs, layout.Glyph{
				Rune: chunk[at], Cluster: first + at, Advance: math.Abs(float64(endX - startX)),
			})
		}
		first = end
	}
	return glyphs
}

func (docShaper) Metrics(font layout.FontSpec, sizePt float64) (ascent, descent float64) {
	shaped := text.Shape("Hg", docTextStyle(font, sizePt, false), text.Options{NoWrap: true})
	if len(shaped.Glyphs) > 0 {
		if face, ok := shaped.Glyphs[0].Src.(interface {
			Metrics(float32) (float32, float32)
		}); ok {
			a, d := face.Metrics(float32(sizePt))
			return float64(a), float64(d)
		}
	}
	return sizePt * .8, sizePt * .2
}
