package formula

import (
	"strconv"
	"strings"

	"onepage-office/internal/core/sheet/internal/address"
)

type Axis uint8

const (
	RowAxis Axis = iota
	ColAxis
)

// Shift adjusts references to a worksheet. Positive n inserts, negative n
// deletes, and at is the zero-based first affected index.
func Shift(f, sheet string, axis Axis, at, n int) string {
	return ShiftFrom(f, sheet, sheet, axis, at, n)
}

// ShiftFrom also specifies the worksheet containing the formula.
func ShiftFrom(f, origin, target string, axis Axis, at, n int) string {
	if n == 0 {
		return f
	}
	return replaceRefs(f, func(token RefToken) string {
		rng := token.Ref
		sheet := rng.Start.Sheet
		if sheet == "" {
			sheet = origin
		}
		if !strings.EqualFold(sheet, target) || (axis == RowAxis && token.whole == 'c') || (axis == ColAxis && token.whole == 'r') {
			return token.Text
		}
		a, b, limit := &rng.Start.Row, &rng.End.Row, address.MaxRows
		if axis == ColAxis {
			a, b, limit = &rng.Start.Col, &rng.End.Col, address.MaxCols
		}
		first, last, ok := shiftInterval(*a, *b, at, n, limit)
		if !ok {
			return "#REF!"
		}
		*a, *b = first, last
		return formatToken(token, rng)
	})
}

// Translate adjusts relative coordinates when a formula is copied.
func Translate(f string, rows, cols int) string {
	return replaceRefs(f, func(token RefToken) string {
		rng := token.Ref
		for _, ref := range []*address.Ref{&rng.Start, &rng.End} {
			if token.whole != 'c' && !ref.AbsRow {
				ref.Row += rows
			}
			if token.whole != 'r' && !ref.AbsCol {
				ref.Col += cols
			}
			if !ref.Valid() {
				return "#REF!"
			}
		}
		return formatToken(token, rng)
	})
}

// Rename changes explicit references to a renamed worksheet. An empty target
// indicates that the old worksheet was deleted.
func Rename(f, from, to string) string {
	return replaceRefs(f, func(token RefToken) string {
		rng := token.Ref
		if !strings.EqualFold(rng.Start.Sheet, from) {
			return token.Text
		}
		if to == "" {
			return "#REF!"
		}
		rng.Start.Sheet, rng.End.Sheet = to, to
		return formatToken(token, rng)
	})
}

func replaceRefs(f string, replace func(RefToken) string) string {
	var out strings.Builder
	last := 0
	for _, token := range Refs(f) {
		next := replace(token)
		if next != token.Text {
			out.WriteString(f[last:token.Start])
			out.WriteString(next)
			last = token.End
		}
	}
	if last == 0 {
		return f
	}
	out.WriteString(f[last:])
	return out.String()
}

func shiftInterval(first, last, at, n, limit int) (int, int, bool) {
	reverse := first > last
	if reverse {
		first, last = last, first
	}
	if n > 0 {
		if at <= last {
			last += n
			if at <= first {
				first += n
			}
		}
	} else {
		end := at - n
		if first >= at && last < end {
			return 0, 0, false
		}
		if first >= end {
			first += n
		} else if first >= at {
			first = at
		}
		if last >= end {
			last += n
		} else if last >= at {
			last = at - 1
		}
	}
	if first < 0 || last >= limit {
		return 0, 0, false
	}
	if reverse {
		return last, first, true
	}
	return first, last, true
}

func formatToken(token RefToken, rng address.Range) string {
	if rng == token.Ref {
		return token.Text
	}
	first, last := rng.Start, rng.End
	last.Sheet = ""
	if token.whole == 0 {
		text := address.FormatRef(first)
		_, n := address.ReadRef(token.Text)
		if n < len(token.Text) {
			text += ":" + address.FormatRef(last)
		}
		return text
	}
	sheet := ""
	if first.Sheet != "" {
		ref := address.FormatRef(address.Ref{Sheet: first.Sheet})
		sheet = strings.TrimSuffix(ref, "A1")
	}
	if token.whole == 'r' {
		return sheet + rowText(first) + ":" + rowText(last)
	}
	return sheet + colText(first) + ":" + colText(last)
}

func rowText(ref address.Ref) string {
	text := strconv.Itoa(ref.Row + 1)
	if ref.AbsRow {
		return "$" + text
	}
	return text
}

func colText(ref address.Ref) string {
	ref.Sheet, ref.Row, ref.AbsRow = "", 0, false
	return strings.TrimSuffix(address.FormatRef(ref), "1")
}
