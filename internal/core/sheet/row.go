package sheet

import (
	"maps"
	"slices"
	"sort"
)

const narrowRowLimit = 8

type indexedCell struct {
	col  int
	cell Cell
}

// Narrow worksheets commonly have only a few cells on each row.
type cellRow struct {
	small []indexedCell
	wide  map[int]Cell
	xml   []byte // validated, immutable rows from the original worksheet part
}

func newCellRow(capacity int) cellRow {
	if capacity > narrowRowLimit {
		return cellRow{wide: make(map[int]Cell, capacity)}
	}
	return cellRow{small: make([]indexedCell, 0, capacity)}
}

func (r cellRow) get(col int) Cell {
	for raw := r.xml; len(raw) != 0; {
		cell, tail, _ := cutPlainCell(raw)
		if cell.ref.Col == col {
			return cell.cell()
		}
		if cell.ref.Col > col {
			break
		}
		raw = tail
	}
	if r.wide != nil {
		return r.wide[col]
	}
	for _, item := range r.small {
		if item.col == col {
			return item.cell
		}
	}
	return Cell{}
}

func (r *cellRow) put(col int, cell Cell) {
	r.materialize()
	if r.wide != nil {
		r.wide[col] = cell
		return
	}
	for i, item := range r.small {
		if item.col == col {
			r.small[i].cell = cell
			return
		}
	}
	if len(r.small) == narrowRowLimit {
		r.wide = make(map[int]Cell, narrowRowLimit+1)
		for _, item := range r.small {
			r.wide[item.col] = item.cell
		}
		r.small = nil
		r.wide[col] = cell
		return
	}
	r.small = append(r.small, indexedCell{col, cell})
}

func (r *cellRow) remove(col int) {
	r.materialize()
	if r.wide != nil {
		delete(r.wide, col)
		return
	}
	for i, item := range r.small {
		if item.col == col {
			r.small = slices.Delete(r.small, i, i+1)
			return
		}
	}
}

func (r cellRow) empty() bool { return len(r.wide) == 0 && len(r.small) == 0 && len(r.xml) == 0 }

func (r *cellRow) materialize() {
	if len(r.xml) == 0 {
		return
	}
	for col, cell := range r.each {
		r.small = append(r.small, indexedCell{col, cell})
	}
	r.xml = nil
}

func (r cellRow) each(yield func(int, Cell) bool) {
	for raw := r.xml; len(raw) != 0; {
		cell, tail, _ := cutPlainCell(raw)
		if !yield(cell.ref.Col, cell.cell()) {
			return
		}
		raw = tail
	}
	if r.wide != nil {
		for col, cell := range r.wide {
			if !yield(col, cell) {
				return
			}
		}
		return
	}
	for _, item := range r.small {
		if !yield(item.col, item.cell) {
			return
		}
	}
}

func (r cellRow) columns(out []int, first, last int) []int {
	if len(r.xml) != 0 {
		for raw := r.xml; len(raw) != 0; {
			cell, tail, _ := cutPlainCell(raw)
			if cell.ref.Col > last {
				break
			}
			if cell.ref.Col >= first {
				out = append(out, cell.ref.Col)
			}
			raw = tail
		}
		return out
	}
	if r.wide != nil {
		return keysBetween(out, r.wide, first, last)
	}
	for _, cell := range r.small {
		if cell.col >= first && cell.col <= last {
			out = append(out, cell.col)
		}
	}
	sort.Ints(out)
	return out
}

func (r cellRow) clone() cellRow {
	return cellRow{small: slices.Clone(r.small), wide: maps.Clone(r.wide), xml: r.xml}
}
