package sheet

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

type AdvancedFilter struct {
	Sheet            string
	Source, Criteria Range
	CopyTo           *Ref
	Unique           bool
}

type advancedFilterState struct {
	Source, Criteria Range
	Unique           bool
	Hidden           [][2]int
}

func (w *Workbook) advancedFilterState(ws *Sheet) (advancedFilterState, bool) {
	properties, _ := w.file.GetCustomProps()
	for _, property := range properties {
		if property.Name != advancedFilterProperty(ws) {
			continue
		}
		value, _ := property.Value.(string)
		var state advancedFilterState
		if json.Unmarshal([]byte(value), &state) == nil && len(state.Hidden) <= MaxRows {
			return state, true
		}
	}
	return advancedFilterState{}, false
}

func advancedFilterProperty(ws *Sheet) string {
	return "OnePageAdvancedFilter." + ws.part
}

func (w *Workbook) HasAdvancedFilter(name string) bool {
	ws := w.Sheet(name)
	if ws == nil {
		return false
	}
	_, ok := w.advancedFilterState(ws)
	return ok
}

// AdvancedFilterMatches returns matching data rows in worksheet order and
// excluding the header. Nonempty cells in one criteria row are joined with
// AND, and different criteria rows are joined with OR.
func (w *Workbook) AdvancedFilterMatches(op AdvancedFilter) ([]int, error) {
	ws, source, err := w.dataSource(DataSource{op.Sheet, op.Source})
	if err != nil {
		return nil, err
	}
	criteriaSheet, criteria, err := w.dataSource(DataSource{op.Sheet, op.Criteria})
	if err != nil {
		return nil, err
	}
	if ws == criteriaSheet && pivotOverlaps(source, criteria) ||
		source.Start.Row == source.End.Row || criteria.Start.Row == criteria.End.Row {
		return nil, i18n.Error("sheet.dropdown.filterRanges")
	}
	fields := make(map[string]int)
	for col := source.Start.Col; col <= source.End.Col; col++ {
		title := strings.ToLower(strings.TrimSpace(valueText(ws.Cell(source.Start.Row, col).Value)))
		if _, exists := fields[title]; exists || title == "" {
			return nil, i18n.Error("sheet.dropdown.filterHeaders")
		}
		fields[title] = col
	}
	type predicate struct {
		column int
		match  func(Value) bool
	}
	var groups [][]predicate
	for row := criteria.Start.Row + 1; row <= criteria.End.Row; row++ {
		var group []predicate
		for col := criteria.Start.Col; col <= criteria.End.Col; col++ {
			value := criteriaSheet.Cell(row, col).Value
			if value.Kind == Empty {
				continue
			}
			title := strings.ToLower(strings.TrimSpace(valueText(criteriaSheet.Cell(criteria.Start.Row, col).Value)))
			field, found := fields[title]
			if !found {
				return nil, i18n.Error("sheet.dropdown.filterHeaders")
			}
			group = append(group, predicate{field, advancedPredicate(value)})
		}
		if len(group) != 0 {
			groups = append(groups, group)
		}
	}
	var matching []int
	seen := make(map[string]bool)
	for row := source.Start.Row + 1; row <= source.End.Row; row++ {
		match := len(groups) == 0 || slices.ContainsFunc(groups, func(group []predicate) bool {
			return !slices.ContainsFunc(group, func(test predicate) bool { return !test.match(ws.Cell(row, test.column).Value) })
		})
		if !match {
			continue
		}
		if op.Unique {
			var key strings.Builder
			for col := source.Start.Col; col <= source.End.Col; col++ {
				value := comparisonKey(ws.Cell(row, col).Value)
				key.WriteByte(byte(value.Kind))
				key.WriteString(strconv.Quote(valueText(value)))
			}
			if seen[key.String()] {
				continue
			}
			seen[key.String()] = true
		}
		matching = append(matching, row)
	}
	return matching, nil
}

func advancedPredicate(value Value) func(Value) bool {
	text := valueText(value)
	operator := "="
	for _, prefix := range []string{">=", "<=", "<>", ">", "<", "="} {
		if strings.HasPrefix(text, prefix) {
			operator, text = prefix, strings.TrimPrefix(text, prefix)
			break
		}
	}
	number, numeric := numberValue(text)
	var wildcard *regexp.Regexp
	if value.Kind == String && strings.ContainsAny(text, "*?~") && (operator == "=" || operator == "<>") {
		var pattern strings.Builder
		pattern.WriteString("(?is)^")
		escape := false
		for _, r := range text {
			switch {
			case escape:
				pattern.WriteString(regexp.QuoteMeta(string(r)))
				escape = false
			case r == '~':
				escape = true
			case r == '*':
				pattern.WriteString(".*")
			case r == '?':
				pattern.WriteByte('.')
			default:
				pattern.WriteString(regexp.QuoteMeta(string(r)))
			}
		}
		if escape {
			pattern.WriteByte('~')
		}
		pattern.WriteByte('$')
		wildcard = regexp.MustCompile(pattern.String())
	}
	return func(candidate Value) bool {
		comparison := strings.Compare(strings.ToLower(valueText(candidate)), strings.ToLower(text))
		if numeric && candidate.Kind == Number {
			comparison = compareValues(candidate, number)
		}
		if wildcard != nil {
			comparison = 1
			if wildcard.MatchString(valueText(candidate)) {
				comparison = 0
			}
		}
		switch operator {
		case ">=":
			return comparison >= 0
		case "<=":
			return comparison <= 0
		case "<>":
			return comparison != 0
		case ">":
			return comparison > 0
		case "<":
			return comparison < 0
		default:
			return comparison == 0
		}
	}
}

