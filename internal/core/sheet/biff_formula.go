package sheet

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type biffName struct {
	name   string
	scope  int
	tokens []byte
}

type biffExtern struct{ book, first, last int }

func parseBIFFName(b []byte) biffName {
	if len(b) < 15 || bu16(b)&0x0e != 0 {
		return biffName{}
	}
	count, stride := int(b[3]), 1+int(b[14]&1)
	n := 15 + count*stride
	length := int(bu16(b[4:]))
	if n+length > len(b) || count == 0 {
		return biffName{}
	}
	s := biffSegments{chunks: [][]byte{b[15:n]}}
	name, ok := s.characters(count, stride == 2)
	if !ok {
		return biffName{}
	}
	if bu16(b)&0x20 != 0 && count == 1 {
		switch b[15] {
		case 6:
			name = "_xlnm.Print_Area"
		case 7:
			name = "_xlnm.Print_Titles"
		default:
			return biffName{}
		}
	}
	return biffName{name, int(bu16(b[8:])), b[n : n+length]}
}

func (m *biffImporter) importNames() {
	for _, n := range m.names {
		if n.name == "" {
			continue
		}
		scope := "Workbook"
		if n.scope > 0 && n.scope <= len(m.sheets) {
			scope = m.sheets[n.scope-1].name
		}
		if expression, ok := m.formula(n.tokens, 0, 0); ok {
			if err := m.book.file.SetDefinedName(&excelize.DefinedName{Name: n.name, RefersTo: expression, Scope: scope}); err != nil {
				m.partial = true
			}
		} else {
			m.partial = true
		}
	}
}

type biffExpr struct {
	text string
	prec int
}

func (e biffExpr) argument(prec int) string {
	if e.prec != 0 && e.prec < prec {
		return "(" + e.text + ")"
	}
	return e.text
}

