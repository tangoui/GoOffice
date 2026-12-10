package layout

import (
	"sort"

	"onepage-office/internal/core/ooxml/docx"
)

const tablePageEpsilon = 1e-8

func (p *paginator) paginateTable(t measuredTable) {
	var rowIndex int
	var flow *tableRowFlow
	for rowIndex < len(t.rows) {
		x, width := p.columnGeometry()
		page := p.page()
		fresh := p.y <= page.Margins.Top+tablePageEpsilon
		emptyRoom := page.Size.H - page.Margins.Top - page.Margins.Bottom
		room := p.room()
		out := TableBox{Frame: Rect{X: x + t.offset(width), Y: p.y, W: t.width}, Path: t.path, Table: t.table}
		first := rowIndex
		if rowIndex > 0 && !t.rows[rowIndex].Header && t.headerHeight > 0 && t.headerHeight < room {
			out.Frame.H = t.headerHeight
			t.appendFragment(&out, 0, t.headerHeight, 0, true)
		}
		firstWhole := rowIndex
		flush := func() {
			if firstWhole < rowIndex {
				start, end := t.rows[firstWhole].Y, t.rowEnd(rowIndex-1)
				height := end - start
				t.appendFragment(&out, start, end, out.Frame.H-height, false)
				firstWhole = rowIndex
			}
		}
		for rowIndex < len(t.rows) && out.Frame.H < room-tablePageEpsilon {
			row := t.rows[rowIndex]
			available := room - out.Frame.H
			if flow == nil && row.Height <= available+tablePageEpsilon {
				out.Frame.H += row.Height
				rowIndex++
				continue
			}
			force := fresh && (rowIndex == first || out.Frame.H <= t.headerHeight+tablePageEpsilon)
			if flow == nil && keepTableRow(t.table.Rows[rowIndex], row.Height, emptyRoom, t.headerHeight, row.Header) && !force {
				break
			}
			candidate := flow
			if candidate == nil {
				candidate = t.newRowFlow(rowIndex)
			}
			part, complete, ok := candidate.take(available, force)
			if !ok {
				break
			}
			flush()
			t.appendRowPart(&out, row, part)
			if !complete {
				flow = candidate
				break
			}
			flow = nil
			rowIndex++
			firstWhole = rowIndex
		}
		flush()
		if !fresh && first == 0 && flow == nil && out.Frame.H <= t.headerHeight+tablePageEpsilon && rowIndex < len(t.rows) {
			// Keep the original header with its first body row when it fits on
			// the next page or column.
			rowIndex = 0
		} else if rowIndex > first || flow != nil && len(out.Rows) > 0 {
			page.Body = append(page.Body, out)
			p.y += out.Frame.H
		} else if fresh && room <= tablePageEpsilon {
			// A section with no body height has nowhere to lay out a table.
			return
		}
		if rowIndex < len(t.rows) {
			p.advance("")
		}
	}
}

func (t measuredTable) rowEnd(index int) float64 {
	row := t.rows[index]
	return row.Y + row.Height
}

func keepTableRow(source docx.Row, height, emptyRoom, headerHeight float64, header bool) bool {
	if !header && headerHeight < emptyRoom {
		emptyRoom -= headerHeight
	}
	if height > emptyRoom+tablePageEpsilon {
		return false
	}
	// A row sized entirely by its minimum can move intact. Content-driven
	// atLeast rows can use the remaining page space like automatic rows.
	return source.CantSplit || source.HeightRule == "exact" ||
		(source.HeightRule == "atLeast" || source.HeightRule == "") && pt(source.HeightTwips) >= height-tablePageEpsilon
}

type tableCellFlow struct {
	cell   CellBox
	cuts   []float64
	offset float64
}

type tableRowFlow struct {
	cells      []tableCellFlow
	heightLeft float64
	used       float64
	exact      bool
}

type tableRowPart struct {
	cells       []CellBox
	height      float64
	start, end  float64 // Offsets within the measured row for borders and vertical merges.
	first, last bool
}

func (t measuredTable) newRowFlow(index int) *tableRowFlow {
	row := t.rows[index]
	source := t.table.Rows[index]
	flow := &tableRowFlow{exact: source.HeightRule == "exact" && source.HeightTwips > 0}
	if source.HeightRule != "auto" {
		flow.heightLeft = pt(source.HeightTwips)
	}
	for _, i := range t.rowCells[index] {
		c := t.cells[i]
		if len(c.merged) > 0 || c.OriginRow != index {
			continue
		}
		limit := c.contentHeight - c.padding.Bottom
		if flow.exact {
			limit = min(limit, row.Height)
		}
		flow.cells = append(flow.cells, tableCellFlow{cell: c, cuts: cellCuts(c, limit), offset: c.padding.Top})
	}
	return flow
}

