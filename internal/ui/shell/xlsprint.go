package shell

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strconv"

	sysprint "github.com/tangoui/tango/sys/print"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/xuri/excelize/v2"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/sheetview"
	"gooffice/internal/ui/theme"
	"gooffice/internal/ui/widget"
)

const (
	xlsPrintSheet = "打印活动工作表"
	xlsPrintBook  = "打印整个工作簿"
	xlsPrintRange = "打印选定区域"
	xlsFitWidth   = "将所有列调整为一页"
	xlsFitHeight  = "将所有行调整为一页"
	xlsFitPage    = "将工作表调整为一页"
	xlsNoFit      = "无缩放"
	xlsA4         = "A4（21 × 29.7 厘米）"
)

type xlsPrintView struct {
	open, busy, grid, headers                      bool
	rangeMode, scaling, orientation, paper, copies string
	colour                                         string
	pages                                          []xlsPrintPage
}

type xlsPrintTrack struct {
	index int
	size  float32
}

type xlsPrintPage struct {
	ws            *sheet.Sheet
	book          *sheet.Workbook
	width, height float32
	scale         float32
	margin        float32
	rows, columns []xlsPrintTrack
}

func paginateXLS(ws *sheet.Sheet, rng sheet.Range, width, height float32, scaling string, headers bool) []xlsPrintPage {
	const margin = 46
	top, left, bottom, right := rng.Limits()
	rows := make([]xlsPrintTrack, 0, bottom-top+1)
	cols := make([]xlsPrintTrack, 0, right-left+1)
	totalWidth, totalHeight := float32(0), float32(0)
	for col := left; col <= right; col++ {
		if size := sheetview.ColPixels(ws, col); !ws.Hidden(false, col) && size > 0 {
			cols = append(cols, xlsPrintTrack{col, size})
			totalWidth += size
		}
	}
	for row := top; row <= bottom; row++ {
		if size := sheetview.RowPixels(ws, row); ws.RowVisible(row) && size > 0 {
			rows = append(rows, xlsPrintTrack{row, size})
			totalHeight += size
		}
	}
	if len(rows) == 0 || len(cols) == 0 {
		return nil
	}
	usableW, usableH := width-2*margin, height-2*margin
	headW, headH := float32(0), float32(0)
	if headers {
		headW, headH = 42, 25
	}
	scale := float32(1)
	if scaling == xlsFitWidth || scaling == xlsFitPage {
		scale = min(scale, usableW/(totalWidth+headW))
	}
	if scaling == xlsFitHeight || scaling == xlsFitPage {
		scale = min(scale, usableH/(totalHeight+headH))
	}
	var pages []xlsPrintPage
	for _, rs := range xlsPaginateAxis(rows, usableH/scale-headH) {
		for _, cs := range xlsPaginateAxis(cols, usableW/scale-headW) {
			pages = append(pages, xlsPrintPage{ws: ws, width: width, height: height, scale: scale, margin: margin, rows: rs, columns: cs})
		}
	}
	return pages
}

func xlsPaginateAxis(tracks []xlsPrintTrack, available float32) [][]xlsPrintTrack {
	var pages [][]xlsPrintTrack
	first, used := 0, float32(0)
	for i, track := range tracks {
		if i > first && used+track.size > available+.01 {
			pages = append(pages, tracks[first:i])
			first, used = i, 0
		}
		used += track.size
	}
	if len(tracks) > 0 {
		pages = append(pages, tracks[first:])
	}
	return pages
}

func (x *xlsDocument) openPrint() {
	x.printView = xlsPrintView{
		open: true, grid: true, headers: true, rangeMode: xlsPrintSheet, scaling: xlsFitWidth,
		orientation: "纵向", paper: xlsA4, copies: "1", colour: "彩色",
	}
	x.refreshPrint()
}

func (x *xlsDocument) refreshPrint() {
	v := &x.printView
	width, height := float32(794), float32(1123)
	switch v.paper {
	case "A3（29.7 × 42 厘米）":
		width, height = 1123, 1587
	case "B5（17.6 × 25 厘米）":
		width, height = 665, 945
	case "Letter":
		width, height = 816, 1056
	}
	if v.orientation == "横向" {
		width, height = height, width
	}
	ws, view := x.current()
	sheets := []*sheet.Sheet{ws}
	if v.rangeMode == xlsPrintBook {
		sheets = x.book.Sheets()
	}
	v.pages = v.pages[:0]
	for _, worksheet := range sheets {
		if !x.book.SheetVisible(worksheet.Name()) {
			continue
		}
		var region sheet.Range
		if v.rangeMode == xlsPrintRange {
			region = view.Primary()
			if region.End.Row == sheet.MaxRows-1 || region.End.Col == sheet.MaxCols-1 {
				rows, cols := worksheet.Bounds()
				region.End.Row = max(region.Start.Row, min(region.End.Row, rows-1))
				region.End.Col = max(region.Start.Col, min(region.End.Col, cols-1))
			}
		} else {
			rows, cols := worksheet.Bounds()
			if rows == 0 || cols == 0 {
				continue
			}
			region = xlsRange(0, 0, rows-1, cols-1)
		}
		for _, page := range paginateXLS(worksheet, region, width, height, v.scaling, v.headers) {
			page.book = x.book
			v.pages = append(v.pages, page)
		}
	}
}

