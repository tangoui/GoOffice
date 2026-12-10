package docview

import (
	"maps"
	"slices"

	"onepage-office/internal/core/ooxml/docx"
)

func emptyCell() docx.TableCell {
	return docx.TableCell{GridSpan: 1, Blocks: []docx.Block{&docx.Paragraph{}}}
}

func emptyRow(cols int) docx.Row {
	row := docx.Row{Cells: make([]docx.TableCell, cols)}
	for i := range row.Cells {
		row.Cells[i] = emptyCell()
	}
	return row
}

func (e *Editor) InsertTable(rows, cols int, header bool) {
	rows, cols = max(1, min(rows, 60)), max(1, min(cols, 20))
	i := e.Selection.Focus.Path[0] + 1
	t := &docx.Table{Grid: make([]int, cols), Rows: make([]docx.Row, rows)}
	for n := range t.Grid {
		t.Grid[n] = 1440
	}
	for r := range t.Rows {
		t.Rows[r] = emptyRow(cols)
		t.Rows[r].Header = header && r == 0
	}
	pos := Pos{Path: []int{i, 0, 0, 0}}
	var blocks []docx.Block
	blocks = append(blocks, t)
	if i == len(e.Document.Body) {
		blocks = append(blocks, &docx.Paragraph{})
	}
	e.apply([]action{e.replaceBlocks(i, i, blocks)}, Selection{pos, pos}, timeZero)
}

func (e *Editor) TableAtCaret() (*docx.Table, int, int) {
	pos := e.Selection.Focus
	if len(pos.Path) < 4 {
		return nil, 0, 0
	}
	t, ok := e.Document.Body[pos.Path[0]].(*docx.Table)
	if !ok {
		return nil, 0, 0
	}
	return t, pos.Path[1], pos.Path[2]
}

func copyTable(t *docx.Table) docx.Table {
	next := *t
	next.Grid = slices.Clone(t.Grid)
	next.Rows = slices.Clone(t.Rows)
	next.Props.Borders = maps.Clone(t.Props.Borders)
	for r := range next.Rows {
		next.Rows[r].Cells = slices.Clone(t.Rows[r].Cells)
		for c := range next.Rows[r].Cells {
			next.Rows[r].Cells[c].Borders = maps.Clone(next.Rows[r].Cells[c].Borders)
		}
	}
	return next
}

func (e *Editor) EditTable(edit func(t *docx.Table, r, c int)) {
	t, r, c := e.TableAtCaret()
	if t == nil {
		return
	}
	index := e.Selection.Focus.Path[0]
	before := copyTable(t)
	next := copyTable(t)
	edit(&next, r, c)
	if len(next.Rows) == 0 || len(next.Rows[0].Cells) == 0 {
		p := &docx.Paragraph{}
		pos := Pos{Path: []int{index}}
		e.apply([]action{e.replaceBlocks(index, index+1, []docx.Block{p})}, Selection{pos, pos}, timeZero)
		return
	}
	r = min(r, len(next.Rows)-1)
	c = min(c, len(next.Rows[r].Cells)-1)
	pos := Pos{Path: []int{index, r, max(0, c), 0}}
	update := action{changed: []int{index}, apply: func(undo bool) {
		if undo {
			e.Document.EditTable(t, before)
		} else {
			e.Document.EditTable(t, next)
		}
	}}
	e.apply([]action{update}, Selection{pos, pos}, timeZero)
}

func (e *Editor) TableCommand(action string) {
	start, end := e.Selection.Ordered()
	e.EditTable(func(t *docx.Table, r, c int) {
		switch action {
		case "above", "below":
			if action == "below" {
				r++
			}
			t.Rows = slices.Insert(t.Rows, r, emptyRow(len(t.Grid)))
		case "row":
			t.Rows = slices.Delete(t.Rows, r, r+1)
		case "left", "right", "column":
			grid := 0
			for _, cell := range t.Rows[r].Cells[:c] {
				grid += max(1, cell.GridSpan)
			}
			if action == "right" {
				grid += max(1, t.Rows[r].Cells[c].GridSpan)
			}
			if action == "column" && grid < len(t.Grid) {
				t.Grid = slices.Delete(t.Grid, grid, grid+1)
			}
			if action != "column" && grid <= len(t.Grid) {
				t.Grid = slices.Insert(t.Grid, grid, 1440)
			}
			for i := range t.Rows {
				editGridColumn(&t.Rows[i], grid, action == "column")
			}
		case "table":
			t.Rows = nil
		case "hdr":
			t.Rows[0].Header = !t.Rows[0].Header
		case "band":
			for i := 1; i < len(t.Rows); i += 2 {
				for j := range t.Rows[i].Cells {
					if t.Rows[i].Cells[j].Shading == "f1f5ff" {
						t.Rows[i].Cells[j].Shading = ""
					} else {
						t.Rows[i].Cells[j].Shading = "f1f5ff"
					}
				}
			}
		case "even":
			for i := range t.Grid {
				t.Grid[i] = 1440
			}
		case "fit":
			for i := range t.Grid {
				t.Grid[i] = 600
			}
			for _, row := range t.Rows {
				grid := 0
				for _, cell := range row.Cells {
					span := max(1, cell.GridSpan)
					for _, block := range cell.Blocks {
						if p, ok := block.(*docx.Paragraph); ok && grid < len(t.Grid) {
							t.Grid[grid] = max(t.Grid[grid], min(5400, len(visible(p))*170/span))
						}
					}
					grid += span
				}
			}
		case "merge":
			mergeTableSelection(t, r, c, start, end)
		case "split":
			splitTableCell(t, r, c)

		case "st-plain", "st-grid", "st-light", "st-blue", "st-green":
			style := map[string]string{"st-plain": "", "st-grid": "TableGrid", "st-light": "LightShading", "st-blue": "LightShading-Accent1", "st-green": "LightShading-Accent6"}
			t.Props.StyleID = style[action]
			shade := map[string]string{"st-light": "f1f5f9", "st-blue": "dbeafe", "st-green": "dcfce7"}
			for row := range t.Rows {
				for col := range t.Rows[row].Cells {
					color := ""
					if row == 0 {
						color = shade[action]
					}
					t.Rows[row].Cells[col].Shading = color
				}
			}
			if action != "st-plain" {
				t.Props.Borders = map[string]docx.Border{}
				for _, edge := range []string{"top", "bottom", "left", "right", "insideH", "insideV"} {
					t.Props.Borders[edge] = docx.Border{Style: "single", Color: "c9cdd4", SizeEighthPt: 4}
				}
			} else {
				t.Props.Borders = nil
			}
		}
	})
}

