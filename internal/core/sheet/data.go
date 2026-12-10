package sheet

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"onepage-office/internal/core/sheet/formula"
)

type SortKey struct {
	Col  int // Absolute zero-based column.
	Desc bool
	By   SortBy
}

type SortBy uint8

const (
	SortByValue SortBy = iota
	SortByFill
	SortByFontColor
)

type SortOp struct {
	Sheet     string
	Rng       Range
	Keys      []SortKey
	HasHeader bool
}

func (op SortOp) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	rng, err := localRange(op.Rng, s)
	if err != nil {
		return nil, err
	}
	for _, key := range op.Keys {
		if key.Col < rng.Start.Col || key.Col > rng.End.Col {
			return nil, errors.New("sort key outside range")
		}
	}
	top, left, bottom, right := rng.Limits()
	if op.HasHeader {
		top++
	}
	if top >= bottom || len(op.Keys) == 0 {
		return nil, nil
	}
	for _, merge := range s.merges {
		mt, ml, mb, mr := merge.Limits()
		if mt <= bottom && mb >= top && ml <= right && mr >= left {
			return nil, errors.New("sort range intersects merged cells")
		}
	}
	order := make([]int, bottom-top+1)
	for i := range order {
		order[i] = top + i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		for _, key := range op.Keys {
			ca, cb := s.Cell(a, key.Col), s.Cell(b, key.Col)
			x, y := ca.Value, cb.Value
			if key.By != SortByValue {
				extract := func(cell Cell) Value {
					style := w.Style(cell.StyleID)
					color := style.Fill
					if key.By == SortByFontColor {
						color = style.Font.Color
					}
					if color == "" {
						return Value{}
					}
					return Value{Kind: String, Str: color}
				}
				x, y = extract(ca), extract(cb)
			}
			if (x.Kind == Empty) != (y.Kind == Empty) {
				if x.Kind == Empty {
					return 1
				}
				return -1
			}
			if diff := compareValues(x, y); diff != 0 {
				if key.Desc {
					return -diff
				}
				return diff
			}
		}
		return 0
	})
	edits := cellEdits{sheet: s.name}
	for i, src := range order {
		dst := top + i
		if dst == src {
			continue
		}
		for col := left; col <= right; col++ {
			cell := s.Cell(src, col)
			cell.Formula = formula.Translate(cell.Formula, dst-src, 0)
			if cell.Formula != "" {
				cell.Value = Value{}
			}
			edits.edits = append(edits.edits, cellEdit{dst, col, cell})
		}
	}
	return edits.Apply(w)
}

func compareValues(a, b Value) int {
	switch {
	case a.Kind != b.Kind:
		return cmp.Compare(a.Kind, b.Kind)
	case a.Kind == Number:
		return cmp.Compare(a.Num, b.Num)
	case a.Kind == Bool:
		if a.Bool == b.Bool {
			return 0
		}
		if a.Bool {
			return 1
		}
		return -1
	default:
		return strings.Compare(strings.ToLower(a.Str), strings.ToLower(b.Str))
	}
}

type SetFilter struct {
	Sheet   string
	Rng     Range    // The first row contains headers.
	Col     int      // Absolute zero-based column.
	Allowed []string // Nil clears the column filter. Empty matches no values.
}

type sheetFilter struct {
	rng     Range
	allowed map[int]map[string]bool
}

// FilterRange reports the persisted auto-filter region.
func (s *Sheet) FilterRange() (Range, bool) {
	if s.filter == nil {
		return Range{}, false
	}
	return s.filter.rng, true
}

func (s *Sheet) FilterAllows(col int, value string) bool {
	return s.filter == nil || s.filter.allowed[col] == nil || s.filter.allowed[col][strings.ToLower(value)]
}

func (s *Sheet) FilteredColumn(col int) bool {
	return s.filter != nil && s.filter.allowed[col] != nil
}

type ClearFilter struct{ Sheet string }

func (op ClearFilter) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil || s.filter == nil {
		return nil, err
	}
	return w.reshape(Change{Sheet: s.name, Structural: true}, [2]string{}, func() error {
		for row := range s.filterHidden {
			if !s.Hidden(true, row) {
				if err := w.file.SetRowVisible(s.name, row+1, true); err != nil {
					return err
				}
			}
		}
		if _, err := w.file.WriteToBuffer(); err != nil {
			return err
		}
		part, found := w.file.Pkg.Load(s.part)
		if !found {
			return fmt.Errorf("missing worksheet part %q", s.part)
		}
		raw := part.([]byte)
		at := bytes.Index(raw, []byte("<autoFilter"))
		if at < 0 {
			return nil
		}
		decoder := xml.NewDecoder(bytes.NewReader(raw[at:]))
		var filter filterXML
		if err := decoder.Decode(&filter); err != nil {
			return err
		}
		out := make([]byte, 0, len(raw)-int(decoder.InputOffset()))
		out = append(out, raw[:at]...)
		out = append(out, raw[at+int(decoder.InputOffset()):]...)
		w.file.Pkg.Store(s.part, out)
		w.file.Sheet.Delete(s.part)
		return nil
	})
}

