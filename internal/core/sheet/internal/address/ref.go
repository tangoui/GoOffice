// Package address is shared by the spreadsheet model and formula lexer.
package address

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const (
	MaxRows = 1048576
	MaxCols = 16384
)

// Ref addresses a cell with zero-based coordinates.
type Ref struct {
	Sheet          string
	Row, Col       int
	AbsRow, AbsCol bool
}

// Range is an inclusive rectangle on one worksheet.
type Range struct {
	Start, End Ref
}

func ParseRef(s string) (Ref, error) {
	ref, n := ReadRef(s)
	if n == 0 || n != len(s) {
		return Ref{}, fmt.Errorf("invalid cell reference %q", s)
	}
	return ref, nil
}

// ReadRef reads a reference from the start of s and returns its byte length.
func ReadRef(s string) (Ref, int) {
	var ref Ref
	if name, n := ReadSheet(s); n != 0 {
		ref.Sheet = name
		s = s[n:]
		cell, width := readCell(s, ref)
		if width == 0 {
			return Ref{}, 0
		}
		return cell, n + width
	}
	return readCell(s, ref)
}

// ReadCellRef consumes an A1 cell reference without a sheet qualifier.
func ReadCellRef(s string) (Ref, int) { return readCell(s, Ref{}) }

// ReadSheet consumes an optional sheet qualifier, including its exclamation mark.
func ReadSheet(s string) (string, int) {
	if strings.HasPrefix(s, "'") {
		var name strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] != '\'' {
				name.WriteByte(s[i])
				continue
			}
			if i+1 < len(s) && s[i+1] == '\'' {
				name.WriteByte('\'')
				i++
				continue
			}
			if i+1 < len(s) && s[i+1] == '!' && name.Len() != 0 {
				return name.String(), i + 2
			}
			break
		}
		return "", 0
	}
	for i, ch := range s {
		if ch == '!' && i > 0 {
			return s[:i], i + 1
		}
		if !sheetRune(ch) {
			break
		}
	}
	return "", 0
}

func sheetRune(ch rune) bool {
	return unicode.IsLetter(ch) || unicode.IsDigit(ch) || ch == '_' || ch == '.'
}

func readCell(s string, ref Ref) (Ref, int) {
	i := 0
	if strings.HasPrefix(s, "$") {
		ref.AbsCol = true
		i++
	}
	col := 0
	for i < len(s) {
		b := s[i]
		if b >= 'a' && b <= 'z' {
			b -= 'a' - 'A'
		}
		if b < 'A' || b > 'Z' {
			break
		}
		col = col*26 + int(b-'A'+1)
		if col > MaxCols {
			return Ref{}, 0
		}
		i++
	}
	if col == 0 {
		return Ref{}, 0
	}
	if i < len(s) && s[i] == '$' {
		ref.AbsRow = true
		i++
	}
	if i == len(s) || s[i] < '1' || s[i] > '9' {
		return Ref{}, 0
	}
	row := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		row = row*10 + int(s[i]-'0')
		if row > MaxRows {
			return Ref{}, 0
		}
		i++
	}
	ref.Col, ref.Row = col-1, row-1
	return ref, i
}

func FormatRef(r Ref) string {
	if !r.Valid() {
		return "#REF!"
	}
	var result strings.Builder
	if r.Sheet != "" {
		if strings.IndexFunc(r.Sheet, func(ch rune) bool { return !sheetRune(ch) }) >= 0 {
			result.WriteByte('\'')
			result.WriteString(strings.ReplaceAll(r.Sheet, "'", "''"))
			result.WriteByte('\'')
		} else {
			result.WriteString(r.Sheet)
		}
		result.WriteByte('!')
	}
	if r.AbsCol {
		result.WriteByte('$')
	}
	var col [3]byte
	i := len(col)
	for c := r.Col + 1; c > 0; c = (c - 1) / 26 {
		i--
		col[i] = byte('A' + (c-1)%26)
	}
	result.Write(col[i:])
	if r.AbsRow {
		result.WriteByte('$')
	}
	result.WriteString(strconv.Itoa(r.Row + 1))
	return result.String()
}

func ParseRange(s string) (Range, error) {
	rng, n := ReadRange(s)
	if n == 0 || n != len(s) {
		return Range{}, fmt.Errorf("invalid cell range %q", s)
	}
	return rng, nil
}

// ReadRange reads a range from the start of s and returns its byte length.
func ReadRange(s string) (Range, int) {
	start, n := ReadRef(s)
	if n == 0 {
		return Range{}, 0
	}
	end := start
	if n < len(s) && s[n] == ':' {
		var width int
		end, width = ReadRef(s[n+1:])
		if width == 0 || (end.Sheet != "" && !strings.EqualFold(start.Sheet, end.Sheet)) {
			return Range{}, 0
		}
		end.Sheet = start.Sheet
		n += 1 + width
	}
	return Range{Start: start, End: end}, n
}

func (r Ref) Valid() bool {
	return r.Row >= 0 && r.Row < MaxRows && r.Col >= 0 && r.Col < MaxCols
}

// Limits returns the first and last row and column in a rectangle.
func (r Range) Limits() (top, left, bottom, right int) {
	return min(r.Start.Row, r.End.Row), min(r.Start.Col, r.End.Col),
		max(r.Start.Row, r.End.Row), max(r.Start.Col, r.End.Col)
}
