package sheet

import (
	"encoding/binary"
	"math"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet/formula"
)

// RemoveDuplicates keeps the first row for each combination of columns and
// compacts the selected rectangle. Columns are absolute, zero-based indexes.
func (w *Workbook) RemoveDuplicates(name string, region Range, columns []int, header bool) (int, error) {
	s, err := w.requireSheet(name)
	if err != nil {
		return 0, err
	}
	region, err = localRange(region, s)
	if err != nil {
		return 0, err
	}
	top, left, bottom, right := region.Limits()
	if header {
		top++
	}
	if len(columns) == 0 {
		return 0, i18n.Error("sheet.m6.chooseColumns")
	}
	for _, col := range columns {
		if col < left || col > right {
			return 0, i18n.Error("sheet.m6.invalidRange")
		}
	}
	if top > bottom {
		return 0, nil
	}
	if s.Protected() {
		return 0, i18n.Error("sheet.m6.protected")
	}
	for _, merge := range s.merges {
		if pivotOverlaps(merge, rectangle(top, left, bottom, right)) {
			return 0, i18n.Error("sheet.m6.mergedRange")
		}
	}
	seen := make(map[string]struct{})
	edits := cellEdits{sheet: s.name}
	key := make([]byte, 0, 32*len(columns))
	dst := top
	for row := top; row <= bottom; row++ {
		key = key[:0]
		for _, col := range columns {
			v := comparisonKey(s.Cell(row, col).Value)
			key = append(key, byte(v.Kind))
			switch v.Kind {
			case Number:
				if v.Num == 0 {
					v.Num = 0
				}
				key = binary.LittleEndian.AppendUint64(key, math.Float64bits(v.Num))
			case Bool:
				flag := byte(0)
				if v.Bool {
					flag = 1
				}
				key = append(key, flag)
			case String, Error:
				key = binary.AppendUvarint(key, uint64(len(v.Str)))
				key = append(key, v.Str...)
			}
		}
		if _, ok := seen[string(key)]; ok {
			continue
		}
		seen[string(key)] = struct{}{}
		if dst != row {
			for col := left; col <= right; col++ {
				cell := s.Cell(row, col)
				cell.Formula = formula.Translate(cell.Formula, dst-row, 0)
				if cell != s.Cell(dst, col) {
					edits.edits = append(edits.edits, cellEdit{dst, col, cell})
				}
			}
		}
		dst++
	}
	removed := bottom + 1 - dst
	for row := dst; row <= bottom; row++ {
		for col := range s.cells[row].each {
			if col >= left && col <= right {
				edits.edits = append(edits.edits, cellEdit{row: row, col: col})
			}
		}
	}
	if err := w.Do(edits); err != nil {
		return 0, err
	}
	return removed, nil
}