func (op SetFilter) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	rng, err := localRange(op.Rng, s)
	if err != nil {
		return nil, err
	}
	if op.Col < rng.Start.Col || op.Col > rng.End.Col {
		return nil, errors.New("filter column outside range")
	}
	filter := sheetFilter{rng: rng, allowed: make(map[int]map[string]bool)}
	if s.filter != nil && s.filter.rng == rng {
		filter.allowed = maps.Clone(s.filter.allowed)
	}
	if op.Allowed == nil {
		delete(filter.allowed, op.Col)
	} else {
		allowed := make(map[string]bool, len(op.Allowed))
		for _, value := range op.Allowed {
			allowed[strings.ToLower(value)] = true
		}
		filter.allowed[op.Col] = allowed
	}
	return w.applyFilter(s, filter)
}

// ResetFilterCriteria shows every filtered row while keeping the filter range.
type ResetFilterCriteria struct{ Sheet string }

func (op ResetFilterCriteria) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if state, found := w.advancedFilterState(s); found {
		return w.reshape(Change{Sheet: s.name, Structural: true}, [2]string{}, func() error {
			return w.clearAdvancedFilter(s, state)
		})
	}
	if s.filter == nil || len(s.filter.allowed) == 0 {
		return nil, nil
	}
	return w.applyFilter(s, sheetFilter{rng: s.filter.rng})
}

// ReapplyFilter updates the stored row visibility using the current criteria.
type ReapplyFilter struct{ Sheet string }

func (op ReapplyFilter) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if state, found := w.advancedFilterState(s); found {
		return (AdvancedFilter{Sheet: s.name, Source: state.Source, Criteria: state.Criteria, Unique: state.Unique}).Apply(w)
	}
	if s.filter == nil || len(s.filter.allowed) == 0 {
		return nil, nil
	}
	return w.applyFilter(s, *s.filter)
}

func (w *Workbook) applyFilter(s *Sheet, filter sheetFilter) (Op, error) {
	rng := filter.rng
	return w.reshape(Change{Sheet: s.name, Rng: rng, Structural: true}, [2]string{}, func() error {
		start, end := rng.Start.Row+1, rng.End.Row
		if s.filter != nil {
			start = min(start, s.filter.rng.Start.Row+1)
			end = max(end, s.filter.rng.End.Row)
		}
		for r := start; r <= end; r++ {
			visible := !s.Hidden(true, r) && filter.match(s, r)
			if visible != (!s.hiddenRows[r] && !s.filterHidden[r]) {
				if err := w.file.SetRowVisible(s.name, r+1, visible); err != nil {
					return err
				}
			}
		}
		return w.writeFilter(s, filter)
	})
}

// FilterValues returns distinct column values in their first-seen order.
func (s *Sheet) FilterValues(col int) []string {
	if col < 0 || col >= MaxCols {
		return nil
	}
	rows, _ := s.Bounds()
	start, end := 0, rows-1
	if s.filter != nil {
		start, end = s.filter.rng.Start.Row+1, s.filter.rng.End.Row
	}
	seen := make(map[string]bool)
	var values []string
	for r := start; r <= end; r++ {
		value := valueText(s.Cell(r, col).Value)
		key := strings.ToLower(value)
		if !seen[key] {
			seen[key] = true
			values = append(values, value)
		}
	}
	return values
}

// RowVisible applies both manual hiding and the active value filters.
func (s *Sheet) RowVisible(r int) bool {
	return !s.Hidden(true, r) && (s.filter == nil || s.filter.match(s, r))
}

func (f sheetFilter) match(s *Sheet, r int) bool {
	if r <= f.rng.Start.Row || r > f.rng.End.Row {
		return true
	}
	for col, allowed := range f.allowed {
		if !allowed[strings.ToLower(valueText(s.Cell(r, col).Value))] {
			return false
		}
	}
	return true
}

type filterXML struct {
	XMLName xml.Name          `xml:"autoFilter"`
	Ref     string            `xml:"ref,attr"`
	Columns []filterColumnXML `xml:"filterColumn"`
}
type filterColumnXML struct {
	ID     int              `xml:"colId,attr"`
	Values *filterValuesXML `xml:"filters"`
}
type filterValuesXML struct {
	Blank  bool `xml:"blank,attr,omitempty"`
	Values []struct {
		Value string `xml:"val,attr"`
	} `xml:"filter"`
}

func (s *Sheet) readFilter(src filterXML) error {
	rng, err := ParseRange(src.Ref)
	if err != nil {
		return err
	}
	rng = rectangle(rng.Limits())
	s.filter = &sheetFilter{rng: rng, allowed: make(map[int]map[string]bool)}
	for _, column := range src.Columns {
		if column.Values == nil || column.ID < 0 || column.ID > rng.End.Col-rng.Start.Col {
			continue
		}
		values := make(map[string]bool)
		if column.Values.Blank {
			values[""] = true
		}
		for _, v := range column.Values.Values {
			values[strings.ToLower(v.Value)] = true
		}
		s.filter.allowed[rng.Start.Col+column.ID] = values
	}
	for row := range s.hiddenRows {
		if !s.filter.match(s, row) {
			setIndex(&s.filterHidden, row, true)
			delete(s.hiddenRows, row)
		}
	}
	return nil
}

