package sheet

import (
	"image"
	"slices"
	"sort"
	"sync"
)

// ValueKind identifies the active field of Value.
type ValueKind uint8

const (
	Empty ValueKind = iota
	Number
	String
	Bool
	Error
)

// Value is a cell's literal or calculated value. Error values use Excel text.
type Value struct {
	Kind ValueKind
	Num  float64
	Str  string
	Bool bool
}

// Cell contains a literal or a formula and its cached value.
type Cell struct {
	Value   Value
	Formula string // Formula text without the leading equals sign.
	StyleID int
}

// Sheet is a worksheet. Its methods follow the concurrency rules of Workbook.
type Sheet struct {
	background                        image.Image
	print                             PrintSettings
	filterHidden                      map[int]bool
	rowOutline, colOutline            outlineAxis
	part                              string
	tabColor                          string
	protected                         bool
	hasTableParts                     bool
	filter                            *sheetFilter
	conditions                        []condition
	guard                             *sync.RWMutex
	name                              string
	cells                             map[int]cellRow
	boundsRows, boundsCols            int
	boundsValid                       bool
	colWidths                         map[int]float64
	rowHeights                        map[int]float64
	hiddenRows                        map[int]bool
	hiddenCols                        map[int]bool
	merges                            []Range
	sparklines                        []Sparkline
	spill                             map[int]map[int]Value
	spillAreas                        map[Ref]Range
	frozenRows                        int
	frozenCols                        int
	defaultColWidth, defaultRowHeight float64
}

func newSheet(name string) *Sheet {
	return &Sheet{
		guard: &sync.RWMutex{}, name: name, cells: make(map[int]cellRow), boundsValid: true,
		print: PrintSettings{Margins: PrintMargins{Left: .7, Right: .7, Top: .75, Bottom: .75}},
	}
}

// Name returns the worksheet name.
func (s *Sheet) Name() string { return s.name }

func (s *Sheet) Protected() bool { return s.protected }

// Cell returns a copy of the cell at zero-based coordinates.
func (s *Sheet) Cell(r, c int) Cell {
	s.guard.RLock()
	defer s.guard.RUnlock()
	cell := s.cells[r].get(c)
	if value, exists := s.spill[r][c]; exists && cell.Value.Kind == Empty && cell.Formula == "" {
		cell.Value = value
	}
	return cell
}

// Bounds returns the extent of stored cells, including cells with style only.
func (s *Sheet) Bounds() (rows, cols int) {
	s.guard.RLock()
	rows, cols, valid := s.boundsRows, s.boundsCols, s.boundsValid
	s.guard.RUnlock()
	if valid {
		return rows, cols
	}
	s.guard.Lock()
	defer s.guard.Unlock()
	if s.boundsValid {
		return s.boundsRows, s.boundsCols
	}
	rows, cols = 0, 0
	for r, row := range s.cells {
		rows = max(rows, r+1)
		for c := range row.each {
			cols = max(cols, c+1)
		}
	}
	for r, row := range s.spill {
		rows = max(rows, r+1)
		for c := range row {
			cols = max(cols, c+1)
		}
	}
	s.boundsRows, s.boundsCols, s.boundsValid = rows, cols, true
	return rows, cols
}

func (s *Sheet) extendBounds(row, col int) {
	s.boundsRows = max(s.boundsRows, row+1)
	s.boundsCols = max(s.boundsCols, col+1)
}

// ColWidth returns a column width in characters.
func (s *Sheet) ColWidth(c int) float64 {
	if width, ok := s.StoredColWidth(c); ok {
		return width
	}
	return s.DefaultColumnWidth()
}

func (s *Sheet) DefaultColumnWidth() float64 {
	if s.defaultColWidth > 0 {
		return s.defaultColWidth
	}
	return 8.43
}

// StoredColWidth reports the width recorded for a column or for the worksheet.
func (s *Sheet) StoredColWidth(c int) (float64, bool) {
	if width, ok := s.colWidths[c]; ok {
		return width, true
	}
	return s.defaultColWidth, s.defaultColWidth > 0
}

