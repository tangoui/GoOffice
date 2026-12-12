package shell

import (
	"image/color"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/ui/icons"
)

type xlsSymbolKey struct {
	name        string
	bounds      geom.Rect
	ink, accent color.NRGBA
	big         bool
}

func (x *xlsDocument) paintSymbol(list *paint.List, key xlsSymbolKey) {
	ops, found := x.symbols[key]
	if !found {
		// A scroll or edit typically repaints the same chrome. Remember the
		// expanded stroke paths and keep the cache bounded across resizes.
		if x.symbols == nil {
			x.symbols = make(map[xlsSymbolKey][]paint.Op)
		} else if len(x.symbols) == 256 {
			clear(x.symbols)
		}
		var icon paint.List
		icons.Draw(&icon, key.name, key.bounds, key.ink, key.accent, color.NRGBA{}, key.big)
		ops = icon.Ops
		x.symbols[key] = ops
	}
	list.Ops = append(list.Ops, ops...)
}
