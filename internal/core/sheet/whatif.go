package sheet

import (
	"bytes"
	"context"
	"math"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

type scenario struct {
	ctx  context.Context
	file *excelize.File
	name string
}

func (w *Workbook) scenario(ctx context.Context, ws *Sheet) (*scenario, error) {
	data, err := w.file.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	file, err := excelize.OpenReader(bytes.NewReader(data.Bytes()))
	if err != nil {
		return nil, err
	}
	return &scenario{ctx, file, ws.name}, nil
}

func (s *scenario) set(ref Ref, value float64) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	return s.file.SetCellFloat(s.name, FormatRef(depKey(ref, "")), value, -1, 64)
}

func (s *scenario) number(ref Ref) (float64, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	axis := FormatRef(depKey(ref, ""))
	result, err := s.file.CalcCellValue(s.name, axis, excelize.Options{RawCellValue: true})
	if err == nil {
		if n, ok := numberValue(result); ok && finite(n.Num) {
			return n.Num, nil
		}
	}
	return 0, i18n.Error("sheet.m6.whatIfNumber")
}

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }

func validScenarioRef(ws *Sheet, ref Ref) bool {
	_, err := localRange(Range{Start: ref, End: ref}, ws)
	return err == nil
}

func scenarioInput(ws *Sheet, ref Ref) bool {
	if !validScenarioRef(ws, ref) {
		return false
	}
	cell := ws.Cell(ref.Row, ref.Col)
	return cell.Formula == "" && (cell.Value.Kind == Number || cell.Value.Kind == Empty)
}

func (w *Workbook) GoalSeek(ctx context.Context, name string, formulaCell, input Ref, goal float64) (float64, error) {
	ws, err := w.requireSheet(name)
	if err != nil {
		return 0, err
	}
	if !scenarioInput(ws, input) || !validScenarioRef(ws, formulaCell) ||
		ws.Cell(formulaCell.Row, formulaCell.Col).Formula == "" || !finite(goal) {
		return 0, i18n.Error("sheet.m6.whatIfInput")
	}
	eval, err := w.scenario(ctx, ws)
	if err != nil {
		return 0, err
	}
	defer eval.file.Close()
	evaluate := func(x float64) (float64, error) {
		if err := eval.set(input, x); err != nil {
			return 0, err
		}
		y, err := eval.number(formulaCell)
		return y - goal, err
	}
	x := ws.Cell(input.Row, input.Col).Value.Num
	tolerance := 1e-10 * max(1, math.Abs(goal))
	for i := 0; i < 75; i++ {
		y, err := evaluate(x)
		if err != nil {
			return 0, err
		}
		if math.Abs(y) <= tolerance {
			return x, nil
		}
		h := 1e-5 * max(1, math.Abs(x))
		next, err := evaluate(x + h)
		if err != nil {
			return 0, err
		}
		slope := (next - y) / h
		if math.Abs(slope) < 1e-12 {
			x += max(1, math.Abs(x)*.1)
			continue
		}
		step := -y / slope
		for j := 0; j < 20; j++ {
			next, err := evaluate(x + step)
			if err == nil && math.Abs(next) < math.Abs(y) {
				break
			}
			step *= .5
		}
		x += step
		if !finite(x) || math.Abs(step) < 1e-12 {
			break
		}
	}
	return 0, i18n.Error("sheet.m6.noSolution")
}

// DataTable evaluates the corner formula for the inputs in the top row and
// left column. A nil axis evaluates just the other dimension.
func (w *Workbook) DataTable(ctx context.Context, name string, area Range, rowInput, colInput *Ref) (SetCells, error) {
	ws, err := w.requireSheet(name)
	if err != nil {
		return SetCells{}, err
	}
	region, err := localRange(area, ws)
	if err != nil {
		return SetCells{}, err
	}
	top, left, bottom, right := region.Limits()
	height, width := bottom-top, right-left
	if rowInput == nil {
		width = 1
	}
	if colInput == nil {
		height = 1
	}
	formula := Ref{Row: top, Col: left}
	if rowInput == nil && colInput == nil || width < 1 || height < 1 ||
		bottom == top || right == left || height*width > 100_000 ||
		ws.Cell(top, left).Formula == "" {
		return SetCells{}, i18n.Error("sheet.m6.whatIfInput")
	}
	for _, input := range []*Ref{rowInput, colInput} {
		if input != nil && (!scenarioInput(ws, *input) || pivotOverlaps(region, Range{Start: *input, End: *input})) {
			return SetCells{}, i18n.Error("sheet.m6.whatIfInput")
		}
	}
	if rowInput != nil && colInput != nil && depKey(*rowInput, "") == depKey(*colInput, "") {
		return SetCells{}, i18n.Error("sheet.m6.whatIfInput")
	}
	eval, err := w.scenario(ctx, ws)
	if err != nil {
		return SetCells{}, err
	}
	defer eval.file.Close()
	op := SetCells{Sheet: ws.name, At: Ref{Row: top + 1, Col: left + 1}, Cells: make([][]Cell, height)}
	set := func(at Ref, v Value) error {
		if v.Kind != Number {
			return i18n.Error("sheet.m6.whatIfNumber")
		}
		return eval.set(at, v.Num)
	}
	for r := range height {
		op.Cells[r] = make([]Cell, width)
		if colInput != nil {
			if err := set(*colInput, ws.Cell(top+r+1, left).Value); err != nil {
				return SetCells{}, err
			}
		}
		for c := range width {
			if rowInput != nil {
				if err := set(*rowInput, ws.Cell(top, left+c+1).Value); err != nil {
					return SetCells{}, err
				}
			}
			n, err := eval.number(formula)
			if err != nil {
				return SetCells{}, err
			}
			op.Cells[r][c] = Cell{Value: Value{Kind: Number, Num: n}, StyleID: ws.Cell(top+r+1, left+c+1).StyleID}
		}
	}
	return op, nil
}