func (op AdvancedFilter) Apply(w *Workbook) (Op, error) {
	ws, source, err := w.dataSource(DataSource{op.Sheet, op.Source})
	if err != nil {
		return nil, err
	}
	matching, err := w.AdvancedFilterMatches(op)
	if err != nil {
		return nil, err
	}
	if op.CopyTo != nil {
		return w.copyAdvancedFilter(ws, source, op.Criteria, *op.CopyTo, matching)
	}
	if ws.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	state := advancedFilterState{Source: op.Source, Criteria: op.Criteria, Unique: op.Unique}
	old, _ := w.advancedFilterState(ws)
	return w.reshape(Change{Sheet: ws.name, Rng: source, Structural: true}, [2]string{}, func() error {
		if err := w.clearAdvancedFilter(ws, old); err != nil {
			return err
		}
		index, oldIndex := 0, 0
		for row := source.Start.Row + 1; row <= source.End.Row; row++ {
			if index < len(matching) && matching[index] == row {
				index++
				continue
			}
			for oldIndex < len(old.Hidden) && old.Hidden[oldIndex][1] < row {
				oldIndex++
			}
			wasFiltered := oldIndex < len(old.Hidden) && old.Hidden[oldIndex][0] <= row
			if ws.Hidden(true, row) && !wasFiltered {
				continue
			}
			if err := w.file.SetRowVisible(ws.name, row+1, false); err != nil {
				return err
			}
			if n := len(state.Hidden); n > 0 && state.Hidden[n-1][1]+1 == row {
				state.Hidden[n-1][1] = row
			} else {
				state.Hidden = append(state.Hidden, [2]int{row, row})
			}
		}
		data, err := json.Marshal(state)
		if err != nil {
			return err
		}
		return w.file.SetCustomProps(excelize.CustomProperty{Name: advancedFilterProperty(ws), Value: string(data)})
	})
}

func (w *Workbook) clearAdvancedFilter(ws *Sheet, state advancedFilterState) error {
	for _, span := range state.Hidden {
		for row := max(0, span[0]); row <= min(MaxRows-1, span[1]); row++ {
			visible := ws.filter == nil || ws.filter.match(ws, row)
			if err := w.file.SetRowVisible(ws.name, row+1, visible); err != nil {
				return err
			}
		}
	}
	return w.file.SetCustomProps(excelize.CustomProperty{Name: advancedFilterProperty(ws)})
}

func (w *Workbook) copyAdvancedFilter(ws *Sheet, source, criteria Range, at Ref, matching []int) (Op, error) {
	target := ws
	if at.Sheet != "" {
		var err error
		target, err = w.requireSheet(at.Sheet)
		if err != nil {
			return nil, err
		}
	}
	if target.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	width := source.End.Col - source.Start.Col + 1
	region := rectangle(at.Row, at.Col, at.Row+len(matching), at.Col+width-1)
	if !at.Valid() || !region.End.Valid() || target == ws && pivotOverlaps(source, region) ||
		(criteria.Start.Sheet == "" && target == ws || strings.EqualFold(criteria.Start.Sheet, target.name)) && pivotOverlaps(criteria, region) {
		return nil, i18n.Error("sheet.dropdown.filterRanges")
	}
	for _, merge := range target.Merges() {
		if pivotOverlaps(region, merge) {
			return nil, i18n.Error("sheet.dropdown.filterOutputOccupied")
		}
	}
	occupied := false
	target.Iter(region, func(_, _ int, _ Cell) bool { occupied = true; return false })
	if occupied {
		return nil, i18n.Error("sheet.dropdown.filterOutputOccupied")
	}
	rows := make([][]Cell, len(matching)+1)
	for i, row := range append([]int{source.Start.Row}, matching...) {
		values := make([]Cell, width)
		for col := range values {
			values[col] = ws.Cell(row, source.Start.Col+col)
			values[col].Formula = ""
		}
		rows[i] = values
	}
	return (SetCells{Sheet: target.name, At: at, Cells: rows}).Apply(w)
}
