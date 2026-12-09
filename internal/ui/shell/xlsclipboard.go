package shell

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	xhtml "golang.org/x/net/html"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/sheetview"
	"gooffice/internal/ui/widget"
)

type xlsClipboard struct {
	data      sheet.Clip
	region    sheet.Range
	sheetName string
	tsv, html string
	cut       bool
}

func (c *xlsClipboard) marquee(name string) (sheet.Range, bool) {
	if c != nil && c.sheetName == name {
		return c.region, true
	}
	return sheet.Range{}, false
}

func xlsMatrix(ws *sheet.Sheet, rng sheet.Range) [][]sheet.Cell {
	top, left, bottom, right := rng.Limits()
	data := make([][]sheet.Cell, bottom-top+1)
	for r := range data {
		data[r] = make([]sheet.Cell, right-left+1)
	}
	ws.IterStyled(rng, func(r, c int, cell sheet.Cell) bool {
		data[r-top][c-left] = cell
		return true
	})
	return data
}

func (x *xlsDocument) buildClip(cut bool) (*xlsClipboard, error) {
	ws, view := x.current()
	top, left, bottom, right := view.Primary().Limits()
	if int64(right-left+1)*int64(bottom-top+1) > 2_000_000 {
		rows, cols := ws.Bounds()
		bottom, right = max(top, min(bottom, rows-1)), max(left, min(right, cols-1))
		if int64(right-left+1)*int64(bottom-top+1) > 2_000_000 {
			return nil, fmt.Errorf("复制范围过大")
		}
	}
	rng := xlsRange(top, left, bottom, right)
	original := sheet.Ref{Sheet: ws.Name(), Row: top, Col: left}
	data := sheet.Clip{Cells: xlsMatrix(ws, rng), Origin: &original}
	return &xlsClipboard{
		data: data, region: rng, sheetName: ws.Name(), cut: cut,
		tsv: sheet.ClipToTSV(data), html: clipHTML(data),
	}, nil
}

func clipHTML(clip sheet.Clip) string {
	var b strings.Builder
	b.WriteString("<html><body><table>")
	for _, row := range clip.Cells {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>")
			b.WriteString(strings.ReplaceAll(html.EscapeString(xlsDisplay(cell.Value, "@")), "\n", "<br>"))
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table></body></html>")
	return b.String()
}

func externalXLSClip(tsv, markup string) (sheet.Clip, error) {
	if markup != "" {
		if result := parseHTMLTable(markup); len(result.Cells) != 0 {
			return result, nil
		}
	}
	return sheet.ClipFromTSV(tsv)
}

func parseHTMLTable(markup string) sheet.Clip {
	doc, err := xhtml.Parse(strings.NewReader(markup))
	if err != nil {
		return sheet.Clip{}
	}
	var out sheet.Clip
	var visit func(*xhtml.Node, bool)
	visit = func(node *xhtml.Node, inTable bool) {
		if node.Type == xhtml.ElementNode && node.Data == "table" {
			if inTable {
				return
			}
			inTable = true
		}
		if inTable && node.Type == xhtml.ElementNode && node.Data == "tr" && len(out.Cells) < sheet.MaxRows {
			var row []sheet.Cell
			for cell := node.FirstChild; cell != nil && len(row) < sheet.MaxCols; cell = cell.NextSibling {
				if cell.Type != xhtml.ElementNode || cell.Data != "td" && cell.Data != "th" {
					continue
				}
				var text strings.Builder
				htmlCellText(&text, cell, false)
				value := sheet.Cell{}
				if text.Len() > 0 {
					value.Value = sheet.Value{Kind: sheet.String, Str: text.String()}
				}
				row = append(row, value)
				for _, a := range cell.Attr {
					if a.Key == "colspan" {
						n, _ := strconv.Atoi(a.Val)
						row = append(row, make([]sheet.Cell, min(max(0, n-1), sheet.MaxCols-len(row)))...)
					}
				}
			}
			out.Cells = append(out.Cells, row)
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child, inTable)
			if !inTable && len(out.Cells) > 0 {
				break
			}
		}
	}
	visit(doc, false)
	return out
}

func htmlCellText(b *strings.Builder, n *xhtml.Node, nested bool) {
	if n.Type == xhtml.TextNode {
		b.WriteString(n.Data)
		return
	}
	if n.Type == xhtml.ElementNode {
		switch n.Data {
		case "br":
			b.WriteByte('\n')
			return
		case "table", "script", "style":
			return
		case "p", "div":
			if nested && b.Len() > 0 {
				b.WriteByte('\n')
			}
		}
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		htmlCellText(b, child, true)
	}
}

