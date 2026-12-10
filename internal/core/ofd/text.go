package ofd

import (
	"context"
	"math"

	"onepage-office/internal/core/pdf/engine"
)

func (d *Document) Text(ctx context.Context, i int) (engine.PageText, error) {
	if i < 0 || i >= len(d.pages) {
		return engine.PageText{}, engine.ErrPage
	}
	page := &d.pages[i]
	var result engine.PageText
	fonts := newFonts(d)
	var last point
	seen := false
	for _, layer := range [][]object{page.earlier, page.content, page.later} {
		for _, obj := range layer {
			if err := ctx.Err(); err != nil {
				return engine.PageText{}, err
			}
			if obj.text == nil || !validTransform(obj.transform) {
				continue
			}
			obj.glyphs(fonts, false, func(g glyph) {
				x, y := obj.transform.point(g.x, g.y)
				if seen && (math.Abs(y-last.y) > .8*g.size || x < last.x-g.size) {
					result.Runes = append(result.Runes, '\n')
					result.Boxes = append(result.Boxes, engine.Rect{})
				}
				seen = true
				last = point{x, y}
				width := math.Abs(g.advance)
				if width < .01 {
					width = .3 * g.size
				}
				x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
				for _, p := range []point{{g.x, g.y - .8*g.size}, {g.x + width, g.y - .8*g.size}, {g.x, g.y + .2*g.size}, {g.x + width, g.y + .2*g.size}} {
					x, y := obj.transform.point(p.x, p.y)
					x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				}
				result.Runes = append(result.Runes, g.r)
				result.Boxes = append(result.Boxes, rectMM(x0-page.box.x, y0-page.box.y, x1-x0, y1-y0))
			})
		}
	}
	return result, ctx.Err()
}

func (d *Document) Search(ctx context.Context, q string, opt engine.SearchOpt) ([]engine.Hit, error) {
	return engine.SearchPages(ctx, len(d.pages), d.Text, q, opt)
}
