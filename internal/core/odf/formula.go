package odf

import (
	"strings"

	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/sheet/formula"
)

func readFormula(s string) string {
	prefix, expression, found := strings.Cut(s, ":=")
	if !found || prefix == "" {
		expression = strings.TrimPrefix(s, "=")
	}
	var out strings.Builder
	for i := 0; i < len(expression); {
		switch expression[i] {
		case '"':
			end := quotedEnd(expression, i, '"')
			out.WriteString(expression[i:end])
			i = end
		case '[':
			end := i + 1
			for end < len(expression) && expression[end] != ']' {
				if expression[end] == '\'' {
					end = quotedEnd(expression, end, '\'')
				} else {
					end++
				}
			}
			if end == len(expression) {
				out.WriteString(expression[i:])
				return out.String()
			}
			out.WriteString(readRange(expression[i+1 : end]))
			i = end + 1
		case ';':
			out.WriteByte(',')
			i++
		case '|':
			out.WriteByte(';')
			i++
		default:
			out.WriteByte(expression[i])
			i++
		}
	}
	return out.String()
}

func readRange(s string) string {
	var out strings.Builder
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			i = quotedEnd(s, i, '\'') - 1
		} else if s[i] == ':' {
			out.WriteString(readAddress(s[start:i]))
			out.WriteByte(':')
			start = i + 1
		}
	}
	out.WriteString(readAddress(s[start:]))
	return out.String()
}

func readAddress(s string) string {
	if strings.HasPrefix(s, ".") {
		return s[1:]
	}
	if dot := strings.LastIndexByte(s, '.'); dot >= 0 {
		return strings.TrimPrefix(s[:dot], "$") + "!" + s[dot+1:]
	}
	return s
}

func writeFormula(s string) string {
	s = strings.TrimPrefix(s, "=")
	var out strings.Builder
	out.WriteString("of:=")
	offset := 0
	for _, token := range formula.Refs(s) {
		writeFormulaSeparators(&out, s[offset:token.Start])
		start, end := token.Ref.Start, token.Ref.End
		out.WriteByte('[')
		out.WriteString(writeAddress(start))
		// Repeated sheet qualifiers on the right are optional in Excel.
		if hasRangeColon(token.Text) {
			out.WriteByte(':')
			if end.Sheet == start.Sheet {
				end.Sheet = ""
			}
			out.WriteString(writeAddress(end))
		}
		out.WriteByte(']')
		offset = token.End
	}
	writeFormulaSeparators(&out, s[offset:])
	return out.String()
}

func hasRangeColon(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			i = quotedEnd(s, i, '\'') - 1
		case ':':
			return true
		}
	}
	return false
}

func writeAddress(ref sheet.Ref) string {
	name := ref.Sheet
	ref.Sheet = ""
	cell := sheet.FormatRef(ref)
	if name == "" {
		return "." + cell
	}
	return "$'" + strings.ReplaceAll(name, "'", "''") + "'." + cell
}

func writeFormulaSeparators(out *strings.Builder, s string) {
	arrays := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			end := quotedEnd(s, i, s[i])
			out.WriteString(s[i:end])
			i = end - 1
		case '{':
			arrays++
			out.WriteByte(s[i])
		case '}':
			arrays = max(0, arrays-1)
			out.WriteByte(s[i])
		case ',':
			out.WriteByte(';')
		case ';':
			if arrays > 0 {
				out.WriteByte('|')
			} else {
				out.WriteByte(';')
			}
		default:
			out.WriteByte(s[i])
		}
	}
}

func quotedEnd(s string, start int, quote byte) int {
	for i := start + 1; i < len(s); i++ {
		if s[i] == quote {
			if i+1 == len(s) || s[i+1] != quote {
				return i + 1
			}
			i++
		}
	}
	return len(s)
}

func translateRepeated(f string, rows, cols int) string { return formula.Translate(f, rows, cols) }
