// Package documentfont applies document font policy to Tango shaping.
package documentfont

import (
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/fontfallback"
)

type fontKey struct {
	family string
	script fontfallback.Script
	serif  bool
	italic bool
}

type choice struct {
	families string
	replaced bool
}

var resolved sync.Map

// Resolve keeps measurement and painting on the same fallback chain. Tango
// accepts an italic-only face for an upright request. Check the actual face
// returned for each family before placing it in an upright chain.
func Resolve(style text.Style, script fontfallback.Script, defaultSerif bool) (text.Style, bool) {
	key := fontKey{style.FontFamily, script, defaultSerif, style.Italic}
	value, ok := resolved.Load(key)
	if !ok {
		value, _ = resolved.LoadOrStore(key, choose(key))
	}
	selected := value.(choice)
	style.FontFamily = selected.families
	if style.Lang == "" {
		style.Lang = script.Language()
	}
	return style, selected.replaced
}

func choose(key fontKey) choice {
	var candidates []string
	named := false
	for family := range strings.SplitSeq(key.family, ",") {
		family = fontfallback.Canonical(family)
		switch strings.ToLower(family) {
		case "":
		case "serif":
			key.serif = true
		case "sans-serif", "system-ui":
			key.serif = false
		case "monospace":
			candidates = append(candidates, "monospace")
		default:
			named = true
			for _, equivalent := range append([]string{family}, fontfallback.Equivalents(runtime.GOOS, family)...) {
				if usable(equivalent, key.script, key.italic) {
					candidates = append(candidates, equivalent)
					break
				}
			}
		}
	}
	replaced := named && len(candidates) == 0
	candidates = append(candidates, fontfallback.Preferred(runtime.GOOS, key.family, key.script, key.serif)...)
	return choice{families: strings.Join(slices.Compact(candidates), ", "), replaced: replaced}
}

func usable(family string, script fontfallback.Script, italic bool) bool {
	probe := [...]string{"A", "字", "國", "あ", "한"}[script]
	style := text.Style{Size: 12, FontFamily: family, Italic: italic, Lang: script.Language()}
	for _, sample := range []string{probe, "A"} {
		glyphs := text.Shape(sample, style, text.Options{NoWrap: true}).Glyphs
		if len(glyphs) == 0 {
			continue
		}
		face, ok := glyphs[0].Src.(*text.Face)
		if ok && strings.EqualFold(fontfallback.Canonical(face.Family), family) && (italic || !face.Italic) {
			return true
		}
	}
	return false
}
