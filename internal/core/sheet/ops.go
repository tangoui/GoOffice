package sheet

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/sheet/formula"
)

type SetCells struct {
	Sheet string
	At    Ref
	Cells [][]Cell
}

type cellEdit struct {
	row, col int
	cell     Cell
}

type cellEdits struct {
	sheet string
	edits []cellEdit
}

func (op SetCells) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if !op.At.Valid() || len(op.Cells) > MaxRows-op.At.Row {
		return nil, errors.New("paste starts or ends outside the worksheet")
	}
	edits := cellEdits{sheet: s.name}
	for r, row := range op.Cells {
		if len(row) > MaxCols-op.At.Col {
			return nil, errors.New("paste ends outside the worksheet")
		}
		for c, cell := range row {
			cell.Formula = strings.TrimPrefix(cell.Formula, "=")
			edits.edits = append(edits.edits, cellEdit{op.At.Row + r, op.At.Col + c, cell})
		}
	}
	return edits.Apply(w)
}

func (op cellEdits) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.sheet)
	if err != nil {
		return nil, err
	}
	styleIDs := make(map[int]bool)
	for _, edit := range op.edits {
		if edit.cell.Value.Kind > Error || (edit.cell.Value.Kind == Number && (math.IsNaN(edit.cell.Value.Num) || math.IsInf(edit.cell.Value.Num, 0))) {
			return nil, errors.New("invalid spreadsheet value")
		}
		if id := edit.cell.StyleID; id != 0 && !styleIDs[id] {
			if _, err := w.file.GetStyle(id); err != nil {
				return nil, err
			}
			styleIDs[id] = true
		}
	}
	inverse := cellEdits{sheet: s.name, edits: make([]cellEdit, 0, len(op.edits))}
	top, left, bottom, right := MaxRows, MaxCols, -1, -1
	for _, edit := range op.edits {
		r, c := edit.row, edit.col
		before := s.cells[r].get(c)
		if before == edit.cell {
			continue
		}
		inverse.edits = append(inverse.edits, cellEdit{r, c, before})
		if err := w.writeCell(s, r, c, edit.cell); err != nil {
			for i := len(inverse.edits) - 1; i >= 0; i-- {
				undo := inverse.edits[i]
				err = errors.Join(err, w.writeCell(s, undo.row, undo.col, undo.cell))
			}
			return nil, err
		}
		top, left, bottom, right = min(top, r), min(left, c), max(bottom, r), max(right, c)
	}
	if bottom < 0 {
		return nil, nil
	}
	w.changed(Change{Sheet: s.name, Rng: rectangle(top, left, bottom, right)})
	return inverse, nil
}

// StylePatch sets only fields with non-nil pointers.
type StylePatch struct {
	FontName              *string
	FontSize              *float64
	Bold                  *bool
	Italic                *bool
	Underline             *string
	Strike                *bool
	FontColor             *string
	Fill                  *string
	Border                *[4]BorderSide
	RangeBorder           *RangeBorder
	HAlign                *string
	VAlign                *string
	Wrap                  *bool
	NumFmt                *string
	Indent                *int
	TextRotation          *int
	Locked, FormulaHidden *bool
}

type SetStyle struct {
	Sheet string
	Rng   Range
	Patch StylePatch
}

func (op SetStyle) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	rng, err := localRange(op.Rng, s)
	if err != nil {
		return nil, err
	}
	edits := cellEdits{sheet: s.name}
	type styleKey struct {
		id    int
		edges [4]bool
	}
	ids := make(map[styleKey]int)
	for r := rng.Start.Row; r <= rng.End.Row; r++ {
		for c := rng.Start.Col; c <= rng.End.Col; c++ {
			cell := s.Cell(r, c)
			key := styleKey{id: cell.StyleID}
			if op.Patch.RangeBorder != nil {
				key.edges = op.Patch.RangeBorder.edges(rng, r, c)
				if key.edges == ([4]bool{}) && op.Patch == (StylePatch{RangeBorder: op.Patch.RangeBorder}) {
					continue
				}
			}
			id, ok := ids[key]
			if !ok {
				style, err := w.file.GetStyle(cell.StyleID)
				if err != nil {
					return nil, err
				}
				op.Patch.apply(style)
				if border := op.Patch.RangeBorder; border != nil {
					style.Border = applyRangeBorder(style.Border, key.edges, border.Line)
				}
				id, err = w.newCellStyle(style)
				if err != nil {
					return nil, err
				}
				ids[key] = id
			}
			cell.StyleID = id
			edits.edits = append(edits.edits, cellEdit{r, c, cell})
		}
	}
	return edits.Apply(w)
}

