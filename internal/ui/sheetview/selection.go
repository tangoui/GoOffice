package sheetview

import (
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

// Selection keeps the active cell and ordered, possibly disjoint ranges.
type Selection struct {
	ranges      []sheet.Range
	active      sheet.Ref
	anchor, end sheet.Ref
	area        Area
}

func (s *Selection) Active() sheet.Ref { return s.active }

func (s *Selection) Ranges() []sheet.Range { return s.ranges }

func (s *Selection) Primary() sheet.Range {
	if len(s.ranges) == 0 {
		return sheet.Range{Start: s.active, End: s.active}
	}
	return s.ranges[len(s.ranges)-1]
}

// Select starts, extends, or appends a selection from a grid hit.
func (s *Selection) Select(ws *sheet.Sheet, row, col int, area Area, extend, appendRange bool) {
	ref := sheet.Ref{Row: max(0, row), Col: max(0, col)}
	switch area {
	case ColHeader:
		ref.Row = s.active.Row
	case RowHeader:
		ref.Col = s.active.Col
	case Corner:
		ref = s.active
	case Cell:
	default:
		return
	}
	if !ref.Valid() {
		return
	}
	if extend && len(s.ranges) > 0 {
		s.end = ref
		s.update(ws)
		return
	}
	if !appendRange {
		s.ranges = s.ranges[:0]
	}
	s.area, s.anchor, s.end = area, ref, ref
	s.active = visibleMergeStart(ws, ref)
	s.ranges = append(s.ranges, sheet.Range{})
	s.update(ws)
}

func (s *Selection) update(ws *sheet.Sheet) {
	first, last := s.anchor, s.end
	switch s.area {
	case ColHeader:
		first.Row, last.Row = 0, sheet.MaxRows-1
	case RowHeader:
		first.Col, last.Col = 0, sheet.MaxCols-1
	case Corner:
		first = sheet.Ref{}
		last = sheet.Ref{Row: sheet.MaxRows - 1, Col: sheet.MaxCols - 1}
	}
	s.ranges[len(s.ranges)-1] = expandMerges(ws, sheet.Range{Start: first, End: last})
}

func expandMerges(ws *sheet.Sheet, rng sheet.Range) sheet.Range {
	top, left, bottom, right := rng.Limits()
	merges := ws.Merges()
	for {
		beforeTop, beforeLeft, beforeBottom, beforeRight := top, left, bottom, right
		for _, m := range merges {
			t, l, b, r := m.Limits()
			if t <= bottom && b >= top && l <= right && r >= left {
				top, left, bottom, right = min(top, t), min(left, l), max(bottom, b), max(right, r)
			}
		}
		if top == beforeTop && left == beforeLeft && bottom == beforeBottom && right == beforeRight {
			break
		}
	}
	return rangeFrom(top, left, bottom, right)
}

func rangeFrom(top, left, bottom, right int) sheet.Range {
	return sheet.Range{Start: sheet.Ref{Row: top, Col: left}, End: sheet.Ref{Row: bottom, Col: right}}
}

func visibleMergeStart(ws *sheet.Sheet, ref sheet.Ref) sheet.Ref {
	for _, m := range ws.Merges() {
		if contains(m, ref.Row, ref.Col) {
			row := nextVisible(ws, m.Start.Row, 1, true, m.End.Row)
			col := nextVisible(ws, m.Start.Col, 1, false, m.End.Col)
			if row >= 0 && col >= 0 {
				return sheet.Ref{Row: row, Col: col}
			}
		}
	}
	return ref
}

// GoTo selects a local A1 address or rectangular range.
func (s *Selection) GoTo(ws *sheet.Sheet, address string) error {
	rng, err := sheet.ParseRange(strings.TrimSpace(address))
	if err != nil || rng.Start.Sheet != "" && !strings.EqualFold(rng.Start.Sheet, ws.Name()) {
		return i18n.Error("sheetview.invalidCellReference")
	}
	top, left, bottom, right := rng.Limits()
	t := nextVisible(ws, top, 1, true, bottom)
	l := nextVisible(ws, left, 1, false, right)
	if t < 0 || l < 0 {
		return i18n.Error("sheetview.theSelectedCellIsHidden")
	}
	s.Select(ws, t, l, Cell, false, false)
	s.anchor, s.end = sheet.Ref{Row: top, Col: left}, sheet.Ref{Row: bottom, Col: right}
	s.update(ws)
	return nil
}

func (s *Selection) Address() string {
	rng := s.Primary()
	if rng.Start == rng.End {
		return sheet.FormatRef(s.active)
	}
	return sheet.FormatRef(rng.Start) + ":" + sheet.FormatRef(rng.End)
}

// Move navigates along an axis, optionally using the next data boundary.
func (s *Selection) Move(ws *sheet.Sheet, dr, dc int, extend, jump bool) {
	ref := s.active
	if extend && len(s.ranges) != 0 {
		ref = s.end
	}
	row := dr != 0
	delta := dc
	if row {
		delta = dr
	}
	if delta == 0 {
		return
	}
	axis, sign, last := ref.Col, 1, sheet.MaxCols-1
	if row {
		axis, last = ref.Row, sheet.MaxRows-1
	}
	if delta < 0 {
		sign, last = -1, 0
	}
	for _, m := range ws.Merges() {
		if contains(m, ref.Row, ref.Col) {
			edge := m.End
			if sign < 0 {
				edge = m.Start
			}
			axis = edge.Col
			if row {
				axis = edge.Row
			}
			break
		}
	}
	index := axis
	for i := 0; i < delta*sign; i++ {
		next := nextVisible(ws, index+sign, sign, row, last)
		if next < 0 {
			break
		}
		index = next
	}
	if jump && index != axis {
		index = dataBoundary(ws, ref, axis, index, sign, last, row)
	}
	if index == axis {
		return
	}
	if row {
		ref.Row = index
	} else {
		ref.Col = index
	}
	s.Select(ws, ref.Row, ref.Col, Cell, extend, false)
}

func dataBoundary(ws *sheet.Sheet, ref sheet.Ref, start, next, step, limit int, row bool) int {
	hasData := func(i int) bool {
		r, c := ref.Row, ref.Col
		if row {
			r = i
		} else {
			c = i
		}
		cell := ws.Cell(r, c)
		return cell.Formula != "" || cell.Value.Kind != sheet.Empty
	}
	if hasData(start) && hasData(next) {
		for {
			i := nextVisible(ws, next+step, step, row, limit)
			if i < 0 || !hasData(i) {
				return next
			}
			next = i
		}
	}
	first, last := min(next, limit), max(next, limit)
	rng := rangeFrom(ref.Row, first, ref.Row, last)
	if row {
		rng = rangeFrom(first, ref.Col, last, ref.Col)
	}
	best := nextVisible(ws, limit, -step, row, next)
	ws.Iter(rng, func(r, c int, _ sheet.Cell) bool {
		i := c
		if row {
			i = r
		}
		if trackSize(ws, row, i) > 0 {
			best = i
			return step < 0
		}
		return true
	})
	return best
}

func nextVisible(ws *sheet.Sheet, start, step int, row bool, limit int) int {
	for i := start; (limit-i)*step >= 0; i += step {
		if trackSize(ws, row, i) > 0 {
			return i
		}
	}
	return -1
}

// Cycle moves the active cell in a selected range, in row order for Tab
// and column order for Enter. A single cell uses ordinary navigation.
func (s *Selection) Cycle(ws *sheet.Sheet, vertical, backwards bool) {
	rng := s.Primary()
	step := 1
	if backwards {
		step = -1
	}
	merged := expandMerges(ws, sheet.Range{Start: s.active, End: s.active})
	if rng == merged {
		if vertical {
			s.Move(ws, step, 0, false, false)
		} else {
			s.Move(ws, 0, step, false, false)
		}
		return
	}
	top, left, bottom, right := rng.Limits()
	inner, outer := s.active.Col, s.active.Row
	imin, imax, omin, omax := left, right, top, bottom
	if vertical {
		inner, outer = outer, inner
		imin, imax, omin, omax = omin, omax, imin, imax
	}
	if backwards {
		imin, imax, omin, omax = imax, imin, omax, omin
	}
	for started := false; !started || inner != imin || outer != omin; started = true {
		inner = nextVisible(ws, inner+step, step, vertical, imax)
		if inner == -1 {
			inner = nextVisible(ws, imin, step, vertical, imax)
			outer = nextVisible(ws, outer+step, step, !vertical, omax)
			if outer == -1 {
				outer = nextVisible(ws, omin, step, !vertical, omax)
			}
		}
		if inner < 0 || outer < 0 {
			return
		}
		ref := sheet.Ref{Row: outer, Col: inner}
		if vertical {
			ref.Row, ref.Col = inner, outer
		}
		if ref == visibleMergeStart(ws, ref) {
			s.active = ref
			return
		}
		if ref == s.active {
			return
		}
	}
}

func contains(rng sheet.Range, row, col int) bool {
	top, left, bottom, right := rng.Limits()
	return row >= top && row <= bottom && col >= left && col <= right
}

func (s *Selection) Contains(row, col int) bool {
	for _, rng := range s.ranges {
		if contains(rng, row, col) {
			return true
		}
	}
	return false
}

type Aggregate struct {
	Sum            float64
	Numbers, Count int
}

func (s *Selection) Aggregate(ws *sheet.Sheet) Aggregate {
	var a Aggregate
	for i, rng := range s.ranges {
		ws.Iter(rng, func(row, col int, cell sheet.Cell) bool {
			if !ws.RowVisible(row) || ws.Hidden(false, col) {
				return true
			}
			for _, prev := range s.ranges[:i] {
				if contains(prev, row, col) {
					return true
				}
			}
			a.Count++
			if cell.Value.Kind == sheet.Number {
				a.Numbers++
				a.Sum += cell.Value.Num
			}
			return true
		})
	}
	return a
}

var spreadsheetNumbers = message.NewPrinter(language.SimplifiedChinese)

func (a Aggregate) Status() string {
	if a.Count < 2 {
		return ""
	}
	count := spreadsheetNumbers.Sprintf(i18n.T("sheetview.count"), a.Count)
	if a.Numbers == 0 {
		return count
	}
	sum := strings.TrimRight(strings.TrimRight(spreadsheetNumbers.Sprintf("%.2f", a.Sum), "0"), ".")
	avg := strings.TrimRight(strings.TrimRight(spreadsheetNumbers.Sprintf("%.2f", a.Sum/float64(a.Numbers)), "0"), ".")
	return i18n.T("sheetview.sum") + sum + i18n.T("sheetview.average") + avg + "　" + count
}
