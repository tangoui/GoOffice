// Package formula provides address tokenization and reference transformations.
package formula

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"onepage-office/internal/core/sheet/internal/address"
)

type RefToken struct {
	Text       string
	Start, End int // Byte offsets, with End exclusive.
	Ref        address.Range
	whole      byte // 'r' for whole rows, 'c' for whole columns.
}

// Refs returns A1 references in source order, outside strings and table fields.
func Refs(f string) []RefToken {
	var refs []RefToken
	for i := 0; i < len(f); {
		switch f[i] {
		case '"':
			i = skipQuoted(f, i, '"')
			continue
		case '[':
			// Structured references (possibly nested) are not A1 references.
			depth := 1
			for i++; i < len(f) && depth != 0; i++ {
				switch f[i] {
				case '[':
					depth++
				case ']':
					depth--
				}
			}
			continue
		}
		if boundaryBefore(f, i) {
			rng, n := address.ReadRange(f[i:])
			var whole byte
			if n == 0 {
				rng, n, whole = readWhole(f[i:])
			}
			if n != 0 && boundaryAfter(f, i+n) && !strings.HasPrefix(strings.TrimLeft(f[i+n:], " \t"), "(") {
				refs = append(refs, RefToken{f[i : i+n], i, i + n, rng, whole})
				i += n
				continue
			}
		}
		if f[i] == '\'' {
			i = skipQuoted(f, i, '\'')
		} else {
			_, size := utf8.DecodeRuneInString(f[i:])
			i += size
		}
	}
	return refs
}

func skipQuoted(f string, pos int, quote byte) int {
	for i := pos + 1; i < len(f); i++ {
		if f[i] == quote {
			if i+1 >= len(f) || f[i+1] != quote {
				return i + 1
			}
			i++
		}
	}
	return len(f)
}

func identifier(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' || r == '.' || r == '$' || r == '\\'
}

func boundaryBefore(f string, i int) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(f[:i])
	return !identifier(r) && r != '!' && r != ']' && r != '#'
}

func boundaryAfter(f string, i int) bool {
	if i == len(f) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(f[i:])
	return !identifier(r) && r != '!' && r != '['
}

func readWhole(s string) (address.Range, int, byte) {
	sheet, prefix := address.ReadSheet(s)
	a, n, kind := readAxis(s[prefix:])
	i := prefix + n
	if n == 0 || i >= len(s) || s[i] != ':' {
		return address.Range{}, 0, 0
	}
	b, width, second := readAxis(s[i+1:])
	if width == 0 || kind != second {
		return address.Range{}, 0, 0
	}
	a.Sheet, b.Sheet = sheet, sheet
	if kind == 'r' {
		b.Col = address.MaxCols - 1
	} else {
		b.Row = address.MaxRows - 1
	}
	return address.Range{Start: a, End: b}, i + 1 + width, kind
}

func readAxis(s string) (address.Ref, int, byte) {
	var ref address.Ref
	i := 0
	abs := strings.HasPrefix(s, "$")
	if abs {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > start {
		n, err := strconv.Atoi(s[start:i])
		if err == nil && n > 0 && n <= address.MaxRows {
			ref.Row, ref.AbsRow = n-1, abs
			return ref, i, 'r'
		}
		return ref, 0, 0
	}
	for i < len(s) && ((s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z')) {
		i++
	}
	if i == start || i-start > 3 {
		return ref, 0, 0
	}
	ref, err := address.ParseRef(s[:i] + "1")
	if err != nil {
		return address.Ref{}, 0, 0
	}
	return ref, i, 'c'
}