func clipToBounds(clip sheet.Clip, at sheet.Ref, transpose bool) (sheet.Clip, bool) {
	rows, cols := sheet.MaxRows-at.Row, sheet.MaxCols-at.Col
	if transpose {
		rows, cols = cols, rows
	}
	trimmed := len(clip.Cells) > rows
	data := make([][]sheet.Cell, min(rows, len(clip.Cells)))
	for r := range data {
		trimmed = trimmed || len(clip.Cells[r]) > cols
		data[r] = clip.Cells[r][:min(cols, len(clip.Cells[r]))]
	}
	return sheet.Clip{Cells: data, Origin: clip.Origin}, trimmed
}

func (x *xlsDocument) pasteCells(clip *xlsClipboard, mode sheet.PasteMode) error {
	if clip == nil || len(clip.data.Cells) == 0 {
		return fmt.Errorf("剪贴板没有可粘贴的数据")
	}
	ws, view := x.current()
	at := view.Primary().Start
	transpose := mode&sheet.PasteTranspose != 0
	data, truncated := clipToBounds(clip.data, at, transpose)
	var ops []sheet.Op
	if clip.cut && !truncated {
		ops = append(ops, sheet.ClearValues{Sheet: clip.sheetName, Ranges: []sheet.Range{clip.region}})
		data.Origin = nil
	}
	ops = append(ops, sheet.PasteSpecial{Sheet: ws.Name(), At: at, Src: data, Mode: mode})
	if err := x.mutate(ops...); err != nil {
		return err
	}
	rows, cols := len(data.Cells), 0
	for _, row := range data.Cells {
		cols = max(cols, len(row))
	}
	if transpose {
		rows, cols = cols, rows
	}
	view.Select(ws, at.Row, at.Col, sheetview.Cell, false, false)
	view.Select(ws, at.Row+max(0, rows-1), at.Col+max(0, cols-1), sheetview.Cell, true, false)
	if clip.cut && !truncated {
		x.clip = nil
	}
	x.recalc(nil)
	if truncated {
		widget.Toast("粘贴区域超出了表格范围，已截断")
	} else {
		widget.Toast("已粘贴")
	}
	return nil
}

func (x *xlsDocument) deleteValues() error {
	ws, view := x.current()
	if err := x.mutate(sheet.ClearValues{Sheet: ws.Name(), Ranges: view.Ranges()}); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

func (x *xlsDocument) travel(redo bool) {
	if x.calculating {
		widget.Toast("正在重新计算，请稍后重试")
		return
	}
	var changed bool
	if redo {
		changed = x.book.Redo()
	} else {
		changed = x.book.Undo()
	}
	if changed {
		x.clip = nil
		x.doc.Dirty = x.book.Dirty()
		x.recalc(nil)
	}
}

type xlsPasteDialog struct {
	open, skip, transpose bool
	content, arithmetic   string
	clip                  *xlsClipboard
}

func (s *Shell) copyXLS(c *ui.Context, x *xlsDocument, cut bool) {
	clip, err := x.buildClip(cut)
	if err != nil {
		xlsToast(err)
		return
	}
	if !writeXLSClipboard(clip.tsv, clip.html) {
		c.Window().WriteClipboard(clip.tsv)
	}
	x.clip = clip
	if !cut {
		widget.Toast("已复制 " + x.views[clip.sheetName].Address())
	}
	c.Invalidate()
}

func (s *Shell) pasteXLS(c *ui.Context, x *xlsDocument, special bool) {
	tsv, markup, ok := readXLSClipboard()
	if !ok {
		tsv = c.Window().ReadClipboard()
	}
	clip := x.clip
	if clip == nil || strings.TrimRight(clip.tsv, "\r\n") != strings.TrimRight(tsv, "\r\n") {
		data, err := externalXLSClip(tsv, markup)
		if err != nil {
			xlsToast(err)
			return
		}
		clip = &xlsClipboard{data: data}
	}
	if len(clip.data.Cells) == 0 {
		widget.Toast("剪贴板没有可粘贴的数据")
		return
	}
	if special {
		x.pasteDialog = xlsPasteDialog{open: true, content: "全部", arithmetic: "无", clip: clip}
	} else {
		xlsToast(x.pasteCells(clip, 0))
	}
	c.Invalidate()
}

func (s *Shell) drawXLSPaste(c *ui.Context, x *xlsDocument) {
	d := &x.pasteDialog
	if !d.open {
		return
	}
	p := s.palette()
	paste := func() bool {
		mode := map[string]sheet.PasteMode{"公式": sheet.PasteFormulas, "数值": sheet.PasteValues, "格式": sheet.PasteFormats}[d.content]
		mode |= map[string]sheet.PasteMode{"加": sheet.PasteAdd, "减": sheet.PasteSubtract, "乘": sheet.PasteMultiply, "除": sheet.PasteDivide}[d.arithmetic]
		if d.skip {
			mode |= sheet.PasteSkipEmpty
		}
		if d.transpose {
			mode |= sheet.PasteTranspose
		}
		err := x.pasteCells(d.clip, mode)
		xlsToast(err)
		return err == nil
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: "选择性粘贴", Width: 440, Centered: true, NoFooter: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.xlsDialogSection(c, "粘贴")
				ui.Column(c, func() { s.xlsRadioGrid(c, &d.content, "全部", "公式", "数值", "格式") })
				s.xlsDialogSection(c, "运算")
				ui.Column(c, func() { s.xlsRadioGrid(c, &d.arithmetic, "无", "加", "减", "乘", "除") })
				s.xlsDialogSection(c, "")
				ui.Row(c, func() {
					ui.Row(c, func() { ui.Checkbox(c, "跳过空单元", &d.skip) }, layout.Grow(1), layout.Basis(0))
					ui.Row(c, func() { ui.Checkbox(c, "转置", &d.transpose) }, layout.Grow(1), layout.Basis(0))
				}, layout.Gap(16))
			}, layout.PadVH(13, 16), layout.Gap(4))
			ui.Div(c, layout.H(1)).Bg(p.Line)
			ui.Row(c, func() {
				if s.xlsDialogButton(c, "粘贴链接", false, d.clip.data.Origin == nil) {
					err := x.pasteLinks(d.clip)
					xlsToast(err)
					d.open = err != nil
				}
				ui.Div(c, layout.Grow(1))
				if s.xlsDialogButton(c, "取消", false, false) {
					d.open = false
				}
				if s.xlsDialogButton(c, "确定", true, false) && paste() {
					d.open = false
				}
			}, layout.PadVH(12, 16), layout.Gap(8)).Bg(p.Panel2)
		},
	}, &d.open)
}

