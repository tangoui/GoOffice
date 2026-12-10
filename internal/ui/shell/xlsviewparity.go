package shell

import (
	"fmt"
	"maps"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

func (x *xlsDocument) unhideXLSMenu() []widget.MenuItem {
	var items []widget.MenuItem
	for _, ws := range x.book.Sheets() {
		name := ws.Name()
		if !x.book.SheetVisible(name) {
			items = append(items, widget.MenuItem{Label: name, Run: func() {
				xlsToast(x.mutate(sheet.SetSheetVisible{Name: name, Visible: true}))
			}})
		}
	}
	return items
}

func (x *xlsDocument) xlsChineseMenu() []widget.MenuItem {
	var items []widget.MenuItem
	for _, direction := range [][2]string{{"s2t", "m6d.traditional"}, {"t2s", "m6d.simplified"}} {
		items = append(items, widget.MenuItem{Label: i18n.T(direction[1]), Run: func() {
			ws, v := x.current()
			if err := x.mutate(sheet.ConvertChinese{Sheet: ws.Name(), Ranges: v.Ranges(), Mode: direction[0]}); err != nil {
				xlsToast(err)
				return
			}
			x.recalc(nil)
		}})
	}
	return items
}

func (v *xlsSheetView) cacheBreakPages(ws *sheet.Sheet) {
	v.breakPages = v.breakPages[:0]
	if v.breakPages == nil {
		v.breakPages = make([]sheet.Range, 0)
	}
	settings := ws.PrintSettings()
	regions := settings.Areas
	if len(regions) == 0 {
		rows, cols := ws.Bounds()
		regions = []sheet.Range{xlsRange(0, 0, max(0, rows-1), max(0, cols-1))}
	}
	for _, region := range regions {
		for _, page := range paginateXLSRegion(ws, region, xlsFidelityPageSetup(settings)) {
			first, last := page.rows[0].index, page.rows[len(page.rows)-1].index
			left, right := page.columns[0].index, page.columns[len(page.columns)-1].index
			v.breakPages = append(v.breakPages, xlsRange(first, left, last, right))
		}
	}
}

func paintXLSViewOptions(c *ui.Context, l *paint.List, p theme.Palette, ws *sheet.Sheet, v *xlsSheetView) {
	g := v.grid
	if v.reading {
		active := v.Active()
		tint := xlsColor(v.readingTint, p.XLS)
		tint.A = 36
		for _, row := range g.Rows() {
			if row.Index == active.Row {
				l.Fill(geom.R(g.HeaderWidth, row.Start, g.Viewport.W-g.HeaderWidth, row.End-row.Start), geom.Rad(0), tint)
				break
			}
		}
		for _, col := range g.Cols() {
			if col.Index == active.Col {
				l.Fill(geom.R(col.Start, g.HeaderHeight, col.End-col.Start, g.Viewport.H-g.HeaderHeight), geom.Rad(0), tint)
				break
			}
		}
	}
	if v.pageBreakPreview {
		if v.breakPages == nil {
			v.cacheBreakPages(ws)
		}
		for _, region := range v.breakPages {
			if r := g.RangeRect(region); !r.Empty() {
				l.Stroke(r.Inset(geom.All(1)), geom.Rad(0), 2, p.Accent)
			}
		}
	}
}

func paintXLSNoteCards(c *ui.Context, l *paint.List, bounds geom.Rect, p theme.Palette, v *xlsSheetView, notes map[sheet.Ref]string) {
	g := v.grid
	list := slices.SortedFunc(maps.Keys(notes), func(a, b sheet.Ref) int {
		if a.Row == b.Row {
			return a.Col - b.Col
		}
		return a.Row - b.Row
	})
	l.Clip(bounds, geom.Rad(0))
	for _, ref := range list {
		cell := g.RectOf(ref.Row, ref.Col)
		if cell.Empty() {
			continue
		}
		card := geom.R(min(cell.Right()-4, g.Viewport.W-174), cell.Y+4, 170, 58).Offset(bounds.X, bounds.Y)
		l.Fill(card, geom.Rad(3), xlsColor("FFF4C9", p.Panel))
		l.Stroke(card, geom.Rad(3), 1, xlsColor("A18B46", p.Line))
		ink := xlsColor("372C15", p.Ink)
		note := fmt.Sprintf("%s  %s", sheet.FormatRef(ref), notes[ref])
		xlsGridText(c, l, note, card.Inset(geom.All(6)), "left", "top", c.TextStyle(11, text.Regular), ink, true, false, false)
	}
	l.Pop()
}
