package sheet

import (
	"onepage-office/internal/core/chinesetype"
	"onepage-office/internal/core/i18n"
)

type ConvertChinese struct {
	Sheet, Mode string
	Ranges      []Range
}

func (op ConvertChinese) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	edits := cellEdits{sheet: ws.name}
	seen := make(map[Ref]bool)
	for _, selected := range op.Ranges {
		region, err := localRange(selected, ws)
		if err != nil {
			return nil, err
		}
		ws.Iter(region, func(row, col int, cell Cell) bool {
			if cell.Formula != "" || cell.Value.Kind != String {
				return true
			}
			at := Ref{Row: row, Col: col}
			if seen[at] {
				return true
			}
			seen[at] = true
			converted, conversionErr := chinesetype.Convert(op.Mode, cell.Value.Str)
			if conversionErr != nil {
				err = conversionErr
				return false
			}
			if converted == cell.Value.Str {
				return true
			}
			if ws.Protected() && w.Style(cell.StyleID).Locked {
				err = i18n.Error("sheet.m6.protected")
				return false
			}
			cell.Value.Str = converted
			edits.edits = append(edits.edits, cellEdit{row, col, cell})
			return true
		})
		if err != nil {
			return nil, err
		}
	}
	for _, edit := range edits.edits {
		if err := w.ValidateInput(ws.name, Ref{Row: edit.row, Col: edit.col}, edit.cell); err != nil {
			return nil, err
		}
	}
	return edits.Apply(w)
}
