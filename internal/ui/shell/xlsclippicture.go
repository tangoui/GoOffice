package shell

import (
	"bytes"
	"image/png"
	"math"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/theme"
)

func (s *Shell) copyXLSPicture(x *xlsDocument) error {
	if s.xlsWritePicture == nil {
		return i18n.Error("sheet.dropdown.emptyPictureClipboard")
	}
	data, err := x.captureXLSSelection()
	if err != nil {
		return err
	}
	if err := s.xlsWritePicture(data); err != nil {
		return err
	}
	x.clip = nil
	return nil
}

func (s *Shell) pasteXLSPicture(x *xlsDocument) error {
	if s.xlsReadPicture == nil {
		return i18n.Error("sheet.dropdown.emptyPictureClipboard")
	}
	data, err := s.xlsReadPicture()
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return i18n.Error("sheet.dropdown.emptyPictureClipboard")
	}
	ws, view := x.current()
	return x.mutate(sheet.InsertSheetPicture{Sheet: ws.Name(), At: view.Active(), Data: data})
}

func (x *xlsDocument) captureXLSSelection() ([]byte, error) {
	ws, view := x.current()
	top, left, bottom, right := view.Primary().Limits()
	rows, cols := ws.Bounds()
	if bottom == sheet.MaxRows-1 {
		bottom = max(top, rows-1)
	}
	if right == sheet.MaxCols-1 {
		right = max(left, cols-1)
	}
	page := xlsPrintPage{ws: ws, book: x.book, scale: 1}
	for col := left; col <= right; col++ {
		if width := xlsPrintColumnWidth(ws, col); !ws.Hidden(false, col) && width > 0 {
			page.columns = append(page.columns, xlsPrintTrack{index: col, size: width})
			page.width += width
		}
	}
	for row := top; row <= bottom; row++ {
		if height := float32(ws.RowHeight(row) * 4 / 3); ws.RowVisible(row) && height > 0 {
			page.rows = append(page.rows, xlsPrintTrack{index: row, size: height})
			page.height += height
		}
	}
	if page.width <= 0 || page.height <= 0 || page.width > 12000 || page.height > 12000 || page.width*page.height > 24_000_000 {
		return nil, i18n.Error("sheet.clipboard.theCopyRangeIsTooLarge")
	}
	driver := ui.NewDriver(func(c *ui.Context) {
		ui.Div(c, layout.Fill()).Bg(theme.Light().Paper).Paint(func(l *paint.List, r geom.Rect) {
			paintXLSPrintCells(c, l, r, page, !view.hideGrid, false, false)
		})
	}, ui.DriverOptions{Width: float32(math.Ceil(float64(page.width))), Height: float32(math.Ceil(float64(page.height)))})
	defer driver.Runner().Close()
	raw := driver.Frame()
	var pngImage bytes.Buffer
	if err := png.Encode(&pngImage, raw); err != nil {
		return nil, err
	}
	return pngImage.Bytes(), nil
}
