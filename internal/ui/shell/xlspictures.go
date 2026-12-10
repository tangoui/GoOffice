package shell

import (
	"context"
	"errors"
	"os"

	"github.com/tangoui/tango/sys/dialog"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/sheetview"
)

func (s *Shell) insertXLSPictures(x *xlsDocument, exportPDF bool) error {
	if s.xlsPickPictures == nil {
		return nil
	}
	key := "sheet.dropdown.batchPictures"
	if exportPDF {
		key = "sheet.dropdown.picturesToPDF"
	}
	title := i18n.T(key)
	paths, err := s.xlsPickPictures(title)
	if errors.Is(err, dialog.ErrCanceled) || err == nil && len(paths) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	data := make([][]byte, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.Size() > 32<<20 {
			return i18n.Error("shell.open.thePictureMustBe32MbOrSmaller")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		data = append(data, raw)
	}
	if exportPDF {
		if s.pdf.output == nil {
			return nil
		}
		path, err := s.pdf.output(title, "Pictures.pdf", false)
		if errors.Is(err, dialog.ErrCanceled) || err == nil && path == "" {
			return nil
		}
		if err != nil {
			return err
		}
		return sheet.PicturesToPDF(context.Background(), path, data)
	}
	ws, view := x.current()
	at := view.Active()
	ops := make([]sheet.InsertSheetPicture, 0, len(data))
	for _, raw := range data {
		if !at.Valid() {
			return i18n.Error("sheet.clipboard.thePasteRangeWentBeyondTheWorksheetAnd")
		}
		ops = append(ops, sheet.InsertSheetPicture{Sheet: ws.Name(), At: at, Data: raw})
		for height := float32(0); height < 250 && at.Row < sheet.MaxRows; at.Row++ {
			if ws.RowVisible(at.Row) {
				height += sheetview.RowPixels(ws, at.Row)
			}
		}
	}
	return x.mutate(sheet.InsertSheetPictures{Pictures: ops})
}
