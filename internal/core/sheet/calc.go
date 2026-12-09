package sheet

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/xuri/excelize/v2"

	"gooffice/internal/core/sheet/formula"
)

type calculation struct {
	mu        sync.Mutex
	graph     *formula.Graph
	circular  map[Ref]bool
	evaluated int
	dynamic   []Ref
}

func (w *Workbook) buildGraph(ctx context.Context) error {
	sheetNames := make(map[string]string, len(w.sheets))
	for _, s := range w.sheets {
		sheetNames[strings.ToLower(s.name)] = s.name
	}
	var formulas []formula.Formula
	var dynamic []Ref
	for _, s := range w.sheets {
		for r, row := range s.cells {
			if err := ctx.Err(); err != nil {
				return err
			}
			for c, cell := range row {
				if cell.Formula == "" {
					continue
				}
				f := formula.Formula{Cell: Ref{Sheet: s.name, Row: r, Col: c}}
				if hasDynamicFormula(cell.Formula) {
					dynamic = append(dynamic, f.Cell)
				}
				for _, token := range formula.Refs(cell.Formula) {
					rng := token.Ref
					name := s.name
					if rng.Start.Sheet != "" {
						name = sheetNames[strings.ToLower(rng.Start.Sheet)]
						if name == "" {
							continue
						}
					}
					rng.Start = depKey(rng.Start, name)
					rng.End = depKey(rng.End, name)
					f.Refs = append(f.Refs, rng)
				}
				formulas = append(formulas, f)
			}
		}
	}
	g := formula.NewGraph(formulas)
	circular := g.Cycles()
	if err := ctx.Err(); err != nil {
		return err
	}
	w.calc.graph, w.calc.circular = g, circular
	w.calc.dynamic = dynamic
	return nil
}

func depKey(r Ref, sheet string) Ref { return Ref{Sheet: sheet, Row: r.Row, Col: r.Col} }

// Recalc updates cached values for affected formulas in dependency order. Nil
// dirty recalculates all formulas. The caller may run Recalc in the background
// while reading the sparse model. Do, Undo, Redo, Save and Close must wait for
// Recalc to return. A canceled calculation leaves the model's values intact.
func (w *Workbook) Recalc(ctx context.Context, dirty []Ref) error {
	w.calc.mu.Lock()
	defer w.calc.mu.Unlock()
	w.calc.evaluated = 0
	if err := ctx.Err(); err != nil {
		return err
	}
	if w.calc.graph == nil {
		if err := w.buildGraph(ctx); err != nil {
			return err
		}
	}
	if len(w.calc.dynamic) != 0 {
		return w.recalcDynamic(ctx)
	}
	if dirty != nil {
		keys := make([]Ref, 0, len(dirty))
		for _, ref := range dirty {
			s := w.ActiveSheet()
			if ref.Sheet != "" {
				s = w.Sheet(ref.Sheet)
			}
			if s != nil && ref.Valid() {
				keys = append(keys, depKey(ref, s.name))
			}
		}
		dirty = keys
	}
	g := w.calc.graph
	affected := g.Affected(dirty)
	recalculate := make(map[Ref]bool, len(affected))
	for _, cell := range affected {
		recalculate[cell] = true
	}
	values := make(map[Ref]Value, len(affected))
	blocked := make(map[Ref]bool)
	cycles := slices.Collect(maps.Keys(w.calc.circular))
	if len(cycles) != 0 {
		for _, cell := range g.Affected(cycles) {
			blocked[cell] = true
		}
	}
	var visit func(Ref) error
	visit = func(cell Ref) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, ok := values[cell]; ok || !recalculate[cell] {
			return nil
		}
		if !blocked[cell] {
			for _, dep := range g.Dependencies(cell) {
				if err := visit(dep); err != nil {
					return err
				}
			}
		}
		if blocked[cell] {
			values[cell] = Value{Kind: Error, Str: "#REF!"}
			return nil
		}
		axis := FormatRef(depKey(cell, ""))
		result, err := w.file.CalcCellValue(cell.Sheet, axis, excelize.Options{RawCellValue: true})
		values[cell] = calcValue(result, err, w.Sheet(cell.Sheet).Cell(cell.Row, cell.Col).Formula)
		w.calc.evaluated++
		return nil
	}
	for _, cell := range affected {
		if err := visit(cell); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, sheet := range w.sheets {
		sheet.guard.Lock()
	}
	for ref, value := range values {
		s := w.Sheet(ref.Sheet)
		cell := s.cells[ref.Row][ref.Col]
		cell.Value = value
		s.cells[ref.Row][ref.Col] = cell
	}
	for _, sheet := range w.sheets {
		sheet.spill, sheet.spillAreas = nil, nil
		sheet.invalidateConditions()
		sheet.guard.Unlock()
	}
	return nil
}

func calcValue(text string, err error, expression string) Value {
	for _, code := range []string{"#DIV/0!", "#REF!", "#NAME?", "#VALUE!", "#N/A", "#NUM!", "#NULL!", "#SPILL!", "#CALC!"} {
		if (err == nil && text == code) || (err != nil && (text == code || strings.HasPrefix(err.Error(), code))) {
			return Value{Kind: Error, Str: code}
		}
	}
	if err != nil {
		return Value{Kind: Error, Str: "#VALUE!"}
	}
	// A literal or concatenated string can look like a number.
	expression = strings.TrimSpace(expression)
	if !strings.HasPrefix(expression, "\"") && !strings.Contains(expression, "&") {
		switch text {
		case "TRUE", "FALSE":
			return Value{Kind: Bool, Bool: text == "TRUE"}
		}
		if num, ok := numberValue(text); ok {
			return num
		}
	}
	return Value{Kind: String, Str: text}
}

// CircularRefs returns the cells involved in cycles found at the last Recalc.
func (w *Workbook) CircularRefs() []Ref {
	w.calc.mu.Lock()
	defer w.calc.mu.Unlock()
	out := slices.Collect(maps.Keys(w.calc.circular))
	slices.SortFunc(out, func(a, b Ref) int {
		if n := cmp.Compare(a.Sheet, b.Sheet); n != 0 {
			return n
		}
		if n := cmp.Compare(a.Row, b.Row); n != 0 {
			return n
		}
		return cmp.Compare(a.Col, b.Col)
	})
	return out
}