// RangeBorder applies a line to the specified edges of a selection.
type RangeBorder struct {
	Line      BorderSide
	Perimeter [4]bool // Left, right, top, bottom.
	Inside    bool
}

func (b RangeBorder) edges(rng Range, row, col int) [4]bool {
	outside := [4]bool{
		col == rng.Start.Col, col == rng.End.Col,
		row == rng.Start.Row, row == rng.End.Row,
	}
	for i, edge := range outside {
		outside[i] = edge && b.Perimeter[i] || !edge && b.Inside
	}
	return outside
}

func applyRangeBorder(borders []excelize.Border, edges [4]bool, line BorderSide) []excelize.Border {
	borders = slices.Clone(borders)
	for i, name := range borderNames {
		if !edges[i] {
			continue
		}
		borders = slices.DeleteFunc(borders, func(b excelize.Border) bool { return b.Type == name })
		if line.Style != 0 {
			borders = append(borders, excelize.Border{Type: name, Color: line.Color, Style: line.Style})
		}
	}
	return borders
}

func (patch StylePatch) apply(s *excelize.Style) {
	if s.Font == nil {
		s.Font = &excelize.Font{}
	}
	if s.Alignment == nil {
		s.Alignment = &excelize.Alignment{}
	}
	setIf(&s.Font.Family, patch.FontName)
	setIf(&s.Font.Size, patch.FontSize)
	setIf(&s.Font.Bold, patch.Bold)
	setIf(&s.Font.Italic, patch.Italic)
	setIf(&s.Font.Underline, patch.Underline)
	setIf(&s.Font.Strike, patch.Strike)
	if patch.FontColor != nil {
		s.Font.Color, s.Font.ColorTheme, s.Font.ColorIndexed, s.Font.ColorTint = *patch.FontColor, nil, 0, 0
	}
	setIf(&s.Alignment.Horizontal, patch.HAlign)
	setIf(&s.Alignment.Vertical, patch.VAlign)
	setIf(&s.Alignment.WrapText, patch.Wrap)
	setIf(&s.Alignment.Indent, patch.Indent)
	setIf(&s.Alignment.TextRotation, patch.TextRotation)
	if patch.Locked != nil || patch.FormulaHidden != nil {
		if s.Protection == nil {
			s.Protection = &excelize.Protection{Locked: true}
		}
		setIf(&s.Protection.Locked, patch.Locked)
		setIf(&s.Protection.Hidden, patch.FormulaHidden)
	}
	if patch.Fill != nil {
		s.Fill = excelize.Fill{}
		if *patch.Fill != "" {
			s.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{*patch.Fill}}
		}
	}
	if patch.Border != nil {
		s.Border = nil
		for i, b := range patch.Border {
			if b.Style != 0 {
				s.Border = append(s.Border, excelize.Border{Type: borderNames[i], Color: b.Color, Style: b.Style})
			}
		}
	}
	if patch.NumFmt != nil {
		s.NumFmt, s.CustomNumFmt = 0, nil
		if *patch.NumFmt != "" && *patch.NumFmt != "General" {
			s.CustomNumFmt = patch.NumFmt
		}
	}
}

