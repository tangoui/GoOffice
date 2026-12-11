package shell

import (
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

func xlsOutlineSelection(ws *sheet.Sheet, selection sheet.Range, expand bool) (rows, available bool) {
	top, left, bottom, right := selection.Limits()
	matches := func(groups []sheet.OutlineGroup, first, last int) bool {
		for _, group := range groups {
			if group.Collapsed == expand && (group.First <= last && group.Last >= first ||
				group.Summary >= first && group.Summary <= last) {
				return true
			}
		}
		return false
	}
	if matches(ws.OutlineGroups(true), top, bottom) {
		return true, true
	}
	return false, matches(ws.OutlineGroups(false), left, right)
}

func (x *xlsDocument) changeOutline(mode string, row bool) error {
	ws, v := x.current()
	top, left, bottom, right := v.Primary().Limits()
	first, last := left, right
	if row {
		first, last = top, bottom
	}
	return x.mutate(sheet.ModifyOutline{Sheet: ws.Name(), Rows: row, Mode: mode, First: first, Last: last})
}

func (s *Shell) xlsOutlineMenu(x *xlsDocument, group bool) []widget.MenuItem {
	mode := "ungroup"
	if group {
		mode = "group"
	}
	items := []widget.MenuItem{
		{Label: i18n.T("sheet.parity.rows"), Run: func() { xlsToast(x.changeOutline(mode, true)) }},
		{Label: i18n.T("sheet.parity.columns"), Run: func() { xlsToast(x.changeOutline(mode, false)) }},
	}
	if !group {
		items = append(items, widget.MenuItem{Label: i18n.T("sheet.parity.clearOutline"), Run: func() {
			ws, _ := x.current()
			xlsToast(x.mutate(sheet.ModifyOutline{Sheet: ws.Name(), Mode: "clear", Rows: true},
				sheet.ModifyOutline{Sheet: ws.Name(), Mode: "clear"}))
		}})
	}
	return items
}

const xlsOutlineTrack = 16

type xlsOutlineButton struct {
	bounds geom.Rect
	label  string
	text   string
	op     sheet.ModifyOutline
}

func xlsOutlineDepth(groups []sheet.OutlineGroup) int {
	depth := 0
	for _, group := range groups {
		depth = max(depth, group.Level)
	}
	return depth
}

func xlsOutlineButtons(ws *sheet.Sheet, g sheetview.Grid) []xlsOutlineButton {
	var buttons []xlsOutlineButton
	for _, row := range []bool{true, false} {
		groups := ws.OutlineGroups(row)
		depth := xlsOutlineDepth(groups)
		if depth == 0 {
			continue
		}
		tracks := g.Cols()
		axis := i18n.T("sheet.parity.columns")
		if row {
			tracks, axis = g.Rows(), i18n.T("sheet.parity.rows")
		}
		for level := 1; level <= depth+1; level++ {
			number := strconv.Itoa(level)
			r := geom.R(max(0, g.HeaderWidth-xlsOutlineTrack), float32(level-1)*xlsOutlineTrack, xlsOutlineTrack, xlsOutlineTrack)
			if row {
				r.X, r.Y = float32(level-1)*xlsOutlineTrack, max(0, g.HeaderHeight-xlsOutlineTrack)
			}
			buttons = append(buttons, xlsOutlineButton{r, axis + " " + number, number,
				sheet.ModifyOutline{Sheet: ws.Name(), Rows: row, Mode: "level", Level: level}})
		}
		for _, group := range groups {
			for _, track := range tracks {
				if track.Index != group.Summary {
					continue
				}
				slot := float32(group.Level-1) * xlsOutlineTrack
				center := (track.Start + track.End - xlsOutlineTrack) / 2
				r := geom.R(center, slot, xlsOutlineTrack, xlsOutlineTrack)
				if row {
					r.X, r.Y = slot, center
				}
				mode, symbol := "collapse", "−"
				if group.Collapsed {
					mode, symbol = "expand", "+"
				}
				ref := sheet.Ref{Col: group.Summary}
				if row {
					ref = sheet.Ref{Row: group.Summary}
				}
				buttons = append(buttons, xlsOutlineButton{r, i18n.T("sheet.parity."+mode) + " " + sheet.FormatRef(ref), symbol,
					sheet.ModifyOutline{Sheet: ws.Name(), Rows: row, Mode: mode, First: group.Summary, Last: group.Summary, Level: group.Level}})
				break
			}
		}
	}
	return buttons
}

func paintXLSOutline(c *ui.Context, l *paint.List, p theme.Palette, ws *sheet.Sheet, g sheetview.Grid) {
	for _, button := range xlsOutlineButtons(ws, g) {
		r := button.bounds.Inset(geom.All(1))
		l.Fill(r, geom.Rad(2), p.Panel)
		l.Stroke(r, geom.Rad(2), 1, p.Line)
		xlsGridText(c, l, button.text, r, "center", "center", c.TextStyle(11, text.Regular), p.Ink2, false, false, false)
	}
}

func xlsOutlineSemantics(c *ui.Context, ws *sheet.Sheet, g sheetview.Grid) {
	for i, button := range xlsOutlineButtons(ws, g) {
		ui.Key(c, i, func() {
			r := button.bounds
			ui.Div(c, layout.Abs(r.X, r.Y, layout.Unset, layout.Unset), layout.Size(r.W, r.H)).
				Semantics(a11y.RoleButton, button.label)
		})
	}
}