func (s *Shell) drawXLSPrint(c *ui.Context, x *xlsDocument) {
	p := s.palette()
	v := &x.printView
	ui.StackBox(c, func() {
		ui.Row(c, func() {
			ui.Scroll(c, func() {
				ui.Row(c, func() { s.symbol(c, "print", 18, p.Ink); label(c, "打印", 16, p.Ink).Strong() }, layout.Gap(8), layout.Middle())
				label(c, "打印机", 12, p.Ink3)
				label(c, "在系统打印窗口选择", 13, p.Ink)
				s.xlsField(c, "份数", &v.copies, nil)
				pdfDeskTitle(c, "页面", p)
				s.pdfPropertySelect(c, "范围", &v.rangeMode, ui.Opts(xlsPrintSheet, xlsPrintBook, xlsPrintRange), x.refreshPrint)
				if ui.Checkbox(c, "网格线", &v.grid).Changed() {
					c.Invalidate()
				}
				if ui.Checkbox(c, "标题", &v.headers).Changed() {
					x.refreshPrint()
				}
				pdfDeskTitle(c, "纸张", p)
				s.pdfPropertySelect(c, "方向", &v.orientation, ui.Opts("纵向", "横向"), x.refreshPrint)
				s.pdfPropertySelect(c, "纸张", &v.paper, ui.Opts(xlsA4, "A3（29.7 × 42 厘米）", "B5（17.6 × 25 厘米）", "Letter"), x.refreshPrint)
				s.pdfPropertySelect(c, "缩放", &v.scaling, ui.Opts(xlsNoFit, xlsFitPage, xlsFitWidth, xlsFitHeight), x.refreshPrint)
				s.pdfPropertySelect(c, "颜色", &v.colour, ui.Opts("彩色", "黑白"), func() { c.Invalidate() })
				ui.Row(c, func() {
					if s.xlsDialogButton(c, "取消", false, false) {
						v.open = false
						c.Invalidate()
					}
					if s.xlsDialogButton(c, "打印", true, v.busy || len(v.pages) == 0 || x.calculating) {
						s.dispatchXLSPrint(x)
						c.Invalidate()
					}
				}, layout.Gap(8))
			}, layout.W(299), layout.Shrink(0), layout.PadVH(16, 18), layout.Gap(12)).Bg(p.Panel)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			ui.Scroll(c, func() {
				for i, page := range v.pages {
					if i == 5 {
						label(c, fmt.Sprintf("其余 %d 页将一并打印", len(v.pages)-i), 13, p.Ink3)
						break
					}
					maxW := float32(420)
					if page.width > page.height {
						maxW = 560
					}
					ui.Key(c, i, func() {
						ui.Div(c, layout.Size(maxW, maxW*page.height/page.width), layout.Shrink(0)).
							Bg(p.Paper).Shadow(paperShadow()).Paint(func(l *paint.List, r geom.Rect) {
							paintXLSPrintPage(c, l, r, page, v.grid, v.headers, v.colour == "黑白")
						})
					})
				}
				if len(v.pages) == 0 {
					label(c, "没有要打印的页面", 13, p.Ink3)
				}
			}, layout.Grow(1), layout.MinW(0), layout.Pad(26), layout.Gap(18), layout.AlignItems(layout.AlignCenter)).Bg(p.Desk)
		}, layout.Fill(), layout.Stretch())
		ui.Row(c, func() { label(c, fmt.Sprintf("共 %d 页 · %s", len(v.pages), v.colour), 12, p.Ink2) },
			layout.Abs(layout.Unset, layout.Unset, 16, 12), layout.PadVH(4, 8)).Bg(p.Panel).Radius(8)
	}, layout.Grow(1), layout.MinH(0)).Bg(p.App)
}

