package sheet

import (
	"strings"

	"onepage-office/internal/core/i18n"
)

type FillBlankCells struct {
	Sheet  string
	Range  Range
	Value  Cell
	NumFmt *string
}

func (op FillBlankCells) Apply(w *Workbook) (Op, error) {
	return w.fillTransform(op.Sheet, op.Range, op.NumFmt, func(cell Cell, _ int, _ int) (Cell, bool) {
		if cell.Formula != "" || cell.Value.Kind != Empty {
			return cell, false
		}
		result := op.Value
		result.StyleID = cell.StyleID
		return result, true
	})
}

type InsertCellText struct {
	Sheet    string
	Range    Range
	Text     string
	Position int // Zero inserts before the first character; -1 appends.
}

func (op InsertCellText) Apply(w *Workbook) (Op, error) {
	if op.Position < -1 {
		return nil, i18n.Error("sheet.dropdown.invalidTextPosition")
	}
	return w.fillTransform(op.Sheet, op.Range, nil, func(cell Cell, _ int, _ int) (Cell, bool) {
		if cell.Formula != "" || cell.Value.Kind == Empty || cell.Value.Kind == Error || op.Text == "" {
			return cell, false
		}
		value := valueText(cell.Value)
		runes := []rune(value)
		at := min(op.Position, len(runes))
		if at < 0 {
			at = len(runes)
		}
		cell.Value = Value{Kind: String, Str: string(runes[:at]) + op.Text + string(runes[at:])}
		return cell, true
	})
}

type FillDates struct {
	Sheet string
	Range Range
	Start string
	Step  int
	ByRow bool
}

func (op FillDates) Apply(w *Workbook) (Op, error) {
	start, ok := w.validationSerial("date", strings.TrimSpace(op.Start))
	if !ok || start < 0 || start > 2_958_465 || op.Step < -2_958_465 || op.Step > 2_958_465 {
		return nil, i18n.Error("sheet.m6.invalidTextDate")
	}
	ws, region, err := w.dataSource(DataSource{op.Sheet, op.Range})
	if err != nil {
		return nil, err
	}
	length := region.End.Row - region.Start.Row
	if op.ByRow {
		length = region.End.Col - region.Start.Col
	}
	end := start + float64(length)*float64(op.Step)
	if end < 0 || end > 2_958_465 {
		return nil, i18n.Error("sheet.m6.invalidTextDate")
	}
	return w.reshape(Change{Sheet: ws.name, Rng: region}, [2]string{}, func() error {
		_, err := w.fillTransform(ws.name, region, nil, func(cell Cell, row, col int) (Cell, bool) {
			offset := row - region.Start.Row
			if op.ByRow {
				offset = col - region.Start.Col
			}
			cell.Value, cell.Formula = Value{Kind: Number, Num: start + float64(offset)*float64(op.Step)}, ""
			return cell, true
		})
		if err != nil {
			return err
		}
		format := "yyyy-mm-dd"
		_, err = (SetStyle{Sheet: ws.name, Rng: region, Patch: StylePatch{NumFmt: &format}}).Apply(w)
		return err
	})
}

type FillAcrossSheets struct {
	Sheet, Target string
	Range         Range
}

func (op FillAcrossSheets) Apply(w *Workbook) (Op, error) {
	source, region, err := w.dataSource(DataSource{op.Sheet, op.Range})
	if err != nil {
		return nil, err
	}
	target, err := w.requireSheet(op.Target)
	if err != nil {
		return nil, err
	}
	if source == target {
		return nil, nil
	}
	return w.fillTransform(target.name, region, nil, func(_ Cell, row, col int) (Cell, bool) {
		return source.Cell(row, col), true
	})
}

func (w *Workbook) fillTransform(name string, area Range, numberFormat *string, transform func(Cell, int, int) (Cell, bool)) (Op, error) {
	ws, region, err := w.dataSource(DataSource{name, area})
	if err != nil {
		return nil, err
	}
	for _, merge := range ws.Merges() {
		if pivotOverlaps(region, merge) {
			return nil, i18n.Error("sheet.data.thisOperationRequiresMergedCellsOfTheSame")
		}
	}
	edits := cellEdits{sheet: ws.name}
	formats := make(map[int]int)
	for row := region.Start.Row; row <= region.End.Row; row++ {
		for col := region.Start.Col; col <= region.End.Col; col++ {
			prior := ws.Cell(row, col)
			cell, changed := transform(prior, row, col)
			if !changed {
				continue
			}
			if numberFormat != nil {
				id, known := formats[cell.StyleID]
				if !known {
					style, err := w.file.GetStyle(cell.StyleID)
					if err != nil {
						return nil, err
					}
					StylePatch{NumFmt: numberFormat}.apply(style)
					id, err = w.file.NewStyle(style)
					if err != nil {
						return nil, err
					}
					formats[cell.StyleID] = id
				}
				cell.StyleID = id
			}
			if cell == prior {
				continue
			}
			if ws.Protected() && w.Style(prior.StyleID).Locked {
				return nil, i18n.Error("sheet.m6.protected")
			}
			if err := w.ValidateInput(ws.name, Ref{Row: row, Col: col}, cell); err != nil {
				return nil, err
			}
			edits.edits = append(edits.edits, cellEdit{row, col, cell})
		}
	}
	return edits.Apply(w)
}