func (x *xlsDocument) pasteLinks(clip *xlsClipboard) error {
	origin := clip.data.Origin
	link := &xlsClipboard{data: sheet.Clip{Cells: make([][]sheet.Cell, len(clip.data.Cells))}}
	prefix := "'" + strings.ReplaceAll(origin.Sheet, "'", "''") + "'!"
	for r, row := range clip.data.Cells {
		link.data.Cells[r] = make([]sheet.Cell, len(row))
		for c := range row {
			ref := sheet.Ref{Row: origin.Row + r, Col: origin.Col + c, AbsRow: true, AbsCol: true}
			link.data.Cells[r][c].Formula = prefix + sheet.FormatRef(ref)
		}
	}
	return x.pasteCells(link, sheet.PasteFormulas)
}

func (s *Shell) xlsDialogSection(c *ui.Context, title string) {
	p := s.palette()
	ui.Row(c, func() {
		if title != "" {
			label(c, title, 12, p.Ink3)
		}
		ui.Div(c, layout.H(1), layout.Grow(1)).Bg(p.Line)
	}, layout.H(20), layout.Gap(8), layout.Middle())
}

func (s *Shell) xlsRadioGrid(c *ui.Context, value *string, labels ...string) {
	p := s.palette()
	for i := 0; i < len(labels); i += 2 {
		ui.Row(c, func() {
			for j := i; j < i+2; j++ {
				if j >= len(labels) {
					ui.Div(c, layout.Grow(1), layout.Basis(0))
					continue
				}
				t := labels[j]
				checked := t == *value
				row := ui.Row(c, func() {
					ui.Div(c, layout.Size(15, 15)).Paint(func(l *paint.List, r geom.Rect) {
						ink := p.Ink3
						if checked {
							ink = p.XLS
							l.Fill(r.Inset(geom.All(2.5)), geom.Rad(6), ink)
						}
						l.Stroke(r.Inset(geom.All(.5)), geom.Rad(8), 1, ink)
					})
					label(c, t, 13, p.Ink)
				}, layout.H(28), layout.Grow(1), layout.Basis(0), layout.Gap(7), layout.Middle()).Semantics(a11y.RoleRadio, t)
				if checked {
					row.A11yState(a11y.Checked)
				}
				if row.Focusable(input.CursorPointer).Clicked {
					*value = t
					c.Invalidate()
				}
			}
		}, layout.Gap(16))
	}
}

func (s *Shell) xlsDialogButton(c *ui.Context, title string, primary, disabled bool) bool {
	p := s.palette()
	bg, ink, border := p.Panel, p.Ink, p.Line
	if primary {
		bg, ink, border = p.XLS, p.OnAccent, p.XLS
	}
	box := ui.Row(c, func() { label(c, title, 12.7, ink) }, layout.H(30), layout.MinW(54),
		layout.PadVH(0, 12), layout.Center(), layout.Middle()).Bg(bg).Border(1, border).Radius(6)
	return buttonHit(c, box, title, disabled, xlsTint(bg, ink, .08)).Clicked
}

func xlsRange(top, left, bottom, right int) sheet.Range {
	return sheet.Range{Start: sheet.Ref{Row: top, Col: left}, End: sheet.Ref{Row: bottom, Col: right}}
}
