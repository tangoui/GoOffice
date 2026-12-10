package shell

import (
	"bytes"
	"context"
	"io"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/tangoui/tango/sys/dialog"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) pptImagePDFMenuItem() widget.MenuItem {
	return widget.MenuItem{
		Label: i18n.T("slides.dropdown.insert.photoPDF"), Icon: "pdf",
		Disabled: s.pdf.pickImage == nil || s.pptSave.media.app == nil,
		Run:      s.pptImagePDF,
	}
}

func (s *Shell) pptImagePDF() {
	data, err := s.pdf.pickImage()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	w := &s.pptSave.media
	name, err := dialog.Save(w.app, dialog.FileOptions{Parent: w.surface, Title: i18n.T("slides.dropdown.insert.photoPDF"),
		Filename: "picture.pdf", Filters: []dialog.FileFilter{{Name: "PDF", Patterns: []string{"*.pdf"}}}})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	ctx := context.Background()
	if err := atomicfile.Write(ctx, name, func(dst io.Writer) error {
		return api.ImportImages(ctx, nil, dst, []io.Reader{bytes.NewReader(data)}, nil, nil)
	}); err != nil {
		widget.Toast(err.Error())
	}
}
