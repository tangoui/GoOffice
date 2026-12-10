package sheet

import (
	"fmt"

	"onepage-office/internal/core/sheet/formula"
)

// ShiftCells inserts or deletes a rectangular block and shifts cells within
// its columns (Row) or its rows. Whole-axis changes use the structural ops.
type ShiftCells struct {
	Sheet       string
	Range       Range
	Row, Insert bool
}

func (op ShiftCells) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	rng, err := localRange(op.Range, ws)
	if err != nil {
		return nil, err
	}
	top, left, bottom, right := rng.Limits()
	count := right - left + 1
	affected := rectangle(top, left, bottom, MaxCols-1)
	if op.Row {
		count = bottom - top + 1
		affected = rectangle(top, left, MaxRows-1, right)
	}
	for _, m := range ws.merges {
		mt, ml, mb, mr := m.Limits()
		at, al, ab, ar := affected.Limits()
		if mt <= ab && mb >= at && ml <= ar && mr >= al {
			return nil, fmt.Errorf("此操作要求合并单元格大小相同")
		}
	}
	delta := -count
	if op.Insert {
		delta = count
	}
	cells := make(map[Ref]Cell)
	ws.IterStyled(affected, func(row, col int, cell Cell) bool { cells[Ref{Row: row, Col: col}] = cell; return true })
	out := make(map[Ref]Cell, len(cells))
	for ref := range cells {
		out[ref] = Cell{}
	}
	for ref, cell := range cells {
		if !op.Insert && ref.Row <= bottom && ref.Col <= right {
			continue
		}
		at := ref
		if op.Row {
			at.Row += delta
		} else {
			at.Col += delta
		}
		if !at.Valid() {
			return nil, fmt.Errorf("操作超出了工作表范围")
		}
		cell.Formula = formula.Translate(cell.Formula, at.Row-ref.Row, at.Col-ref.Col)
		out[at] = cell
	}
	edits := cellEdits{sheet: ws.name, edits: make([]cellEdit, 0, len(out))}
	for at, cell := range out {
		edits.edits = append(edits.edits, cellEdit{at.Row, at.Col, cell})
	}
	return edits.Apply(w)
}