func (m *biffImporter) formula(raw []byte, row, col int) (string, bool) {
	var stack []biffExpr
	push := func(text string) { stack = append(stack, biffExpr{text: text}) }
	for len(raw) != 0 {
		op := raw[0]
		raw = raw[1:]
		if op >= 0x40 {
			op = op&31 | 0x20
		}
		if op >= 3 && op <= 0x11 {
			n := len(stack)
			if n < 2 {
				return "", false
			}
			operators := [...]string{"+", "-", "*", "/", "^", "&", "<", "<=", "=", ">=", ">", "<>", " ", ",", ":"}
			precedence := [...]int{5, 5, 6, 6, 7, 4, 3, 3, 3, 3, 3, 3, 11, 10, 12}
			p := precedence[op-3]
			text := stack[n-2].argument(p) + operators[op-3] + stack[n-1].argument(p+1)
			stack = append(stack[:n-2], biffExpr{text, p})
			continue
		}
		var n int
		switch op {
		case 0x12, 0x13, 0x14, 0x15:
			if len(stack) == 0 {
				return "", false
			}
			e := &stack[len(stack)-1]
			switch op {
			case 0x12:
				*e = biffExpr{"+" + e.argument(9), 9}
			case 0x13:
				*e = biffExpr{"-" + e.argument(9), 9}
			case 0x14:
				*e = biffExpr{e.argument(8) + "%", 8}
			case 0x15:
				*e = biffExpr{text: "(" + e.text + ")"}
			}
		case 0x16:
			push("")
		case 0x17:
			value, ok := biffShortString(raw)
			if !ok {
				return "", false
			}
			n = 2 + int(raw[0])*(1+int(raw[1]&1))
			push("\"" + strings.ReplaceAll(value, "\"", "\"\"") + "\"")
		case 0x19:
			if len(raw) < 3 {
				return "", false
			}
			n = 3
			if raw[0]&4 != 0 {
				n += 2 * (int(bu16(raw[1:])) + 1)
			}
			if raw[0]&16 != 0 {
				if len(stack) == 0 {
					return "", false
				}
				stack[len(stack)-1] = biffExpr{text: "SUM(" + stack[len(stack)-1].text + ")"}
			}
		case 0x1c, 0x1d:
			n = 1
			if len(raw) < n {
				return "", false
			}
			if op == 0x1c {
				push(biffErrorText(raw[0]))
			} else if raw[0] != 0 {
				push("TRUE")
			} else {
				push("FALSE")
			}
		case 0x1e, 0x1f:
			n = 2
			if op == 0x1f {
				n = 8
			}
			if len(raw) < n {
				return "", false
			}
			if n == 2 {
				push(strconv.Itoa(int(bu16(raw))))
			} else {
				value := biffNumber(biffFloat(raw[:8]))
				if value.Kind != Number {
					return "", false
				}
				push(strconv.FormatFloat(value.Num, 'g', -1, 64))
			}
		case 0x21, 0x22:
			n = 2
			if op == 0x22 {
				n = 3
			}
			if len(raw) < n {
				return "", false
			}
			fn, ok := biffFunctions[bu16(raw[n-2:])]
			if !ok {
				return "", false
			}
			argc := fn.fixed
			if n == 3 {
				argc = int(raw[0])
			}
			if argc < 0 || argc > len(stack) {
				return "", false
			}
			index := len(stack) - argc
			args := make([]string, argc)
			for i, e := range stack[index:] {
				args[i] = e.text
			}
			stack = stack[:index]
			push(fn.name + "(" + strings.Join(args, ",") + ")")
		case 0x23:
			n = 4
			if len(raw) < n {
				return "", false
			}
			id := int(bu32(raw))
			if id <= 0 || id > len(m.names) || m.names[id-1].name == "" {
				return "", false
			}
			push(m.names[id-1].name)
		case 0x24, 0x25, 0x2c, 0x2d, 0x3a, 0x3b:
			offset, prefix := 0, ""
			if op >= 0x3a {
				if len(raw) < 2 {
					return "", false
				}
				var ok bool
				prefix, ok = m.biffExternPrefix(int(bu16(raw)))
				if !ok {
					return "", false
				}
				offset = 2
			}
			n = offset + 4
			isArea := op == 0x25 || op == 0x2d || op == 0x3b
			if isArea {
				n += 4
			}
			if len(raw) < n {
				return "", false
			}
			b := raw[offset:n]
			value := ""
			if isArea {
				value = biffReference(bu16(b), bu16(b[4:]), row, col, op == 0x2d) + ":" +
					biffReference(bu16(b[2:]), bu16(b[6:]), row, col, op == 0x2d)
			} else {
				value = biffReference(bu16(b), bu16(b[2:]), row, col, op == 0x2c)
			}
			push(prefix + value)
		case 0x26, 0x27, 0x28, 0x2e, 0x2f:
			n = 6
			if op == 0x2e || op == 0x2f {
				n = 2
			}
		case 0x29:
			n = 2
		case 0x2a, 0x2b, 0x3c, 0x3d:
			n = map[byte]int{0x2a: 4, 0x2b: 8, 0x3c: 6, 0x3d: 10}[op]
			push("#REF!")
		default:
			return "", false
		}
		if n > len(raw) {
			return "", false
		}
		raw = raw[n:]
	}
	if len(stack) != 1 || stack[0].text == "" {
		return "", false
	}
	return stack[0].text, true
}

func biffReference(r, c uint16, row, col int, relative bool) string {
	rowRelative, colRelative := c&0x8000 != 0, c&0x4000 != 0
	rr, cc := int(r), int(c&0xff)
	if relative && rowRelative {
		rr = (row + int(int16(r))) & 0xffff
	}
	if relative && colRelative {
		cc = (col + int(int8(c))) & 0xff
	}
	name := columnName(cc)
	if !colRelative {
		name = "$" + name
	}
	if !rowRelative {
		name += "$"
	}
	return name + strconv.Itoa(rr+1)
}

func (m *biffImporter) biffExternPrefix(index int) (string, bool) {
	if index >= len(m.externs) {
		return "", false
	}
	ex := m.externs[index]
	if ex.book >= len(m.supbooks) || !m.supbooks[ex.book] || ex.first >= len(m.sheets) || ex.last >= len(m.sheets) {
		return "", false
	}
	first, last := m.sheets[ex.first], m.sheets[ex.last]
	if first.skipped || last.skipped {
		return "", false
	}
	if ex.first != ex.last {
		return fmt.Sprintf("%s!", biffSheetQuote(first.name+":"+last.name)), true
	}
	return biffSheetQuote(first.name) + "!", true
}
