package shell

import (
	"math"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"

	"onepage-office/internal/core/fontfallback"
	"onepage-office/internal/ui/documentfont"
	"onepage-office/internal/ui/layout"

	"github.com/tangoui/tango/ui/text"
)

const docEastAsiaFonts = "Songti SC, STSong, SimSun, Noto Serif CJK SC, Noto Serif SC"

type docShaper struct{ replaced *atomic.Bool }

// Keep short Word runs separate from the interface text cache. The line
// cache expires with the font registry or default language.
var wordRunLayouts = text.NewLineCache(2560)

func docTextStyle(font layout.FontSpec, sizePt float64, script fontfallback.Script) (text.Style, bool) {
	family := font.Family
	if script != fontfallback.Western && font.EastAsia != "" {
		family = font.EastAsia
	}
	style := text.Style{Size: float32(sizePt), FontFamily: family, Italic: font.Italic}
	if font.Bold {
		style.Weight = text.Bold
	}
	return documentfont.Resolve(style, script, true)
}

func docScript(chunk []rune, font layout.FontSpec) fontfallback.Script {
	family := font.EastAsia
	if family == "" {
		family = font.Family
	}
	return fontfallback.ScriptFor(chunk, family)
}

func docRunEnd(runes []rune, start int) int {
	east := fontfallback.EastAsian(runes[start])
	end := start + 1
	for end < len(runes) && runes[end] != '	' && (fontfallback.EastAsian(runes[end]) == east || unicode.IsMark(runes[end])) {
		end++
	}
	return end
}

func (d docShaper) Shape(runes []rune, font layout.FontSpec, sizePt float64) []layout.Glyph {
	return d.shape(runes, font, sizePt, false)
}

func (d docShaper) ShapeInk(runes []rune, font layout.FontSpec, sizePt float64) []layout.Glyph {
	return d.shape(runes, font, sizePt, true)
}

func (d docShaper) shape(runes []rune, font layout.FontSpec, sizePt float64, measureInk bool) []layout.Glyph {
	glyphs := make([]layout.Glyph, 0, len(runes))
	for first := 0; first < len(runes); {
		end := docRunEnd(runes, first)
		chunk := runes[first:end]
		style, replaced := docTextStyle(font, sizePt, docScript(chunk, font))
		if replaced && d.replaced != nil {
			d.replaced.Store(true)
		}
		value := string(chunk)
		var shaped *text.Layout
		if len(value) <= 160 && !strings.ContainsAny(value, "\t\r\n\v\f\u0085\u2028\u2029") {
			shaped = wordRunLayouts.Shape(value, []text.Run{{End: len(chunk), Style: style}}, text.LineOptions{Ligatures: true})
		} else {
			shaped = text.Shape(value, style, text.Options{NoWrap: true})
		}
		var ink [][2]float64
		if measureInk && len(shaped.Lines) != 0 {
			ink = make([][2]float64, len(chunk))
			for i, glyph := range shaped.Glyphs {
				at := int(shaped.GlyphCluster[i])
				if at < 0 || at >= len(ink) || glyph.Src == nil {
					continue
				}
				offset := glyph.Y - shaped.Lines[0].Baseline
				if outline := glyph.Src.GlyphPath(glyph.ID, glyph.Size); outline != nil {
					r := outline.Bounds()
					ink[at][0] = max(ink[at][0], -float64(r.Y+offset))
					ink[at][1] = max(ink[at][1], float64(r.Bottom()+offset))
				} else if !unicode.IsSpace(chunk[at]) {
					if face, ok := glyph.Src.(*text.Face); ok {
						a, b := face.Metrics(glyph.Size)
						ink[at][0] = max(ink[at][0], float64(a-offset))
						ink[at][1] = max(ink[at][1], float64(b+offset))
					}
				}
			}
		}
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
			glyph := layout.Glyph{
				Rune: chunk[at], Cluster: first + at, Advance: math.Abs(float64(endX - startX)),
			}
			if len(ink) != 0 {
				glyph.InkAscent, glyph.InkDescent = ink[at][0], ink[at][1]
			}
			glyphs = append(glyphs, glyph)
		}
		first = end
	}
	return glyphs
}

func (docShaper) Metrics(font layout.FontSpec, sizePt float64) (ascent, descent float64) {
	style, _ := docTextStyle(font, sizePt, fontfallback.Western)
	shaped := text.Shape("Hg", style, text.Options{NoWrap: true})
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
