package sheet

import (
	"maps"
	"slices"
	"strings"

	"onepage-office/internal/core/i18n"
)

func (s *Sheet) FindRecord(region Range, col, from, direction int, text string) int {
	top, left, bottom, right := region.Limits()
	if top >= bottom || col < left || col > right || (direction != 1 && direction != -1) {
		return -1
	}
	text = strings.ToLower(strings.TrimSpace(text))
	row := from
	for range bottom - top {
		row += direction
		if row <= top {
			row = bottom
		} else if row > bottom {
			row = top + 1
		}
		if strings.Contains(strings.ToLower(valueText(s.Cell(row, col).Value)), text) {
			return row
		}
	}
	return -1
}

type SetDataRecord struct {
	Sheet  string
	Row    int
	Fields map[int]Cell
}

func (op SetDataRecord) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	edits := cellEdits{sheet: s.name}
	for _, col := range slices.Sorted(maps.Keys(op.Fields)) {
		at := Ref{Row: op.Row, Col: col}
		if !at.Valid() {
			return nil, i18n.Error("sheet.m6.invalidRange")
		}
		cell := op.Fields[col]
		if s.Protected() && w.Style(s.Cell(at.Row, at.Col).StyleID).Locked {
			return nil, i18n.Error("sheet.m6.protected")
		}
		if err := w.ValidateInput(s.name, at, cell); err != nil {
			return nil, err
		}
		edits.edits = append(edits.edits, cellEdit{at.Row, at.Col, cell})
	}
	return edits.Apply(w)
}
