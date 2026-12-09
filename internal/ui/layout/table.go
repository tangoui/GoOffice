package layout

import (
	"maps"
	"slices"
	"sort"

	"gooffice/internal/core/ooxml/docx"
)

type TableBox struct {
	Frame Rect
	Path  []int
	Rows  []TableRowBox
	Cells []CellBox
	Edges []TableEdge
	Table *docx.Table
}

func (t TableBox) Bounds() Rect { return t.Frame }

type TableRowBox struct {
	Index          int
	Y, Height      float64
	Header, Repeat bool
}

type CellBox struct {
	Bounds                          Rect
	OriginRow, Column, ColumnSpan   int
	ContinuesBefore, ContinuesAfter bool
	Path                            []int
	Cell                            *docx.TableCell
	Content                         []Box
	merged                          []*docx.TableCell
	contentHeight                   float64
}

type measuredTable struct {
	table        *docx.Table
	path         []int
	width        float64
	rows         []TableRowBox
	cells        []CellBox
	edges        []TableEdge
	headerHeight float64
	cuts         []float64
}

const cellPadding = 3

func (l *DocLayout) measureTable(t *docx.Table, path []int, maxWidth float64, fields fieldContext) measuredTable {
	columns := tableColumns(t, maxWidth)
	fields.inCell = true
	out := measuredTable{table: t, path: path, width: columns[len(columns)-1]}
	borders, margins := tableStyle(l.doc.Styles, t)
	mergeAbove := map[[2]int]int{}
	var endedHeader bool
	var y float64
	for ri := range t.Rows {
		row := &t.Rows[ri]
		rowY := y
		nextMerged := map[[2]int]int{}
		var height float64
		col := 0
		for ci := range row.Cells {
			cell := &row.Cells[ci]
			span := max(1, cell.GridSpan)
			key := [2]int{col, span}
			if previous, ok := mergeAbove[key]; ok && cell.VMerge == "continue" {
				nextMerged[key] = previous
				out.cells[previous].merged = append(out.cells[previous].merged, cell)
				col += span
				continue
			}
			width := columns[col+span] - columns[col]
			cellPath := pathPlus(path, ri, ci)
			padding := cellMargins(margins, cell.Margins)
			contentWidth := max(1, width-padding.Left-padding.Right)
			boxes, contentHeight := l.stack(cell.Blocks, cellPath, contentWidth, fields.shift(columns[col]+padding.Left, y+padding.Top))
			_, contentHeight = bandExtent(boxes, contentHeight, false)
			boxes = moveBoxes(boxes, padding.Left, padding.Top)
			height = max(height, padding.Top+padding.Bottom+contentHeight)
			box := CellBox{
				Bounds:    Rect{X: columns[col], Y: y, W: width},
				OriginRow: ri, Column: col, ColumnSpan: span, Path: cellPath, Cell: cell, Content: boxes,
				contentHeight: padding.Top + padding.Bottom + contentHeight,
			}
			if cell.VMerge == "restart" {
				nextMerged[key] = len(out.cells)
			}
			out.cells = append(out.cells, box)
			col += span
		}
		height = max(height, 1)
		if row.HeightTwips > 0 {
			switch row.HeightRule {
			case "exact":
				height = pt(row.HeightTwips)
			case "", "atLeast":
				height = max(height, pt(row.HeightTwips))
			}
		}
		for ci := len(out.cells) - 1; ci >= 0 && out.cells[ci].OriginRow == ri; ci-- {
			out.cells[ci].Bounds.H = height
		}
		y += height
		for _, ci := range nextMerged {
			cell := &out.cells[ci]
			cell.Bounds.H = y - cell.Bounds.Y
		}
		mergeAbove = nextMerged
		header := row.Header && !endedHeader
		out.rows = append(out.rows, TableRowBox{Index: ri, Y: rowY, Height: height, Header: header})
		endedHeader = endedHeader || !header
		if header {
			out.headerHeight = y
		}
	}
	for i := range out.cells {
		cell := &out.cells[i]
		extra := max(0, cell.Bounds.H-cell.contentHeight)
		switch cell.Cell.VAlign {
		case "center":
			cell.Content = moveBoxes(cell.Content, 0, extra/2)
		case "bottom":
			cell.Content = moveBoxes(cell.Content, 0, extra)
		}
	}
	out.edges = tableEdges(out, columns, borders)
	out.cuts = tableCuts(out)
	return out
}

func tableStyle(styles *docx.Styles, table *docx.Table) (map[string]docx.Border, map[string]int) {
	borders, margins := map[string]docx.Border{}, map[string]int{}
	if styles != nil {
		id := table.Props.StyleID
		if id == "" {
			id = styles.DefaultTable
		}
		for _, style := range styleChain(styles, id) {
			if style.Kind == "table" {
				mergeTableEdges(borders, style.TableBorders)
				mergeTableEdges(margins, style.CellMargins)
			}
		}
	}
	mergeTableEdges(borders, table.Props.Borders)
	mergeTableEdges(margins, table.Props.CellMargins)
	return borders, margins
}

