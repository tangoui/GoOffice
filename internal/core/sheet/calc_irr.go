package sheet

import (
	"math"
	"strings"

	"github.com/xuri/efp"
)

// calcExactIRR handles an IRR guess that already solves the cash flows.
// Excelize's bracketing loop requires opposite signs, so it can step past a
// root at either endpoint and return a large, incorrect rate.
func (w *Workbook) calcExactIRR(ref Ref, expression string, calculated map[Ref]Value) (Value, bool) {
	if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(expression)), "IRR(") {
		return Value{}, false
	}
	node := parseArrayFormula(expression)
	if node == nil || node.token.TType != efp.TokenTypeFunction || arrayName(node.token.TValue) != "IRR" || len(node.args) < 1 || len(node.args) > 2 {
		return Value{}, false
	}
	eval := arrayEval{reference: func(text string, _ bool) arrayValue {
		region, err := ParseRange(text)
		if err != nil {
			return arrayError("#NAME?")
		}
		sheetName := region.Start.Sheet
		if sheetName == "" {
			sheetName = ref.Sheet
		}
		ws := w.Sheet(sheetName)
		if ws == nil {
			return arrayError("#REF!")
		}
		top, left, bottom, right := region.Limits()
		return makeArray(bottom-top+1, right-left+1, func(row, col int) Value {
			cell := Ref{Sheet: ws.Name(), Row: top + row, Col: left + col}
			if value, ok := calculated[cell]; ok {
				return value
			}
			return ws.Cell(cell.Row, cell.Col).Value
		})
	}}
	cashFlows := eval.evaluate(node.args[0])
	rate := .1
	if len(node.args) == 2 {
		guess, ok := arrayNumeric(eval.evaluate(node.args[1]).scalar())
		if !ok {
			return Value{}, false
		}
		rate = guess
	}
	for _, candidate := range []float64{rate, 0} {
		if exactIRRRoot(cashFlows.values, candidate) {
			return Value{Kind: Number, Num: candidate}, true
		}
	}
	return Value{}, false
}

func exactIRRRoot(cashFlows []Value, rate float64) bool {
	if rate <= -1 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return false
	}
	var npv, magnitude float64
	discount := 1.0
	positive, negative := false, false
	for _, cash := range cashFlows {
		if cash.Kind == Error {
			return false
		}
		if cash.Kind != Number {
			continue
		}
		positive = positive || cash.Num > 0
		negative = negative || cash.Num < 0
		present := cash.Num * discount
		npv += present
		magnitude += math.Abs(present)
		discount /= 1 + rate
	}
	return positive && negative && magnitude > 0 && !math.IsInf(magnitude, 0) &&
		math.Abs(npv) <= 1e-12*magnitude
}
