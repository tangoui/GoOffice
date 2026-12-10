package formula

import (
	"strings"
	"unicode/utf8"

	"onepage-office/internal/core/sheet/internal/address"
)

// RenameDefinedName preserves formatting, string literals, and structured
// references while replacing identifiers that resolve to the renamed name.
func RenameDefinedName(expression, old, new string, matchesScope func(string) bool) string {
	var result strings.Builder
	last := 0
	for i := 0; i < len(expression); {
		switch expression[i] {
		case '"':
			i = skipQuoted(expression, i, '"')
			continue
		case '[':
			depth := 1
			for i++; i < len(expression) && depth != 0; i++ {
				switch expression[i] {
				case '[':
					depth++
				case ']':
					depth--
				}
			}
			continue
		}
		start := i
		scope, qualifier := address.ReadSheet(expression[i:])
		if qualifier != 0 {
			i += qualifier
		} else if expression[i] == '\'' {
			i = skipQuoted(expression, i, '\'')
			continue
		}
		ident := i
		for i < len(expression) {
			r, size := utf8.DecodeRuneInString(expression[i:])
			if !identifier(r) {
				break
			}
			i += size
		}
		if i == start {
			_, size := utf8.DecodeRuneInString(expression[i:])
			i += size
			continue
		}
		suffix := strings.TrimLeft(expression[i:], " \t")
		if boundaryBefore(expression, start) && boundaryAfter(expression, i) &&
			!strings.HasPrefix(suffix, "(") && strings.EqualFold(expression[ident:i], old) && matchesScope(scope) {
			result.WriteString(expression[last:ident])
			result.WriteString(new)
			last = i
		}
	}
	if last == 0 {
		return expression
	}
	result.WriteString(expression[last:])
	return result.String()
}