func mergeTableEdges[T any](dst, src map[string]T) {
	maps.Copy(dst, src)
	if value, ok := src["start"]; ok {
		dst["left"] = value
	}
	if value, ok := src["end"]; ok {
		dst["right"] = value
	}
}

func cellMargins(table, cell map[string]int) Margins {
	padding := Margins{cellPadding, cellPadding, cellPadding, cellPadding}
	for _, edge := range []struct {
		name, logical string
		value         *float64
	}{{"top", "", &padding.Top}, {"right", "end", &padding.Right}, {"bottom", "", &padding.Bottom}, {"left", "start", &padding.Left}} {
		if value, ok := cell[edge.logical]; ok {
			*edge.value = max(0, pt(value))
		} else if value, ok := cell[edge.name]; ok {
			*edge.value = max(0, pt(value))
		} else if value, ok := table[edge.name]; ok {
			*edge.value = max(0, pt(value))
		}
	}
	return padding
}

func tableColumns(t *docx.Table, maxWidth float64) []float64 {
	count := len(t.Grid)
	for _, row := range t.Rows {
		n := 0
		for _, cell := range row.Cells {
			n += max(1, cell.GridSpan)
		}
		count = max(count, n)
	}
	count = max(1, count)
	widths := make([]float64, count+1)
	target := maxWidth
	switch t.Props.WidthType {
	case "dxa":
		target = min(maxWidth, pt(t.Props.Width))
	case "pct":
		target = min(maxWidth, maxWidth*float64(t.Props.Width)/5000)
	}
	if target <= 0 {
		target = maxWidth
	}
	for i := range count {
		widths[i+1] = widths[i]
		if i < len(t.Grid) && t.Grid[i] > 0 {
			widths[i+1] += pt(t.Grid[i])
		} else {
			widths[i+1] += target / float64(count)
		}
	}
	total := widths[count]
	if t.Props.WidthType == "auto" && len(t.Grid) == count && total > 0 {
		target = min(maxWidth, total)
	}
	for i := range widths {
		widths[i] *= target / total
	}
	return widths
}

type lineInterval struct{ top, bottom float64 }

