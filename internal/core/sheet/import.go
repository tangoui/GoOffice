package sheet

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// ImportSheet appends a worksheet to a workbook being populated by a format
// reader. The first import replaces the empty default sheet.
func (w *Workbook) ImportSheet(name string, first bool) (*Sheet, error) {
	if first {
		s := w.sheets[0]
		if err := w.file.SetSheetName(s.name, name); err != nil {
			return nil, err
		}
		s.name = name
		return s, nil
	}
	if w.Sheet(name) != nil {
		return nil, fmt.Errorf("duplicate worksheet %q", name)
	}
	i, err := w.file.NewSheet(name)
	if err != nil {
		return nil, err
	}
	s := newSheet(name)
	s.part = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
	w.sheets = append(w.sheets, s)
	return s, nil
}

// ImportCell populates a cell without adding entries to the undo history.
func (w *Workbook) ImportCell(s *Sheet, row, column int, cell Cell) error {
	return w.writeCell(s, row, column, cell)
}

// ImportStyle creates a workbook-local ID for the given format.
func (w *Workbook) ImportStyle(s Style) (int, error) {
	style := excelize.Style{
		Font: &excelize.Font{Family: s.Font.Name, Size: s.Font.Size, Bold: s.Font.Bold,
			Italic: s.Font.Italic, Underline: s.Font.Underline, Strike: s.Font.Strike, Color: s.Font.Color},
		Alignment: &excelize.Alignment{Horizontal: s.HAlign, Vertical: s.VAlign, WrapText: s.Wrap},
	}
	if s.Fill != "" {
		style.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{s.Fill}}
	}
	if s.NumFmt != "" {
		style.CustomNumFmt = &s.NumFmt
	}
	return w.file.NewStyle(&style)
}

// MarkSaved records that another format adapter has saved the current revision.
func (w *Workbook) MarkSaved() { w.history.saved = w.history.revision }
