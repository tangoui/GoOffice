package sheet

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet/formula"
)

type CreateNamesFromSelection struct {
	Sheet                    string
	Range                    Range
	Top, Bottom, Left, Right bool
}

func (op CreateNamesFromSelection) Apply(w *Workbook) (Op, error) {
	ws, region, err := w.dataSource(DataSource{op.Sheet, op.Range})
	if err != nil {
		return nil, err
	}
	top, left, bottom, right := region.Limits()
	var defs []excelize.DefinedName
	used := make(map[string]bool)
	for _, d := range w.DefinedNames() {
		if d.Scope == "Workbook" {
			used[strings.ToLower(d.Name)] = true
		}
	}
	add := func(row, col int, region Range) error {
		title := strings.TrimSpace(valueText(ws.Cell(row, col).Value))
		if title == "" {
			return nil
		}
		name := selectionName(title)
		key := strings.ToLower(name)
		if used[key] {
			return fmt.Errorf("%s", i18n.T("sheet.parity.nameExists", "name", name))
		}
		used[key] = true
		start, end := region.Start, region.End
		start.Sheet, start.AbsCol, start.AbsRow = ws.name, true, true
		end.AbsCol, end.AbsRow = true, true
		defs = append(defs, excelize.DefinedName{Name: name, RefersTo: FormatRef(start) + ":" + FormatRef(end)})
		return nil
	}
	bodyTop, bodyLeft, bodyBottom, bodyRight := top, left, bottom, right
	if op.Top {
		bodyTop++
	}
	if op.Bottom {
		bodyBottom--
	}
	if op.Left {
		bodyLeft++
	}
	if op.Right {
		bodyRight--
	}
	if bodyTop > bodyBottom || bodyLeft > bodyRight {
		return nil, i18n.Error("sheet.m6.invalidRange")
	}
	for col := bodyLeft; col <= bodyRight; col++ {
		r := rectangle(bodyTop, col, bodyBottom, col)
		if op.Top {
			if err := add(top, col, r); err != nil {
				return nil, err
			}
		}
		if op.Bottom {
			if err := add(bottom, col, r); err != nil {
				return nil, err
			}
		}
	}
	for row := bodyTop; row <= bodyBottom; row++ {
		r := rectangle(row, bodyLeft, row, bodyRight)
		if op.Left {
			if err := add(row, left, r); err != nil {
				return nil, err
			}
		}
		if op.Right {
			if err := add(row, right, r); err != nil {
				return nil, err
			}
		}
	}
	if len(defs) == 0 {
		return nil, i18n.Error("sheet.parity.noNameLabels")
	}
	return w.reshape(Change{Sheet: ws.name, Structural: true}, [2]string{}, func() error {
		for _, d := range defs {
			if err := w.file.SetDefinedName(&d); err != nil {
				return err
			}
		}
		return nil
	})
}

func selectionName(label string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' {
			return r
		}
		return '_'
	}, label)
	leading, _ := utf8.DecodeRuneInString(name)
	if _, err := ParseRef(name); err == nil || !unicode.IsLetter(leading) && leading != '_' ||
		strings.EqualFold(name, "R") || strings.EqualFold(name, "C") || builtInName(name) {
		name = "_" + name
	}
	runes := []rune(name)
	return string(runes[:min(len(runes), 255)])
}

type FormulaInput struct {
	Address string
	Value   *Value
}

type FormulaEvaluation struct {
	Cell   Cell
	Inputs []FormulaInput
}

func (w *Workbook) EvaluateFormula(name string, at Ref) (FormulaEvaluation, error) {
	ws, err := w.requireSheet(name)
	if err != nil {
		return FormulaEvaluation{}, err
	}
	if !validScenarioRef(ws, at) {
		return FormulaEvaluation{}, i18n.Error("sheet.m6.invalidRange")
	}
	cell := ws.Cell(at.Row, at.Col)
	if cell.Formula == "" {
		return FormulaEvaluation{}, i18n.Error("sheet.parity.selectFormula")
	}
	value, calcErr := w.file.CalcCellValue(ws.name, FormatRef(Ref{Row: at.Row, Col: at.Col}), excelize.Options{RawCellValue: true})
	cell.Value = calcValue(value, calcErr, cell.Formula)
	evaluation := FormulaEvaluation{Cell: cell}
	for _, token := range formula.Refs(cell.Formula) {
		item := FormulaInput{Address: token.Text}
		ref := token.Ref.Start
		if ref == token.Ref.End {
			source := ws
			if ref.Sheet != "" {
				source = w.Sheet(ref.Sheet)
			}
			if source != nil {
				dependency := source.Cell(ref.Row, ref.Col)
				v := dependency.Value
				if dependency.Formula != "" {
					text, err := w.file.CalcCellValue(source.name, FormatRef(Ref{Row: ref.Row, Col: ref.Col}), excelize.Options{RawCellValue: true})
					v = calcValue(text, err, dependency.Formula)
				}
				item.Value = &v
			}
		}
		evaluation.Inputs = append(evaluation.Inputs, item)
	}
	return evaluation, nil
}

func (s *Sheet) FormulaErrors() []Ref {
	rows, cols := s.Bounds()
	if rows == 0 || cols == 0 {
		return nil
	}
	var refs []Ref
	s.Iter(rectangle(0, 0, rows-1, cols-1), func(row, col int, cell Cell) bool {
		if cell.Formula != "" && cell.Value.Kind == Error {
			refs = append(refs, Ref{Row: row, Col: col})
		}
		return true
	})
	return refs
}