func editGridColumn(row *docx.Row, at int, remove bool) {
	grid := 0
	for i, cell := range row.Cells {
		span := max(1, cell.GridSpan)
		if at >= grid && at < grid+span {
			if !remove && at == grid {
				row.Cells = slices.Insert(row.Cells, i, emptyCell())
			} else if !remove {
				row.Cells[i].GridSpan = span + 1
			} else if span > 1 {
				row.Cells[i].GridSpan = span - 1
			} else {
				row.Cells = slices.Delete(row.Cells, i, i+1)
			}
			return
		}
		grid += span
	}
	if !remove {
		row.Cells = append(row.Cells, emptyCell())
	}
}

func (e *Editor) ResizeTableColumn(column int, twips int) {
	e.EditTable(func(t *docx.Table, _, _ int) {
		if column >= 0 && column < len(t.Grid) {
			t.Grid[column] = max(120, twips)
		}
	})
}

func mergeTableSelection(t *docx.Table, row, col int, start, end Pos) {
	top, bottom := row, row
	first, last := cellGridStart(t.Rows[row], col), cellGridStart(t.Rows[row], col+1)
	if len(start.Path) >= 4 && len(end.Path) >= 4 && start.Path[0] == end.Path[0] && Compare(start, end) != 0 {
		top, bottom = start.Path[1], end.Path[1]
		a, b := t.Rows[top], t.Rows[bottom]
		first = min(cellGridStart(a, start.Path[2]), cellGridStart(b, end.Path[2]))
		last = max(cellGridStart(a, start.Path[2]+1), cellGridStart(b, end.Path[2]+1))
	} else if col+1 < len(t.Rows[row].Cells) {
		last = cellGridStart(t.Rows[row], col+2)
	}
	type selectedColumns struct{ left, right int }
	var ranges []selectedColumns
	for r := top; r <= bottom; r++ {
		left, right := gridCellIndex(t.Rows[r], first), gridCellIndex(t.Rows[r], last)
		if left < 0 || right <= left {
			return
		}
		for _, cell := range t.Rows[r].Cells[left:right] {
			if cell.VMerge != "" {
				return
			}
		}
		ranges = append(ranges, selectedColumns{left, right})
	}
	owner := t.Rows[top].Cells[ranges[0].left]
	owner.Blocks = nil
	owner.GridSpan = last - first
	for i, region := range ranges {
		cells := t.Rows[top+i].Cells
		for _, cell := range cells[region.left:region.right] {
			owner.Blocks = append(owner.Blocks, cell.Blocks...)
		}
		merged := cells[region.left]
		merged.GridSpan = last - first
		if i > 0 {
			merged.VMerge = "continue"
			merged.Blocks = []docx.Block{&docx.Paragraph{}}
		}
		t.Rows[top+i].Cells = slices.Replace(cells, region.left, region.right, merged)
	}
	if bottom > top {
		owner.VMerge = "restart"
	}
	t.Rows[top].Cells[ranges[0].left] = owner
}

func splitTableCell(t *docx.Table, row, col int) {
	grid := cellGridStart(t.Rows[row], col)
	span := max(1, t.Rows[row].Cells[col].GridSpan)
	for row > 0 && t.Rows[row].Cells[col].VMerge == "continue" {
		above := gridCellIndex(t.Rows[row-1], grid)
		if above < 0 || above >= len(t.Rows[row-1].Cells) ||
			(t.Rows[row-1].Cells[above].VMerge != "restart" && t.Rows[row-1].Cells[above].VMerge != "continue") {
			break
		}
		row, col = row-1, above
	}
	vertical := t.Rows[row].Cells[col].VMerge == "restart"
	for r := row; r < len(t.Rows); r++ {
		i := gridCellIndex(t.Rows[r], grid)
		if i < 0 || i >= len(t.Rows[r].Cells) {
			break
		}
		cells := t.Rows[r].Cells
		if r > row && (!vertical || cells[i].VMerge != "continue" || cells[i].GridSpan != span) {
			break
		}
		cells[i].GridSpan, cells[i].VMerge = 1, ""
		if span > 1 {
			t.Rows[r].Cells = slices.Insert(cells, i+1, emptyRow(span-1).Cells...)
		}
	}
}

func cellGridStart(r docx.Row, index int) int {
	grid := 0
	for _, c := range r.Cells[:min(index, len(r.Cells))] {
		grid += max(1, c.GridSpan)
	}
	return grid
}

func gridCellIndex(r docx.Row, column int) int {
	grid := 0
	for i, c := range r.Cells {
		if grid == column {
			return i
		}
		grid += max(1, c.GridSpan)
	}
	if grid == column {
		return len(r.Cells)
	}
	return -1
}