func (w *Workbook) writeFilter(s *Sheet, filter sheetFilter) error {
	rng := filter.rng
	ref := FormatRef(rng.Start) + ":" + FormatRef(rng.End)
	// Excelize updates the filter range and workbook-defined name. Its public
	// filter API accepts up to two allowed values per column, so write the full
	// OOXML value list to the same worksheet part.
	if err := w.file.AutoFilter(s.name, ref, nil); err != nil {
		return err
	}
	if _, err := w.file.WriteToBuffer(); err != nil {
		return err
	}
	value, ok := w.file.Pkg.Load(s.part)
	if !ok {
		return fmt.Errorf("missing worksheet part %q", s.part)
	}
	data := value.([]byte)
	element := filterXML{Ref: ref}
	for _, col := range slices.Sorted(maps.Keys(filter.allowed)) {
		values := &filterValuesXML{Blank: filter.allowed[col][""]}
		for _, v := range slices.Sorted(maps.Keys(filter.allowed[col])) {
			if v != "" {
				values.Values = append(values.Values, struct {
					Value string `xml:"val,attr"`
				}{v})
			}
		}
		element.Columns = append(element.Columns, filterColumnXML{ID: col - rng.Start.Col, Values: values})
	}
	encoded, err := xml.Marshal(element)
	if err != nil {
		return err
	}
	start := bytes.Index(data, []byte("<autoFilter"))
	if start < 0 {
		return errors.New("missing serialized autoFilter")
	}
	d := xml.NewDecoder(bytes.NewReader(data[start:]))
	var parsed filterXML
	if err := d.Decode(&parsed); err != nil {
		return err
	}
	end := start + int(d.InputOffset())
	update := make([]byte, 0, len(data)+len(encoded))
	update = append(update, data[:start]...)
	update = append(update, encoded...)
	update = append(update, data[end:]...)
	w.file.Pkg.Store(s.part, update)
	w.file.Sheet.Delete(s.part)
	return nil
}

// shiftFilter normalizes value-list filters after the spreadsheet library's
// structural edit. The library can drop a one-column filter during insertion.
func (w *Workbook) shiftFilter(s *Sheet, axis formula.Axis, at, shift int) error {
	old := s.filter
	if old == nil || len(old.allowed) == 0 {
		return nil
	}
	first, last := old.rng.Start, old.rng.End
	if axis == formula.RowAxis && shift < 0 && first.Row >= at && first.Row < at-shift {
		return nil // Deleting the header removes the filter.
	}
	text := formula.Shift(FormatRef(first)+":"+FormatRef(last), s.name, axis, at, shift)
	if text == "#REF!" {
		return nil
	}
	rng, err := ParseRange(text)
	if err != nil {
		return err
	}
	filter := sheetFilter{rng: rng, allowed: make(map[int]map[string]bool)}
	for col, allowed := range old.allowed {
		if axis == formula.ColAxis {
			var keep bool
			col, keep = shiftedIndex(col, at, shift)
			if !keep {
				continue
			}
		}
		filter.allowed[col] = allowed
	}
	for row := first.Row + 1; row <= last.Row; row++ {
		dest := row
		if axis == formula.RowAxis {
			var keep bool
			dest, keep = shiftedIndex(row, at, shift)
			if !keep {
				continue
			}
		}
		visible := !s.Hidden(true, row)
		if visible {
			for col := range old.allowed {
				if axis == formula.ColAxis {
					if _, keep := shiftedIndex(col, at, shift); !keep {
						continue
					}
				}
				if !old.allowed[col][strings.ToLower(valueText(s.Cell(row, col).Value))] {
					visible = false
					break
				}
			}
		}
		if err := w.file.SetRowVisible(s.name, dest+1, visible); err != nil {
			return err
		}
	}
	return w.writeFilter(s, filter)
}

func shiftedIndex(index, at, shift int) (int, bool) {
	if index < at {
		return index, true
	}
	if shift < 0 && index < at-shift {
		return 0, false
	}
	return index + shift, true
}

// syncFilterRows updates XLSX's explicit hidden-row flags when edits changed
// which rows match an existing value filter.
func (w *Workbook) syncFilterRows(ctx context.Context) error {
	for _, s := range w.sheets {
		if s.filter == nil || len(s.filter.allowed) == 0 {
			continue
		}
		for row := s.filter.rng.Start.Row + 1; row <= s.filter.rng.End.Row; row++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			filtered := !s.filter.match(s, row)
			if filtered == s.filterHidden[row] || s.hiddenRows[row] {
				continue
			}
			if err := w.file.SetRowVisible(s.name, row+1, !filtered); err != nil {
				return err
			}
			if filtered {
				setIndex(&s.filterHidden, row, true)
			} else {
				delete(s.filterHidden, row)
			}
		}
	}
	return nil
}
