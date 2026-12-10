package sheet

import (
	"errors"
	"math"

	"onepage-office/internal/core/i18n"
)

// DataSource identifies a rectangular area in this workbook.
type DataSource struct {
	Sheet string
	Range Range
}

// CompareData matches the first column of Source against the values in Reference.
// It marks the matching key cells, or extracts complete rows to ResultSheet.
type CompareData struct {
	Sheet, ReferenceSheet, ResultSheet string
	Source, Reference                  Range
	Duplicates                         bool
}

func (op CompareData) Apply(w *Workbook) (Op, error) {
	source, region, err := w.dataSource(DataSource{op.Sheet, op.Source})
	if err != nil {
		return nil, err
	}
	reference, refRegion, err := w.dataSource(DataSource{op.ReferenceSheet, op.Reference})
	if err != nil {
		return nil, err
	}
	if source.Protected() && op.ResultSheet == "" {
		return nil, i18n.Error("sheet.m6.protected")
	}
	keys := make(map[Value]bool)
	reference.Iter(refRegion, func(_, _ int, cell Cell) bool {
		if cell.Value.Kind != Empty {
			keys[comparisonKey(cell.Value)] = true
		}
		return true
	})

	top, left, bottom, right := region.Limits()
	var rows [][]Cell
	edits := cellEdits{sheet: source.name}
	marks := make(map[int]int)
	fill := "FFF2CC"
	if op.Duplicates {
		fill = "FFC7CE"
	}
	for row := top; row <= bottom; row++ {
		cell := source.Cell(row, left)
		if cell.Value.Kind == Empty || keys[comparisonKey(cell.Value)] != op.Duplicates {
			continue
		}
		if op.ResultSheet != "" {
			cells := make([]Cell, right-left+1)
			for col := left; col <= right; col++ {
				cell := source.Cell(row, col)
				cell.Formula = ""
				cells[col-left] = cell
			}
			rows = append(rows, cells)
			continue
		}
		id, found := marks[cell.StyleID]
		if !found {
			style, err := w.file.GetStyle(cell.StyleID)
			if err != nil {
				return nil, err
			}
			StylePatch{Fill: &fill}.apply(style)
			id, err = w.file.NewStyle(style)
			if err != nil {
				return nil, err
			}
			marks[cell.StyleID] = id
		}
		cell.StyleID = id
		edits.edits = append(edits.edits, cellEdit{row, left, cell})
	}
	if op.ResultSheet == "" {
		return edits.Apply(w)
	}

	undoSheet, err := (AddSheet{Name: op.ResultSheet}).Apply(w)
	if err != nil {
		return nil, err
	}
	if _, err := (SetCells{Sheet: op.ResultSheet, Cells: rows}).Apply(w); err != nil {
		_, rollback := undoSheet.Apply(w)
		return nil, errors.Join(err, rollback)
	}
	return undoSheet, nil
}

func (w *Workbook) dataSource(src DataSource) (*Sheet, Range, error) {
	name := src.Sheet
	if src.Range.Start.Sheet != "" {
		name = src.Range.Start.Sheet
	}
	ws, err := w.requireSheet(name)
	if err != nil {
		return nil, Range{}, err
	}
	region, err := localRange(src.Range, ws)
	if err != nil {
		return nil, Range{}, err
	}
	top, left, bottom, right := region.Limits()
	if right-left+1 > maxArrayCells/(bottom-top+1) {
		return nil, Range{}, i18n.Error("sheet.parity.rangeTooLarge")
	}
	return ws, region, nil
}

type ConsolidateData struct {
	Sheet, Function       string
	At                    Ref
	Sources               []DataSource
	TopLabels, LeftLabels bool
}

type consolidationTotal struct {
	pivotTotal
	low, high float64
}

func (t *consolidationTotal) add(v Value) {
	if v.Kind == Number {
		if t.numbers == 0 {
			t.low, t.high = v.Num, v.Num
		} else {
			t.low, t.high = min(t.low, v.Num), max(t.high, v.Num)
		}
	}
	t.pivotTotal.add(v)
}

func (t consolidationTotal) value(function string) Cell {
	var result float64
	switch function {
	case "count":
		result = float64(t.nonempty)
	case "average":
		if t.numbers == 0 {
			return Cell{}
		}
		result = t.sum / float64(t.numbers)
	case "min":
		result = t.low
	case "max":
		result = t.high
	default:
		result = t.sum
	}
	if math.IsNaN(result) || math.IsInf(result, 0) {
		return Cell{Value: Value{Kind: Error, Str: "#NUM!"}}
	}
	return Cell{Value: Value{Kind: Number, Num: result}}
}

func (op ConsolidateData) Apply(w *Workbook) (Op, error) {
	target, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if target.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	if len(op.Sources) == 0 || !validScenarioRef(target, op.At) {
		return nil, i18n.Error("sheet.m6.invalidRange")
	}
	switch op.Function {
	case "sum", "count", "average", "min", "max":
	default:
		return nil, i18n.Error("sheet.m6.invalidRange")
	}
	rows := pivotLabels{keys: make(map[Value]int)}
	cols := pivotLabels{keys: make(map[Value]int)}
	totals := make(map[[2]int]consolidationTotal)
	height, width := 0, 0
	headerRows, headerCols := 0, 0
	if op.TopLabels {
		headerRows = 1
	}
	if op.LeftLabels {
		headerCols = 1
	}
	for _, src := range op.Sources {
		ws, region, err := w.dataSource(src)
		if err != nil {
			return nil, err
		}
		top, left, bottom, right := region.Limits()
		if top+headerRows > bottom || left+headerCols > right {
			return nil, i18n.Error("sheet.m6.invalidRange")
		}
		rowIDs, colIDs := make([]int, bottom-top+1-headerRows), make([]int, right-left+1-headerCols)
		for i := range rowIDs {
			rowIDs[i] = i
			if op.LeftLabels {
				rowIDs[i] = rows.index(ws.Cell(top+headerRows+i, left).Value)
			}
			height = max(height, rowIDs[i]+1)
		}
		for i := range colIDs {
			colIDs[i] = i
			if op.TopLabels {
				colIDs[i] = cols.index(ws.Cell(top, left+headerCols+i).Value)
			}
			width = max(width, colIDs[i]+1)
		}
		if op.At.Row+height+headerRows > MaxRows || op.At.Col+width+headerCols > MaxCols ||
			width+headerCols > maxArrayCells/(height+headerRows) {
			return nil, i18n.Error("sheet.parity.rangeTooLarge")
		}
		for r, row := range rowIDs {
			for c, col := range colIDs {
				key := [2]int{row, col}
				total := totals[key]
				total.add(ws.Cell(top+headerRows+r, left+headerCols+c).Value)
				totals[key] = total
			}
		}
	}
	result := make([][]Cell, height+headerRows)
	for r := range result {
		result[r] = make([]Cell, width+headerCols)
		for c := range result[r] {
			result[r][c].StyleID = target.Cell(op.At.Row+r, op.At.Col+c).StyleID
		}
	}
	for i, v := range rows.values {
		result[i+headerRows][0].Value = v
	}
	for i, v := range cols.values {
		result[0][i+headerCols].Value = v
	}
	for key, total := range totals {
		result[key[0]+headerRows][key[1]+headerCols].Value = total.value(op.Function).Value
	}
	return (SetCells{Sheet: target.name, At: op.At, Cells: result}).Apply(w)
}
