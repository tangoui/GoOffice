package sheet

import (
	"bytes"
	"fmt"
	"image"
	"io"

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

// ImportPicture places a picture as part of loading a worksheet.
func (w *Workbook) ImportPicture(s *Sheet, position Ref, data []byte, x, y, width, height float64) error {
	if !position.Valid() {
		return fmt.Errorf("picture coordinates outside worksheet")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16000 || cfg.Height > 16000 {
		return fmt.Errorf("无法读取图片或图片尺寸过大")
	}
	if width <= 0 {
		width = float64(cfg.Width)
	}
	if height <= 0 {
		height = float64(cfg.Height)
	}
	return w.file.AddPictureFromBytes(s.Name(), FormatRef(position), &excelize.Picture{
		Extension: "." + format, File: data, Format: &excelize.GraphicOptions{
			OffsetX: int(x), OffsetY: int(y), ScaleX: width / float64(cfg.Width), ScaleY: height / float64(cfg.Height),
		},
	})
}

// FinishDrawingImport exposes drawing XML to the workbook's page renderer.
func (w *Workbook) FinishDrawingImport() error {
	_, err := w.file.WriteTo(io.Discard)
	return err
}