func paintXLSPrintPage(c *ui.Context, l *paint.List, r geom.Rect, page xlsPrintPage, grid, headers, gray bool) {
	p := theme.Light()
	factor := r.W / page.width
	l.Clip(r, geom.Rad(0))
	l.Transform(geom.Translate(r.X+page.margin*factor, r.Y+page.margin*factor).Mul(geom.Scale(factor*page.scale, factor*page.scale)))
	x0, y0 := float32(0), float32(0)
	if headers {
		x0, y0 = 42, 25
	}
	st := c.TextStyle(12.8, text.Regular)
	x, y := x0, y0
	for _, col := range page.columns {
		if headers {
			name, _ := excelize.ColumnNumberToName(col.index + 1)
			head := geom.R(x, 0, col.size, y0)
			l.Fill(head, geom.Rad(0), p.Panel2)
			l.Stroke(head, geom.Rad(0), 1, p.Line)
			xlsGridText(c, l, name, head, "center", "center", st, p.Ink2, false, false, false)
		}
		x += col.size
	}
	merges := page.ws.Merges()
	for _, row := range page.rows {
		if headers {
			head := geom.R(0, y, x0, row.size)
			l.Fill(head, geom.Rad(0), p.Panel2)
			l.Stroke(head, geom.Rad(0), 1, p.Line)
			xlsGridText(c, l, strconv.Itoa(row.index+1), head, "center", "center", st, p.Ink2, false, false, false)
		}
		x = x0
		for ci, col := range page.columns {
			cell := page.ws.Cell(row.index, col.index)
			rect := geom.R(x, y, col.size, row.size)
			x += col.size
			skip := false
			for _, merge := range merges {
				top, left, bottom, right := merge.Limits()
				if row.index < top || row.index > bottom || col.index < left || col.index > right {
					continue
				}
				if row.index != top || col.index != left {
					skip = true
					break
				}
				for _, next := range page.columns[ci+1:] {
					if next.index > right {
						break
					}
					rect.W += next.size
				}
				for _, next := range page.rows {
					if next.index > top && next.index <= bottom {
						rect.H += next.size
					}
				}
				break
			}
			if skip {
				continue
			}
			style := sheet.Style{}
			if page.book != nil && cell.StyleID != 0 {
				style = page.book.Style(cell.StyleID)
			}
			ink := p.PaperInk
			if !gray {
				ink = xlsColor(style.Font.Color, ink)
				if style.Fill != "" {
					l.Fill(rect, geom.Rad(0), xlsColor(style.Fill, p.Paper))
				}
			}
			if grid {
				l.Stroke(rect, geom.Rad(0), 1, p.Line)
			}
			font := st
			if style.Font.Bold {
				font.Weight = text.Semibold
			}
			if style.Font.Size > 0 {
				font.Size *= float32(style.Font.Size / 11)
			}
			align := style.HAlign
			if align == "" && cell.Value.Kind == sheet.Number {
				align = "right"
			}
			value := xlsDisplay(cell.Value, style.NumFmt)
			if value != "" {
				font, _ = xlsDocumentFont(font, style.Font, value)
				xlsGridText(c, l, value, rect.Inset(geom.VH(0, 5)), align, style.VAlign, font, ink, style.Wrap, style.Font.Underline != "", style.Font.Strike)
			}
		}
		y += row.size
	}
	l.Pop()
	l.Pop()
}

func makeXLSPrintPDF(pages []xlsPrintPage, grid, headers, gray bool) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New("没有要打印的页面")
	}
	renders := make([]image.Image, 0, len(pages))
	for _, page := range pages {
		driver := ui.NewDriver(func(c *ui.Context) {
			ui.Div(c, layout.Fill()).Bg(color.NRGBA{R: 255, G: 255, B: 255, A: 255}).
				Paint(func(l *paint.List, r geom.Rect) { paintXLSPrintPage(c, l, r, page, grid, headers, gray) })
		}, ui.DriverOptions{Width: page.width, Height: page.height, Theme: NewTangoTheme(false, nil)})
		renders = append(renders, driver.Settle())
		driver.Runner().Close()
	}
	return sysprint.ImagePDF(renders...)
}

func (s *Shell) dispatchXLSPrint(x *xlsDocument) {
	v := &x.printView
	copies, err := strconv.Atoi(v.copies)
	if err != nil || copies < 1 || copies > 999 {
		widget.Toast("请输入 1 到 999 份")
		return
	}
	if s.pdf.print == nil {
		widget.Toast("当前系统暂不支持打印")
		return
	}
	v.busy = true
	data, err := makeXLSPrintPDF(v.pages, v.grid, v.headers, v.colour == "黑白")
	if err == nil {
		err = s.pdf.print(data, copies)
	}
	v.busy = false
	if err == nil {
		v.open = false
	} else if !errors.Is(err, sysprint.ErrCanceled) {
		xlsToast(err)
	}
}
