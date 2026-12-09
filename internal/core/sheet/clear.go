package sheet

import (
	"bytes"
	"fmt"
)

// ClearValues removes values and formulas in ranges while retaining styles.
type ClearValues struct {
	Sheet  string
	Ranges []Range
}

func (op ClearValues) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if len(op.Ranges) == 1 {
		top, left, bottom, right := op.Ranges[0].Limits()
		if top == 0 && left == 0 && bottom == MaxRows-1 && right == MaxCols-1 {
			if state, ok := w.emptyUnstyledSheet(s); ok {
				return state.Apply(w)
			}
		}
	}
	work := cellEdits{sheet: s.name}
	for _, rng := range op.Ranges {
		rng, err := localRange(rng, s)
		if err != nil {
			return nil, err
		}
		s.Iter(rng, func(r, c int, cell Cell) bool {
			work.edits = append(work.edits, cellEdit{r, c, Cell{StyleID: cell.StyleID}})
			return true
		})
	}
	return work.Apply(w)
}

// For large, untouched value-only sheets, clearing the cell data is one
// package edit instead of millions of calls into the worksheet library.
func (w *Workbook) emptyUnstyledSheet(s *Sheet) (swapSheetCells, bool) {
	if len(s.cells) < 1024 || len(s.rowHeights) != 0 || len(s.hiddenRows) != 0 || s.filter != nil {
		return swapSheetCells{}, false
	}
	if _, loaded := w.file.Sheet.Load(s.part); loaded {
		return swapSheetCells{}, false
	}
	part, ok := w.file.Pkg.Load(s.part)
	if !ok {
		return swapSheetCells{}, false
	}
	raw := part.([]byte)
	from, to := bytes.Index(raw, []byte("<sheetData>")), bytes.Index(raw, []byte("</sheetData>"))
	if from < 0 || to < from {
		return swapSheetCells{}, false
	}
	// Cell style, formulas and row-level attributes require the regular
	// sparse editor. Rows with a numeric index and no other attribute can go.
	for _, row := range s.cells {
		for _, cell := range row {
			if cell.StyleID != 0 || cell.Formula != "" {
				return swapSheetCells{}, false
			}
		}
	}
	data := raw[from+len("<sheetData>") : to]
	for {
		i := bytes.Index(data, []byte("<row"))
		if i < 0 {
			break
		}
		data = data[i+len("<row"):]
		end := bytes.IndexByte(data, '>')
		if end < 0 {
			return swapSheetCells{}, false
		}
		tag := bytes.TrimSpace(data[:end])
		if len(tag) != 0 && (!bytes.HasPrefix(tag, []byte(`r="`)) || bytes.Count(tag, []byte{'"'}) != 2 || tag[len(tag)-1] != '"') {
			return swapSheetCells{}, false
		}
		data = data[end+1:]
	}
	const empty = "<sheetData/>"
	replacement := make([]byte, 0, from+len(empty)+len(raw)-to-len("</sheetData>"))
	replacement = append(replacement, raw[:from]...)
	replacement = append(replacement, empty...)
	replacement = append(replacement, raw[to+len("</sheetData>"):]...)
	return swapSheetCells{s.name, replacement, make(map[int]map[int]Cell)}, true
}

type swapSheetCells struct {
	name  string
	part  []byte
	cells map[int]map[int]Cell
}

func (op swapSheetCells) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.name)
	if err != nil {
		return nil, err
	}
	if _, loaded := w.file.Sheet.Load(s.part); loaded {
		if _, err := w.file.WriteToBuffer(); err != nil {
			return nil, err
		}
	}
	part, ok := w.file.Pkg.Load(s.part)
	if !ok {
		return nil, fmt.Errorf("missing worksheet part %q", s.part)
	}
	inverse := swapSheetCells{s.name, part.([]byte), s.cells}
	s.cells = op.cells
	s.boundsValid = false
	s.invalidateConditions()
	w.file.Pkg.Store(s.part, op.part)
	w.file.Sheet.Delete(s.part)
	w.calc.graph = nil
	w.changed(Change{Sheet: s.name, Rng: rectangle(0, 0, MaxRows-1, MaxCols-1)})
	return inverse, nil
}

func (w *Workbook) CanUndo() bool { return len(w.history.undo) != 0 }
func (w *Workbook) CanRedo() bool { return len(w.history.redo) != 0 }