func tableCuts(table measuredTable) []float64 {
	cuts := make([]float64, 0, len(table.rows))
	var occupied []lineInterval
	for _, row := range table.rows {
		cuts = append(cuts, row.Y+row.Height)
	}
	for _, cell := range table.cells {
		cellEnd := cell.Bounds.Y + cell.Bounds.H
		for _, box := range cell.Content {
			r := box.Bounds()
			y := cell.Bounds.Y + r.Y
			if p, ok := box.(ParaBox); ok {
				for _, line := range p.Lines {
					top := y + line.Y
					bottom := min(cellEnd, top+line.Height)
					if top >= bottom {
						continue
					}
					cuts = append(cuts, bottom)
					occupied = append(occupied, lineInterval{top, bottom})
				}
			} else {
				bottom := min(cellEnd, y+r.H)
				if y < bottom {
					cuts = append(cuts, bottom)
					occupied = append(occupied, lineInterval{y, bottom})
				}
			}
		}
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	slices.SortFunc(occupied, func(a, b lineInterval) int {
		if a.top < b.top {
			return -1
		}
		if a.top > b.top {
			return 1
		}
		return 0
	})
	var highest float64
	interval := 0
	return slices.DeleteFunc(cuts, func(cut float64) bool {
		for interval < len(occupied) && occupied[interval].top < cut {
			highest = max(highest, occupied[interval].bottom)
			interval++
		}
		return highest > cut+1e-8
	})
}

func (t measuredTable) height() float64 {
	if len(t.rows) == 0 {
		return 0
	}
	last := t.rows[len(t.rows)-1]
	return last.Y + last.Height
}

func (t measuredTable) fragment(start, end, x, y float64, repeat bool) TableBox {
	out := TableBox{Frame: Rect{X: x, Y: y, W: t.width, H: end - start}, Path: t.path, Table: t.table}
	if repeat {
		t.appendFragment(&out, 0, t.headerHeight, 0, true)
		out.Frame.H += t.headerHeight
	}
	t.appendFragment(&out, start, end, out.Frame.H-(end-start), false)
	return out
}

func (t measuredTable) appendFragment(out *TableBox, start, end, dy float64, repeat bool) {
	out.Edges = appendTableEdges(out.Edges, t.edges, start, end, dy)
	for _, row := range t.rows {
		lo, hi := max(row.Y, start), min(row.Y+row.Height, end)
		if lo < hi {
			row.Y, row.Height, row.Repeat = dy+lo-start, hi-lo, repeat
			out.Rows = append(out.Rows, row)
		}
	}
	for _, c := range t.cells {
		lo, hi := max(c.Bounds.Y, start), min(c.Bounds.Y+c.Bounds.H, end)
		if lo >= hi {
			continue
		}
		cell := c
		cell.Bounds.Y, cell.Bounds.H = dy+lo-start, hi-lo
		cell.ContinuesBefore, cell.ContinuesAfter = lo > c.Bounds.Y, hi < c.Bounds.Y+c.Bounds.H
		if cell.ContinuesBefore || cell.ContinuesAfter {
			cell.Content = clipCellContent(c.Content, lo-c.Bounds.Y, hi-c.Bounds.Y)
		}
		out.Cells = append(out.Cells, cell)
	}
}

func clipCellContent(boxes []Box, top, bottom float64) []Box {
	var out []Box
	for _, b := range boxes {
		frame := b.Bounds()
		if frame.Y >= bottom || frame.Y+frame.H <= top {
			continue
		}
		if p, ok := b.(ParaBox); ok {
			begin := sort.Search(len(p.Lines), func(i int) bool {
				line := p.Lines[i]
				return frame.Y+line.Y+line.Height/2 >= top
			})
			end := sort.Search(len(p.Lines), func(i int) bool {
				line := p.Lines[i]
				return frame.Y+line.Y+line.Height/2 >= bottom
			})
			if begin < end {
				offset := p.Lines[begin].Y
				if begin == 0 {
					offset = 0
				}
				part := paragraphSlice(p, begin, end, offset)
				part.Y += offset
				out = append(out, part)
			}
		} else if frame.Y >= top {
			out = append(out, b)
		}
	}
	return moveBoxes(out, 0, -top)
}

func (t measuredTable) offset(width float64) float64 {
	return tableOffset(t.table, width, t.width)
}

func tableOffset(table *docx.Table, width, tableWidth float64) float64 {
	switch table.Props.Align {
	case "center":
		return max(0, width-tableWidth) / 2
	case "right", "end":
		return max(0, width-tableWidth)
	default:
		return pt(table.Props.IndentTwips)
	}
}

func tableAvailableWidth(table *docx.Table, width float64) float64 {
	switch table.Props.Align {
	case "center", "right", "end":
		return width
	default:
		return max(1, width-max(0, pt(table.Props.IndentTwips)))
	}
}

func (p *paginator) placeTable(table *docx.Table, path []int) {
	x, width := p.columnGeometry()
	fields := fieldText(len(p.Pages), len(p.Pages))
	fields.grid = p.sectionProps().Grid
	t := p.measureTable(table, path, tableAvailableWidth(table, width), fields)
	x += t.offset(width)
	for start := 0.0; start < t.height(); {
		room := p.room()
		repeat := start >= t.headerHeight && t.headerHeight > 0 && t.headerHeight < room
		if repeat {
			room -= t.headerHeight
		}
		maxEnd := min(t.height(), start+room)
		cut := sort.Search(len(t.cuts), func(i int) bool { return t.cuts[i] > maxEnd+1e-8 })
		end := start
		if cut > 0 {
			end = t.cuts[cut-1]
		}
		if next := sort.Search(len(t.rows), func(i int) bool { return t.rows[i].Y+t.rows[i].Height > maxEnd+1e-8 }); next < len(t.rows) {
			row, source := t.rows[next], t.table.Rows[next]
			emptyRoom := p.page().Size.H - p.page().Margins.Bottom - p.page().Margins.Top
			// Move a row intact if its minimum height can fit on a fresh page.
			// Over-height rows still use the existing line-aware split.
			if row.Y >= start && row.Y < end && row.Height <= emptyRoom-t.headerHeight &&
				(source.CantSplit || source.HeightTwips > 0 && source.HeightRule != "auto") {
				end = start
				if cut := sort.SearchFloat64s(t.cuts, row.Y+1e-8); cut > 0 {
					end = max(start, t.cuts[cut-1])
				}
			}
		}
		if end <= start || start == 0 && end <= t.headerHeight && end < t.height() {
			if p.y > p.page().Margins.Top {
				p.advance("")
				x, width = p.columnGeometry()
				x += t.offset(width)
				continue
			}
			// If different line rhythms leave no shared cut, split the row
			// within the available height. Lines are assigned by midpoint.
			end = maxEnd
			if end <= start {
				end = min(t.height(), start+1)
			}
		}
		fragment := t.fragment(start, end, x, p.y, repeat)
		p.page().Body = append(p.page().Body, fragment)
		p.y += fragment.Frame.H
		start = end
		if start < t.height() {
			p.advance("")
			x, width = p.columnGeometry()
			x += t.offset(width)
		}
	}
}