// RowHeight returns a row height in points.
func (s *Sheet) RowHeight(r int) float64 {
	if height, ok := s.StoredRowHeight(r); ok {
		return height
	}
	return 15
}

// StoredRowHeight reports the height recorded for a row or for the worksheet.
func (s *Sheet) StoredRowHeight(r int) (float64, bool) {
	if height, ok := s.rowHeights[r]; ok {
		return height, true
	}
	return s.defaultRowHeight, s.defaultRowHeight > 0
}

// Hidden reports whether a row or column is manually hidden.
func (s *Sheet) Hidden(isRow bool, i int) bool {
	if isRow {
		return s.hiddenRows[i]
	}
	return s.hiddenCols[i]
}

// Merges returns a copy of the merged rectangles.
func (s *Sheet) Merges() []Range { return slices.Clone(s.merges) }

// AppendMerges appends the merged rectangles to dst.
func (s *Sheet) AppendMerges(dst []Range) []Range { return append(dst, s.merges...) }

// Freeze returns the number of frozen rows and columns.
func (s *Sheet) Freeze() (rows, cols int) { return s.frozenRows, s.frozenCols }

// Iter visits cells with values or formulas in row-major order.
// Iter stops when fn returns false. The callback must not edit the workbook.
func (s *Sheet) Iter(rng Range, fn func(r, c int, cell Cell) bool) {
	s.iter(rng, false, fn)
}

// IterStyled also visits cells that only have display formatting.
func (s *Sheet) IterStyled(rng Range, fn func(r, c int, cell Cell) bool) {
	s.iter(rng, true, fn)
}

func (s *Sheet) iter(rng Range, styles bool, fn func(r, c int, cell Cell) bool) {
	top, left, bottom, right := rng.Limits()
	var rowScratch, colScratch [64]int
	top, left, bottom, right = max(0, top), max(0, left), min(MaxRows-1, bottom), min(MaxCols-1, right)
	s.guard.RLock()
	spill := s.spill
	rows := keysBetween(rowScratch[:0], s.cells, top, bottom)
	if len(spill) != 0 {
		rows = append(rows, keysBetween(nil, spill, top, bottom)...)
		sort.Ints(rows)
		rows = slices.Compact(rows)
	}
	s.guard.RUnlock()
	for _, r := range rows {
		s.guard.RLock()
		row := s.cells[r]
		cols := row.columns(colScratch[:0], left, right)
		if len(spill[r]) != 0 {
			cols = append(cols, keysBetween(nil, spill[r], left, right)...)
			sort.Ints(cols)
			cols = slices.Compact(cols)
		}
		s.guard.RUnlock()
		for _, c := range cols {
			cell := s.Cell(r, c)
			if (cell.Value.Kind != Empty || cell.Formula != "" || styles && cell.StyleID != 0) && !fn(r, c, cell) {
				return
			}
		}
	}
}

func keysBetween[V any](keys []int, items map[int]V, first, last int) []int {
	if first > last {
		return nil
	}
	if last-first+1 <= len(items) {
		for i := first; i <= last; i++ {
			if _, ok := items[i]; ok {
				keys = append(keys, i)
			}
		}
	} else {
		for i := range items {
			if i >= first && i <= last {
				keys = append(keys, i)
			}
		}
		sort.Ints(keys)
	}
	return keys
}

func (s *Sheet) setCell(r, c int, cell Cell) {
	s.invalidateConditions()
	row := s.cells[r]
	if cell == (Cell{}) {
		if row.get(c) != (Cell{}) && (r+1 == s.boundsRows || c+1 == s.boundsCols) {
			s.boundsValid = false
		}
		row.remove(c)
		if row.empty() {
			delete(s.cells, r)
		} else {
			s.cells[r] = row
		}
		return
	}
	row.put(c, cell)
	s.cells[r] = row
	s.extendBounds(r, c)
}

func (s *Sheet) setCalculatedValue(ref Ref, value Value) {
	row := s.cells[ref.Row]
	cell := row.get(ref.Col)
	cell.Value = value
	row.put(ref.Col, cell)
	s.cells[ref.Row] = row
}

func (s *Sheet) invalidateConditions() {
	for i := range s.conditions {
		s.conditions[i].stats = nil
	}
}
