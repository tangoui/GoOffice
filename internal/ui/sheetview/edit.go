package sheetview

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/sheet/formula"
)

// EditText returns the text shown in the cell and formula editors.
func EditText(cell sheet.Cell, replacement *string) string {
	if replacement != nil {
		return *replacement
	}
	if cell.Formula != "" {
		return "=" + cell.Formula
	}
	switch v := cell.Value; v.Kind {
	case sheet.Number:
		return strconv.FormatFloat(v.Num, 'f', -1, 64)
	case sheet.Bool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	case sheet.String, sheet.Error:
		return v.Str
	}
	return ""
}

// ParseEntry keeps the original style and interprets formulas and literals.
func ParseEntry(value string, original sheet.Cell) (sheet.Cell, *string) {
	cell := sheet.Cell{StyleID: original.StyleID}
	trimmed := strings.TrimSpace(value)
	switch {
	case value == "":
	case strings.HasPrefix(value, "'"):
		cell.Value = sheet.Value{Kind: sheet.String, Str: value[1:]}
	case strings.HasPrefix(value, "=") && len(value) > 1:
		cell.Formula = closeParens(value[1:])
	case strings.EqualFold(trimmed, "TRUE"), strings.EqualFold(trimmed, "FALSE"):
		cell.Value = sheet.Value{Kind: sheet.Bool, Bool: strings.EqualFold(trimmed, "TRUE")}
	default:
		numeric, percent := strings.CutSuffix(trimmed, "%")
		n, err := strconv.ParseFloat(strings.ReplaceAll(numeric, ",", ""), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			cell.Value = sheet.Value{Kind: sheet.String, Str: value}
			break
		}
		cell.Value = sheet.Value{Kind: sheet.Number, Num: n}
		if percent {
			cell.Value.Num /= 100
			format := "0%"
			if _, fraction, ok := strings.Cut(numeric, "."); ok && fraction != "" {
				format = "0." + strings.Repeat("0", min(15, len(fraction))) + "%"
			}
			return cell, &format
		}
	}
	return cell, nil
}

func closeParens(s string) string {
	open := 0
	var quote rune
	for _, r := range s {
		switch {
		case r == quote:
			quote = 0
		case quote != 0:
		case r == '"' || r == '\'':
			quote = r
		case r == '(':
			open++
		case r == ')':
			open--
		}
	}
	if open > 0 && quote == 0 {
		return s + strings.Repeat(")", open)
	}
	return s
}

type ColoredRef struct {
	Start, End int
	Range      sheet.Range
	Color      color.NRGBA
}

var referenceColors = [...]color.NRGBA{
	{R: 0x2b, G: 0x6c, B: 0xf0, A: 255}, {R: 0xe5, G: 0x48, B: 0x4d, A: 255},
	{R: 0x7c, G: 0x5c, B: 0xff, A: 255}, {R: 0x1f, G: 0x9d, B: 0x55, A: 255},
	{R: 0xe8, G: 0x59, B: 0x0c, A: 255}, {R: 0x0e, G: 0xa5, B: 0xa4, A: 255},
	{R: 0xc2, G: 0x41, B: 0x0c, A: 255}, {R: 0xbe, G: 0x18, B: 0x5d, A: 255},
}

func ColoredRefs(value string) []ColoredRef {
	if !strings.HasPrefix(value, "=") {
		return nil
	}
	tokens := formula.Refs(value)
	out := make([]ColoredRef, 0, len(tokens))
	seen := make(map[string]int, len(tokens))
	for _, token := range tokens {
		id := strings.ToUpper(token.Text)
		index, ok := seen[id]
		if !ok {
			index = len(seen)
			seen[id] = index
		}
		out = append(out, ColoredRef{token.Start, token.End, token.Ref, referenceColors[index%len(referenceColors)]})
	}
	return out
}

// ReferenceEdit remembers the last pointed reference so a subsequent move
// replaces it within the same formula.
type ReferenceEdit struct {
	start, end int
	text       string
}

func (p ReferenceEdit) CanInsert(value string, caret int) bool {
	if !strings.HasPrefix(value, "=") || caret <= 0 || caret > len(value) {
		return false
	}
	if p.end == caret && p.text == value {
		return true
	}
	before := strings.TrimRight(value[:caret], " \t")
	return before != "" && strings.ContainsRune("=(,+-*/^&<>:", rune(before[len(before)-1]))
}

func (p *ReferenceEdit) Insert(value string, caret int, editSheet, targetSheet string, rng sheet.Range) (string, int, bool) {
	if !p.CanInsert(value, caret) {
		return value, caret, false
	}
	start := caret
	if p.end == caret && p.text == value {
		start = p.start
	}
	top, left, bottom, right := rng.Limits()
	first, last := sheet.Ref{Row: top, Col: left}, sheet.Ref{Row: bottom, Col: right}
	ref := sheet.FormatRef(first)
	if !strings.EqualFold(editSheet, targetSheet) {
		ref = "'" + strings.ReplaceAll(targetSheet, "'", "''") + "'!" + ref
	}
	if first != last {
		ref += ":" + sheet.FormatRef(last)
	}
	value = value[:start] + ref + value[caret:]
	p.start, p.end, p.text = start, start+len(ref), value
	return value, p.end, true
}

var editorFunctions = formula.Functions()

func FunctionMatches(value string, caret int) (int, []formula.FuncInfo) {
	if !strings.HasPrefix(value, "=") || caret < 1 || caret > len(value) {
		return caret, nil
	}
	start := caret
	for start > 1 && isFunctionByte(value[start-1]) {
		start--
	}
	if start == caret || !isLetter(value[start]) || strings.ContainsRune("!:$", rune(value[start-1])) {
		return start, nil
	}
	name := strings.ToUpper(value[start:caret])
	var matches []formula.FuncInfo
	for _, f := range editorFunctions {
		if strings.HasPrefix(f.Name, name) {
			matches = append(matches, f)
		}
	}
	return start, matches
}

func isLetter(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

func isFunctionByte(b byte) bool {
	return isLetter(b) || b >= '0' && b <= '9' || b == '.'
}

func AcceptFunction(value string, start, caret int, name string) (string, int) {
	return value[:start] + name + "(" + value[caret:], start + len(name) + 1
}

// FunctionAt reports the innermost function open at the caret.
func FunctionAt(value string, caret int) (formula.FuncInfo, int, bool) {
	if !strings.HasPrefix(value, "=") || caret < 1 || caret > len(value) {
		return formula.FuncInfo{}, 0, false
	}
	var stack []struct{ start, arg int }
	var quote byte
	for i := 1; i < caret; i++ {
		b := value[i]
		switch {
		case b == quote:
			quote = 0
		case quote != 0:
		case b == '"' || b == '\'':
			quote = b
		case b == '(':
			stack = append(stack, struct{ start, arg int }{start: i})
		case b == ')' && len(stack) != 0:
			stack = stack[:len(stack)-1]
		case b == ',' && len(stack) != 0:
			stack[len(stack)-1].arg++
		}
	}
	for i := len(stack) - 1; i >= 0; i-- {
		end := stack[i].start
		start := end
		for start > 1 && isFunctionByte(value[start-1]) {
			start--
		}
		for _, f := range editorFunctions {
			if strings.EqualFold(f.Name, value[start:end]) {
				return f, stack[i].arg, true
			}
		}
	}
	return formula.FuncInfo{}, 0, false
}
