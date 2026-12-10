package sheet

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

const subtotalNamePrefix = "_OnePageSubtotal_"

type SetSubtotals struct {
	Sheet, Function, Label             string
	Range                              Range
	GroupBy                            int
	Columns                            []int
	Below, PageBreaks, Replace, Remove bool
}

type subtotalEntry struct {
	name       excelize.DefinedName
	start, end int
	summary    int
	breakAt    int
}

func (op SetSubtotals) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if ws.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	if op.Remove && len(w.subtotals(ws)) == 0 {
		return nil, nil
	}
	return w.reshape(Change{Sheet: ws.name, Structural: true}, [2]string{}, func() error {
		region := op.Range
		if op.Remove || op.Replace {
			for _, entry := range w.subtotals(ws) {
				if !op.Remove && (entry.summary < region.Start.Row || entry.summary > region.End.Row) {
					continue
				}
				if _, err := (ModifyOutline{Sheet: ws.name, Rows: true, First: entry.start, Last: entry.end, Mode: "ungroup"}).Apply(w); err != nil {
					return err
				}
				if entry.breakAt >= 0 {
					at := FormatRef(Ref{Row: entry.breakAt})
					if err := w.file.RemovePageBreak(ws.name, at); err != nil {
						return err
					}
				}
				if err := w.file.DeleteDefinedName(&entry.name); err != nil {
					return err
				}
				if _, err := w.resizeGrid(ws.name, true, entry.summary, 1, false); err != nil {
					return err
				}
				region.End.Row--
			}
		}
		if op.Remove {
			return nil
		}
		return op.insert(w, ws, region)
	})
}

func (w *Workbook) subtotals(ws *Sheet) []subtotalEntry {
	var entries []subtotalEntry
	for _, name := range w.file.GetDefinedName() {
		if !strings.EqualFold(name.Scope, ws.name) || !strings.HasPrefix(name.Name, subtotalNamePrefix) {
			continue
		}
		rng, err := ParseRange(name.RefersTo)
		if err != nil || !strings.EqualFold(rng.Start.Sheet, ws.name) || rng.Start.Row >= rng.End.Row {
			continue
		}
		entry := subtotalEntry{name: name, start: rng.Start.Row, end: rng.End.Row, breakAt: -1}
		switch {
		case strings.HasPrefix(name.Comment, "below"):
			entry.summary = entry.end
			entry.end--
		case strings.HasPrefix(name.Comment, "above"):
			entry.summary = entry.start
			entry.start++
		default:
			continue
		}
		hasSubtotal := false
		for col := rng.Start.Col; col <= rng.End.Col; col++ {
			hasSubtotal = hasSubtotal || strings.HasPrefix(strings.ToUpper(ws.Cell(entry.summary, col).Formula), "SUBTOTAL(")
		}
		if !hasSubtotal {
			continue
		}
		if strings.HasSuffix(name.Comment, "-break") {
			entry.breakAt = max(entry.summary, entry.end) + 1
		}
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, b subtotalEntry) int { return b.summary - a.summary })
	return entries
}

func (op SetSubtotals) insert(w *Workbook, ws *Sheet, rng Range) error {
	_, region, err := w.dataSource(DataSource{ws.name, rng})
	if err != nil {
		return err
	}
	top, left, bottom, right := region.Limits()
	code := map[string]int{"average": 1, "count": 3, "max": 4, "min": 5, "sum": 9}[op.Function]
	if code == 0 || top == bottom || op.GroupBy < left || op.GroupBy > right || len(op.Columns) == 0 {
		return i18n.Error("sheet.parity.subtotalFields")
	}
	for _, col := range op.Columns {
		if col < left || col > right || col == op.GroupBy {
			return i18n.Error("sheet.parity.subtotalFields")
		}
	}
	for _, merge := range ws.Merges() {
		if pivotOverlaps(region, merge) {
			return i18n.Error("sheet.data.thisOperationRequiresMergedCellsOfTheSame")
		}
	}
	type group struct {
		first, last int
		value       Value
	}
	var groups []group
	for first := top + 1; first <= bottom; {
		value := ws.Cell(first, op.GroupBy).Value
		key := comparisonKey(value)
		last := first
		for last < bottom && comparisonKey(ws.Cell(last+1, op.GroupBy).Value) == key {
			last++
		}
		groups = append(groups, group{first, last, value})
		first = last + 1
	}
	usedRows, _ := ws.Bounds()
	if len(groups) > MaxRows-max(usedRows, bottom+1) {
		return i18n.Error("sheet.parity.rangeTooLarge")
	}
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		at := g.first
		if op.Below {
			at = g.last + 1
		}
		if _, err := w.resizeGrid(ws.name, true, at, 1, true); err != nil {
			return err
		}
	}
	if err := w.file.SetSheetProps(ws.name, &excelize.SheetPropsOptions{OutlineSummaryBelow: &op.Below}); err != nil {
		return err
	}
	seq := 1
	for i, g := range groups {
		first, last := g.first+i, g.last+i
		summary, position := last+1, "below"
		if !op.Below {
			summary, position = first, "above"
			first, last = first+1, last+1
		}
		for row := first; row <= last; row++ {
			level := ws.rowOutline.level[row]
			if level >= 7 {
				return i18n.Error("sheet.parity.outlineLimit")
			}
			if err := w.file.SetRowOutlineLevel(ws.name, row+1, level+1); err != nil {
				return err
			}
		}
		header := FormatRef(Ref{Row: summary, Col: op.GroupBy})
		if err := w.file.SetCellStr(ws.name, header, valueText(g.value)+op.Label); err != nil {
			return err
		}
		for _, col := range op.Columns {
			from, to := FormatRef(Ref{Row: first, Col: col}), FormatRef(Ref{Row: last, Col: col})
			expression := fmt.Sprintf("SUBTOTAL(%d,%s:%s)", code, from, to)
			if err := w.file.SetCellFormula(ws.name, FormatRef(Ref{Row: summary, Col: col}), expression); err != nil {
				return err
			}
		}
		if op.PageBreaks && i+1 < len(groups) {
			if err := w.file.InsertPageBreak(ws.name, FormatRef(Ref{Row: max(summary, last) + 1})); err != nil {
				return err
			}
			position += "-break"
		}
		from := Ref{Sheet: ws.name, Row: min(summary, first), Col: left, AbsRow: true, AbsCol: true}
		to := Ref{Row: max(summary, last), Col: right, AbsRow: true, AbsCol: true}
		for {
			name := fmt.Sprintf("%s%d", subtotalNamePrefix, seq)
			seq++
			err := w.file.SetDefinedName(&excelize.DefinedName{Name: name, Scope: ws.name,
				RefersTo: FormatRef(from) + ":" + FormatRef(to), Comment: position})
			if err == nil {
				break
			}
			// The existing entries reserve their sequence numbers.
			if !slices.ContainsFunc(w.file.GetDefinedName(), func(item excelize.DefinedName) bool {
				return item.Name == name && strings.EqualFold(item.Scope, ws.name)
			}) {
				return err
			}
		}
	}
	return nil
}