func setIf[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

type InsertRows struct {
	Sheet string
	At, N int
}

type DeleteRows struct {
	Sheet string
	At, N int
}

type InsertCols struct {
	Sheet string
	At, N int
}

type DeleteCols struct {
	Sheet string
	At, N int
}

func (op InsertRows) Apply(w *Workbook) (Op, error) {
	return w.resizeGrid(op.Sheet, true, op.At, op.N, true)
}

func (op DeleteRows) Apply(w *Workbook) (Op, error) {
	return w.resizeGrid(op.Sheet, true, op.At, op.N, false)
}

func (op InsertCols) Apply(w *Workbook) (Op, error) {
	return w.resizeGrid(op.Sheet, false, op.At, op.N, true)
}

func (op DeleteCols) Apply(w *Workbook) (Op, error) {
	return w.resizeGrid(op.Sheet, false, op.At, op.N, false)
}

func (w *Workbook) resizeGrid(name string, rows bool, at, n int, insert bool) (Op, error) {
	s, err := w.requireSheet(name)
	if err != nil {
		return nil, err
	}
	limit := MaxCols
	if rows {
		limit = MaxRows
	}
	if at < 0 || at >= limit || n <= 0 || n > limit-at {
		return nil, errors.New("row or column edit exceeds worksheet limits")
	}
	if insert {
		usedRows, usedCols := s.Bounds()
		if (rows && usedRows > limit-n && usedRows > at) || (!rows && usedCols > limit-n && usedCols > at) {
			return nil, errors.New("insertion would move data outside the worksheet")
		}
	}
	shift := n
	if !insert {
		shift = -n
	}
	axis := formula.ColAxis
	if rows {
		axis = formula.RowAxis
	}
	return w.reshape(Change{Sheet: s.name, Structural: true}, [2]string{}, func() error {
		if err := w.resizeExcelize(s.name, rows, at, n, insert); err != nil {
			return err
		}
		if err := w.rewriteFormulas(func(ref Ref, expression string) (Ref, string, bool) {
			newRef := ref
			if ref.Sheet == s.name {
				index := &newRef.Col
				if rows {
					index = &newRef.Row
				}
				if !insert && *index >= at && *index < at+n {
					return ref, expression, false
				}
				if (insert && *index >= at) || (!insert && *index >= at+n) {
					*index += shift
				}
			}
			return newRef, formula.ShiftFrom(expression, ref.Sheet, s.name, axis, at, shift), true
		}); err != nil {
			return err
		}
		return w.shiftFilter(s, axis, at, shift)
	})
}

func (w *Workbook) resizeExcelize(name string, rows bool, at, n int, insert bool) error {
	switch {
	case rows && insert:
		return w.file.InsertRows(name, at+1, n)
	case !rows && insert:
		return w.file.InsertCols(name, columnName(at), n)
	default:
		for range n {
			var err error
			if rows {
				err = w.file.RemoveRow(name, at+1)
			} else {
				err = w.file.RemoveCol(name, columnName(at))
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func (w *Workbook) rewriteFormulas(rewrite func(Ref, string) (Ref, string, bool)) error {
	for _, sheet := range w.sheets {
		for row, cells := range sheet.cells {
			for col, cell := range cells.each {
				if cell.Formula == "" {
					continue
				}
				ref := Ref{Sheet: sheet.name, Row: row, Col: col}
				dest, expression, keep := rewrite(ref, cell.Formula)
				if !keep {
					continue
				}
				axis := FormatRef(Ref{Row: dest.Row, Col: dest.Col})
				current, err := w.file.GetCellFormula(dest.Sheet, axis)
				if err != nil {
					return err
				}
				if current != expression {
					if err := w.file.SetCellFormula(dest.Sheet, axis, expression); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

type Merge struct {
	Sheet string
	Rng   Range
}

type Unmerge struct {
	Sheet string
	Rng   Range
}

func (op Merge) Apply(w *Workbook) (Op, error) {
	return w.merge(op.Sheet, op.Rng, true)
}

func (op Unmerge) Apply(w *Workbook) (Op, error) {
	return w.merge(op.Sheet, op.Rng, false)
}

func (w *Workbook) merge(name string, rng Range, merge bool) (Op, error) {
	s, err := w.requireSheet(name)
	if err != nil {
		return nil, err
	}
	rng, err = localRange(rng, s)
	if err != nil {
		return nil, err
	}
	if merge && rng.Start == rng.End {
		return nil, errors.New("merging requires multiple cells")
	}
	return w.reshape(Change{Sheet: s.name, Rng: rng, Structural: true}, [2]string{}, func() error {
		if merge {
			return w.file.MergeCell(s.name, FormatRef(rng.Start), FormatRef(rng.End))
		}
		return w.file.UnmergeCell(s.name, FormatRef(rng.Start), FormatRef(rng.End))
	})
}

// FillUnmergedCells copies the upper-left content into every cell in the
// former merge while preserving each destination's formatting.
type FillUnmergedCells struct {
	Sheet  string
	Region Range
}

func (op FillUnmergedCells) Apply(w *Workbook) (Op, error) {
	s, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	rng, err := localRange(op.Region, s)
	if err != nil {
		return nil, err
	}
	top, left, bottom, right := rng.Limits()
	if bottom-top+1 > maxArrayCells/(right-left+1) {
		return nil, errors.New("merged region exceeds the fill limit")
	}
	source := s.Cell(top, left)
	if source.Formula == "" && source.Value.Kind == Empty {
		return nil, nil
	}
	edits := cellEdits{sheet: s.name}
	for row := top; row <= bottom; row++ {
		for col := left; col <= right; col++ {
			if row == top && col == left {
				continue
			}
			cell := s.Cell(row, col)
			cell.Value, cell.Formula = source.Value, source.Formula
			if source.Formula != "" {
				cell.Formula = formula.Translate(source.Formula, row-top, col-left)
				cell.Value = Value{}
			}
			edits.edits = append(edits.edits, cellEdit{row, col, cell})
		}
	}
	return edits.Apply(w)
}

type SetDefaultColumnWidth struct {
	Sheet string
	Width float64
}

func (op SetDefaultColumnWidth) Apply(w *Workbook) (Op, error) {
	if math.IsNaN(op.Width) || op.Width <= 0 || op.Width > 255 {
		return nil, errors.New("standard column width must be between 0 and 255")
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		return w.file.SetSheetProps(name, &excelize.SheetPropsOptions{DefaultColWidth: &op.Width})
	})
}

type SetColWidth struct {
	Sheet string
	Col   int
	Width float64
}

func (op SetColWidth) Apply(w *Workbook) (Op, error) {
	if op.Col < 0 || op.Col >= MaxCols || math.IsNaN(op.Width) || op.Width < 0 || op.Width > 255 {
		return nil, errors.New("invalid column or width")
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		col := columnName(op.Col)
		return w.file.SetColWidth(name, col, col, op.Width)
	})
}

type SetRowHeight struct {
	Sheet  string
	Row    int
	Height float64
}

type SetAxisSize struct {
	Sheet       string
	Row         bool
	First, Last int
	Size        float64
}

func (op SetAxisSize) Apply(w *Workbook) (Op, error) {
	limit, maxSize := MaxCols, 255.0
	if op.Row {
		limit, maxSize = MaxRows, 409
	}
	if op.First < 0 || op.Last < op.First || op.Last >= limit || math.IsNaN(op.Size) || op.Size < 0 || op.Size > maxSize {
		return nil, errors.New("invalid worksheet axis size")
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		if !op.Row {
			return w.file.SetColWidth(name, columnName(op.First), columnName(op.Last), op.Size)
		}
		for i := op.First; i <= op.Last; i++ {
			if err := w.file.SetRowHeight(name, i+1, op.Size); err != nil {
				return err
			}
		}
		return nil
	})
}

type SetAxisHidden struct {
	Sheet       string
	Row, Hidden bool
	First, Last int
}

func (op SetAxisHidden) Apply(w *Workbook) (Op, error) {
	limit := MaxCols
	if op.Row {
		limit = MaxRows
	}
	if op.First < 0 || op.Last < op.First || op.Last >= limit {
		return nil, errors.New("invalid worksheet axis range")
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		if !op.Row {
			return w.file.SetColVisible(name, columnName(op.First)+":"+columnName(op.Last), !op.Hidden)
		}
		for i := op.First; i <= op.Last; i++ {
			if err := w.file.SetRowVisible(name, i+1, !op.Hidden); err != nil {
				return err
			}
		}
		return nil
	})
}

func (op SetRowHeight) Apply(w *Workbook) (Op, error) {
	if op.Row < 0 || op.Row >= MaxRows || math.IsNaN(op.Height) || op.Height < 0 || op.Height > 409 {
		return nil, errors.New("invalid row or height")
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		return w.file.SetRowHeight(name, op.Row+1, op.Height)
	})
}

type SetHidden struct {
	Sheet  string
	IsRow  bool
	Index  int
	Hidden bool
}

func (op SetHidden) Apply(w *Workbook) (Op, error) {
	limit := MaxCols
	if op.IsRow {
		limit = MaxRows
	}
	if op.Index < 0 || op.Index >= limit {
		return nil, errors.New("row or column index outside worksheet")
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		if op.IsRow {
			return w.file.SetRowVisible(name, op.Index+1, !op.Hidden)
		}
		return w.file.SetColVisible(name, columnName(op.Index), !op.Hidden)
	})
}

type SetFreeze struct {
	Sheet      string
	Rows, Cols int
}

func (op SetFreeze) Apply(w *Workbook) (Op, error) {
	ref := Ref{Row: op.Rows, Col: op.Cols}
	if !ref.Valid() {
		return nil, errors.New("freeze boundary outside worksheet")
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		pane := excelize.Panes{}
		if op.Rows != 0 || op.Cols != 0 {
			pane = excelize.Panes{Freeze: true, XSplit: op.Cols, YSplit: op.Rows, TopLeftCell: FormatRef(ref)}
			switch {
			case op.Cols == 0:
				pane.ActivePane = "bottomLeft"
			case op.Rows == 0:
				pane.ActivePane = "topRight"
			default:
				pane.ActivePane = "bottomRight"
			}
		}
		return w.file.SetPanes(name, &pane)
	})
}

func (w *Workbook) sheetLayout(name string, fn func(string) error) (Op, error) {
	s, err := w.requireSheet(name)
	if err != nil {
		return nil, err
	}
	return w.reshape(Change{Sheet: s.name, Structural: true}, [2]string{}, func() error {
		return fn(s.name)
	})
}

type AddSheet struct{ Name string }

func (op AddSheet) Apply(w *Workbook) (Op, error) {
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	if w.Sheet(op.Name) != nil {
		return nil, fmt.Errorf("worksheet %q already exists", op.Name)
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		_, err := w.file.NewSheet(op.Name)
		return err
	})
}

type DeleteSheet struct{ Name string }

func (op DeleteSheet) Apply(w *Workbook) (Op, error) {
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	s, err := w.requireSheet(op.Name)
	if err != nil {
		return nil, err
	}
	if len(w.sheets) <= 1 {
		return nil, errors.New("cannot delete the last worksheet")
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		if err := w.file.DeleteSheet(s.name); err != nil {
			return err
		}
		return w.rewriteFormulas(func(ref Ref, expression string) (Ref, string, bool) {
			return ref, formula.Rename(expression, s.name, ""), ref.Sheet != s.name
		})
	})
}

type RenameSheet struct{ From, To string }

func (op RenameSheet) Apply(w *Workbook) (Op, error) {
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	s, err := w.requireSheet(op.From)
	if err != nil {
		return nil, err
	}
	if old := w.Sheet(op.To); old != nil && old != s {
		return nil, fmt.Errorf("worksheet %q already exists", op.To)
	}
	return w.reshape(Change{Structural: true}, [2]string{s.name, op.To}, func() error {
		if err := w.file.SetSheetName(s.name, op.To); err != nil {
			return err
		}
		return w.rewriteFormulas(func(ref Ref, expression string) (Ref, string, bool) {
			if ref.Sheet == s.name {
				ref.Sheet = op.To
			}
			return ref, formula.Rename(expression, s.name, op.To), true
		})
	})
}

type MoveSheet struct {
	Name  string
	Index int
}

func (op MoveSheet) Apply(w *Workbook) (Op, error) {
	if w.structureLocked {
		return nil, ErrWorkbookStructureLocked
	}
	s, err := w.requireSheet(op.Name)
	if err != nil {
		return nil, err
	}
	if op.Index < 0 || op.Index >= len(w.sheets) {
		return nil, errors.New("worksheet index outside workbook")
	}
	from := slices.Index(w.sheets, s)
	if op.Index == from {
		return nil, nil
	}
	return w.reshape(Change{Structural: true}, [2]string{}, func() error {
		if op.Index < from {
			return w.file.MoveSheet(s.name, w.sheets[op.Index].name)
		}
		for _, next := range w.sheets[from+1 : op.Index+1] {
			if err := w.file.MoveSheet(next.name, s.name); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *Workbook) requireSheet(name string) (*Sheet, error) {
	s := w.Sheet(name)
	if s == nil {
		return nil, fmt.Errorf("unknown worksheet %q", name)
	}
	return s, nil
}

func localRange(rng Range, sheet *Sheet) (Range, error) {
	for _, ref := range []Ref{rng.Start, rng.End} {
		if !ref.Valid() || (ref.Sheet != "" && !strings.EqualFold(ref.Sheet, sheet.name)) {
			return Range{}, errors.New("range is outside the worksheet")
		}
	}
	return rectangle(rng.Limits()), nil
}

func rectangle(top, left, bottom, right int) Range {
	return Range{Start: Ref{Row: top, Col: left}, End: Ref{Row: bottom, Col: right}}
}

func columnName(c int) string {
	name, _ := excelize.ColumnNumberToName(c + 1)
	return name
}
