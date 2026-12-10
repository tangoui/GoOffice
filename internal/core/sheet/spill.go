package sheet

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/sheet/formula"
)

func (s *Sheet) saveSpillCache(file *excelize.File) error {
	for anchor, region := range s.spillAreas {
		kind, ref := excelize.STCellFormulaTypeArray, advancedRangeText(region)
		expression := replaceSpillRefs(s.cells[anchor.Row].get(anchor.Col).Formula)
		expression = dynamicFunction.ReplaceAllStringFunc(expression, func(match string) string {
			name := strings.ToUpper(strings.TrimSpace(strings.TrimSuffix(match, "(")))
			if name == "TRANSPOSE" {
				return match
			}
			return "_xlfn." + match
		})
		expression = strings.ReplaceAll(expression, "_xlfn._xlfn.", "_xlfn.")
		if err := file.SetCellFormula(s.name, FormatRef(anchor), expression, excelize.FormulaOpts{Type: &kind, Ref: &ref}); err != nil {
			return err
		}
	}
	for r, row := range s.spill {
		for c, value := range row {
			var v any
			switch value.Kind {
			case Number:
				v = value.Num
			case Bool:
				v = value.Bool
			case Error, String:
				v = value.Str
			}
			if err := file.SetCellValue(s.name, FormatRef(Ref{Row: r, Col: c}), v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Workbook) loadSpillCache(ws *Sheet) error {
	for anchor, region := range ws.spillAreas {
		for row := region.Start.Row; row <= region.End.Row; row++ {
			for col := region.Start.Col; col <= region.End.Col; col++ {
				at := Ref{Row: row, Col: col}
				if at == anchor {
					continue
				}
				cell := ws.cells[row].get(col)
				if cell.Formula != "" || cell.Value.Kind == Empty {
					continue
				}
				ws.setSpill(row, col, cell.Value)
				cell.Value = Value{}
				ws.setCell(row, col, cell)
				if err := w.file.SetCellValue(ws.name, FormatRef(at), nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Sheet) setSpill(row, col int, value Value) {
	line := s.spill[row]
	setIndex(&line, col, value)
	setIndex(&s.spill, row, line)
	s.extendBounds(row, col)
}

func (s *Sheet) clearSpill() {
	if len(s.spill) > 0 {
		s.boundsValid = false
	}
	s.spill, s.spillAreas = nil, nil
}

func (w *Workbook) recalcDynamic(ctx context.Context, scope string) error {
	graph := w.calc.graph
	order := graph.Affected(nil)
	slices.SortFunc(order, func(a, b Ref) int {
		if n := cmp.Compare(a.Sheet, b.Sheet); n != 0 {
			return n
		}
		if n := cmp.Compare(a.Row, b.Row); n != 0 {
			return n
		}
		return cmp.Compare(a.Col, b.Col)
	})
	dynamic := make(map[Ref]bool, len(w.calc.dynamic))
	for _, ref := range w.calc.dynamic {
		dynamic[ref] = true
	}
	values := make(map[Ref]arrayValue)
	pending := make(map[Ref]bool)
	spills := make(map[Ref]Value)
	areas := make(map[Ref]Range)
	var visit func(Ref) arrayValue
	visit = func(at Ref) arrayValue {
		if result, ok := values[at]; ok {
			return result
		}
		if ctx.Err() != nil || pending[at] || w.calc.circular[at] {
			return arrayError("#REF!")
		}
		ws := w.Sheet(at.Sheet)
		if ws == nil {
			return arrayError("#REF!")
		}
		cell := ws.cells[at.Row].get(at.Col)
		if cell.Formula == "" {
			if value, ok := spills[at]; ok {
				return scalar(value)
			}
			return scalar(cell.Value)
		}
		pending[at] = true
		defer delete(pending, at)
		reference := func(text string, spill bool) arrayValue {
			region, err := ParseRange(text)
			if err != nil {
				return arrayError("#NAME?")
			}
			name := at.Sheet
			if region.Start.Sheet != "" {
				s := w.Sheet(region.Start.Sheet)
				if s == nil {
					return arrayError("#REF!")
				}
				name = s.name
			}
			top, left, bottom, right := region.Limits()
			if spill {
				result := visit(Ref{Sheet: name, Row: top, Col: left})
				if result.rows > 1 || result.cols > 1 {
					return result
				}
				return arrayError("#REF!")
			}
			return makeArray(bottom-top+1, right-left+1, func(r, c int) Value {
				return visit(Ref{Sheet: name, Row: top + r, Col: left + c}).scalar()
			})
		}
		var result arrayValue
		local := dynamic[at]
		for _, dep := range graph.Dependencies(at) {
			visit(dep)
			local = local || dynamic[dep]
		}
		if !local && len(spills) != 0 {
			for _, token := range formula.Refs(cell.Formula) {
				name := token.Ref.Start.Sheet
				if name == "" {
					name = at.Sheet
				}
				t, l, b, r := token.Ref.Limits()
				for ref := range spills {
					if strings.EqualFold(ref.Sheet, name) && ref.Row >= t && ref.Row <= b && ref.Col >= l && ref.Col <= r {
						local = true
						break
					}
				}
			}
		}
		if local {
			dynamic[at] = true
			eval := arrayEval{reference: reference}
			node := parseArrayFormula(cell.Formula)
			result = arrayError("#VALUE!")
			if node != nil {
				result = eval.evaluate(node)
			}
			if result.lambda != nil {
				result = arrayError("#CALC!")
			}
		} else {
			raw, err := w.file.CalcCellValue(at.Sheet, FormatRef(depKey(at, "")), excelize.Options{RawCellValue: true})
			result = scalar(calcValue(raw, err, cell.Formula))
		}
		if result.rows > 1 || result.cols > 1 {
			last := Ref{Row: at.Row + result.rows - 1, Col: at.Col + result.cols - 1}
			area := rectangle(at.Row, at.Col, last.Row, last.Col)
			blocked := !last.Valid()
			for _, merge := range ws.merges {
				blocked = blocked || pivotOverlaps(area, merge)
			}
			for r := 0; !blocked && r < result.rows; r++ {
				for c := range result.cols {
					if r == 0 && c == 0 {
						continue
					}
					ref := Ref{Sheet: at.Sheet, Row: at.Row + r, Col: at.Col + c}
					dst := ws.cells[ref.Row].get(ref.Col)
					_, occupied := spills[ref]
					if occupied || dst.Formula != "" || dst.Value.Kind != Empty {
						blocked = true
						break
					}
				}
			}
			if blocked {
				result = arrayError("#SPILL!")
			} else {
				areas[at] = area
				for r := range result.rows {
					for c := range result.cols {
						if r != 0 || c != 0 {
							spills[Ref{Sheet: at.Sheet, Row: at.Row + r, Col: at.Col + c}] = result.at(r, c)
						}
					}
				}
			}
		}
		values[at] = result
		w.calc.evaluated++
		return result
	}
	for _, ref := range order {
		if dynamic[ref] {
			visit(ref)
		}
	}
	for _, ref := range order {
		result := visit(ref)
		if w.calc.circular[ref] {
			values[ref] = result
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, ws := range w.sheets {
		ws.guard.Lock()
		if scope == "" || ws.name == scope {
			ws.clearSpill()
		}
	}
	for ref, result := range values {
		if scope == "" || ref.Sheet == scope {
			w.Sheet(ref.Sheet).setCalculatedValue(ref, result.scalar())
		}
	}
	for ref, value := range spills {
		if scope == "" || ref.Sheet == scope {
			w.Sheet(ref.Sheet).setSpill(ref.Row, ref.Col, value)
		}
	}
	for ref, area := range areas {
		if scope == "" || ref.Sheet == scope {
			ws := w.Sheet(ref.Sheet)
			setIndex(&ws.spillAreas, depKey(ref, ""), area)
		}
	}
	for _, ws := range w.sheets {
		if scope == "" || ws.name == scope {
			ws.invalidateConditions()
		}
		ws.guard.Unlock()
	}
	return nil
}