func (f *tableRowFlow) take(room float64, force bool) (tableRowPart, bool, bool) {
	if f.exact {
		room = min(room, f.heightLeft)
	}
	ends := make([]int, len(f.cells))
	advanced := false
	allFit := true
	for i, c := range f.cells {
		top, bottom := c.cell.fragmentPadding()
		limit := c.offset + room - top - bottom
		ends[i] = sort.Search(len(c.cuts), func(n int) bool { return c.cuts[n] > limit+tablePageEpsilon })
		advanced = advanced || ends[i] > 0
		allFit = allFit && ends[i] == len(c.cuts)
	}
	if !advanced && !allFit && !force && !(f.exact && f.heightLeft <= room+tablePageEpsilon) {
		return tableRowPart{}, false, false
	}
	if !advanced && !allFit && force {
		// An indivisible line or object taller than the body still needs to
		// consume a fragment. The cell clip confines its drawing to the page.
		for i, c := range f.cells {
			ends[i] = min(1, len(c.cuts))
		}
	}
	part := tableRowPart{height: min(room, f.heightLeft), start: f.used, first: f.used == 0}
	complete := f.heightLeft <= room+tablePageEpsilon
	for i, end := range ends {
		c := &f.cells[i]
		cell := c.cell
		cell.padding.Top, cell.padding.Bottom = cell.fragmentPadding()
		cell.Content = nil
		cell.contentHeight = 0
		if end > 0 {
			cut := c.cuts[end-1]
			stop := cut
			if end == len(c.cuts) {
				stop = max(stop, c.cell.contentHeight-c.cell.padding.Bottom)
			}
			stop = max(cut, min(stop, c.offset+room-cell.padding.Top-cell.padding.Bottom))
			cell.Content = clipCellContent(c.cell.Content, c.offset, stop)
			cell.contentHeight = stop - c.offset + cell.padding.Top + cell.padding.Bottom
			part.height = max(part.height, min(room, cell.contentHeight))
			c.offset = cut
			c.cuts = c.cuts[end:]
		}
		complete = complete && (f.exact || len(c.cuts) == 0)
		part.cells = append(part.cells, cell)
	}
	if !complete {
		part.height = room
	}
	part.last = complete
	f.heightLeft = max(0, f.heightLeft-part.height)
	f.used += part.height
	part.end = f.used
	return part, complete, part.height > 0
}

func (cell CellBox) fragmentPadding() (top, bottom float64) {
	// With zero source margins, ink can touch the continuation border.
	return max(1, cell.padding.Top), max(1, cell.padding.Bottom)
}

func (t measuredTable) appendRowPart(out *TableBox, row TableRowBox, part tableRowPart) {
	rowStart, rowEnd := row.Y, row.Y+row.Height
	// The resolved side borders keep their styles along the whole fragment.
	for _, edge := range t.edges {
		if edge.Y1 == edge.Y2 {
			if edge.Y1 == rowStart && out.Frame.H == 0 {
				edge.Y1, edge.Y2 = 0, 0
			} else if edge.Y1 == rowEnd {
				edge.Y1, edge.Y2 = out.Frame.H+part.height, out.Frame.H+part.height
			} else {
				continue
			}
		} else if edge.Y1 < rowEnd && edge.Y2 > rowStart {
			edge.Y1, edge.Y2 = out.Frame.H, out.Frame.H+part.height
		} else {
			continue
		}
		out.Edges = append(out.Edges, edge)
	}
	for _, cell := range part.cells {
		cell.Content = moveBoxes(cell.Content, 0, cell.padding.Top+cell.verticalOffset(part.height, cell.contentHeight))
		cell.Bounds.Y, cell.Bounds.H = out.Frame.H, part.height
		cell.ContinuesBefore, cell.ContinuesAfter = !part.first, !part.last
		out.Cells = append(out.Cells, cell)
	}
	for _, i := range t.rowCells[row.Index] {
		cell := t.cells[i]
		if cell.OriginRow == row.Index && len(cell.merged) == 0 {
			continue
		}
		start := min(rowEnd, rowStart+part.start) - cell.Bounds.Y
		end := min(rowEnd, rowStart+part.end) - cell.Bounds.Y
		if part.last {
			end = rowEnd - cell.Bounds.Y
		}
		aligned := moveBoxes(cell.Content, 0, cell.verticalOffset(cell.Bounds.H, cell.contentHeight))
		cell.Content = clipCellContent(aligned, start, end)
		cell.ContinuesBefore = start > 0
		cell.ContinuesAfter = end < cell.Bounds.H
		cell.Bounds.Y, cell.Bounds.H = out.Frame.H, part.height
		out.Cells = append(out.Cells, cell)
	}
	row.Y, row.Height = out.Frame.H, part.height
	out.Rows = append(out.Rows, row)
	out.Frame.H += part.height
}
