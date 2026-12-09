package shell

import (
	"context"
	"io"
	"path/filepath"
	"strings"

	"gooffice/internal/core/pdf/atomicfile"
	"gooffice/internal/ui/widget"
)

func (s *Shell) exportOfficePDF(build func() ([]byte, error)) {
	if s.pdf.output == nil {
		return
	}
	name := s.ws.Active().Title
	name = strings.TrimSuffix(name, filepath.Ext(name)) + ".pdf"
	path, err := s.pdf.output("导出为 PDF", name, false)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		path += ".pdf"
	}
	if s.ws.FindPath(path) != nil {
		widget.Toast("该文件已在标签中打开")
		return
	}
	data, err := build()
	if err == nil {
		err = atomicfile.Write(context.Background(), path, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
	}
	if err != nil {
		widget.Toast("导出失败：" + err.Error())
		return
	}
	widget.Toast("已导出 PDF")
}

func (s *Shell) exportSheetPDF(x *xlsDocument) {
	if !x.commitBeforeSave() {
		return
	}
	s.exportOfficePDF(func() ([]byte, error) {
		current := x.printView
		defer func() { x.printView = current }()
		x.printView = xlsPrintView{rangeMode: xlsPrintBook, scaling: xlsFitWidth, paper: xlsA4, grid: true}
		x.refreshPrint()
		return makeXLSPrintPDF(x.printView.pages, true, false, false)
	})
}

func (s *Shell) exportSlidesPDF(v *pptDocument) {
	s.exportOfficePDF(func() ([]byte, error) {
		return buildWordPrintPDF(context.Background(), pptHandouts(v, 1, false), false)
	})
}
