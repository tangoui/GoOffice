package shell

import (
	"bytes"
	"context"
	"image"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/ocr"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfPictureOCR struct {
	open, busy bool
	text       string
	language   string
	err        string
	cancel     context.CancelFunc
}

func (s *Shell) registerPDFParityConversion(add func(command.Command)) {
	add(command.Command{ID: "pd:searchable", Label: i18n.T("pdf.parity.searchable"), Enabled: s.pdfEditable, Run: func(string) {
		s.openPDFTools("ocr")
	}})
	add(command.Command{ID: "pd:picturetext", Label: i18n.T("pdf.parity.pictureText"), Enabled: s.pdfEditable, Run: func(string) {
		v := s.activePDF()
		v.pictureOCR = pdfPictureOCR{open: true, language: "chi_sim+eng"}
	}})
	add(command.Command{ID: "pd:to-ofd", Label: i18n.T("pdf.parity.toOFD"), Enabled: s.pdfEditable, Run: func(string) {
		s.exportPDFAsOFD(s.activePDF())
	}})
	add(command.Command{ID: "pd:ofd-to-pdf", Label: i18n.T("pdf.parity.toPDF"), Enabled: func() bool {
		v := s.activePDF()
		return v != nil && v.fixed != nil
	}, Run: func(string) { s.exportOfficePDF() }})
}

func (s *Shell) drawPDFPictureOCR(c *ui.Context, v *pdfDocument) {
	d := &v.pictureOCR
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.parity.pictureText"), Width: 500, Centered: true,
		OK: i18n.T("ribbon.toolbar.copy"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					ui.Select(c, &d.language, []ui.Option{
						{Value: "chi_sim+eng", Label: i18n.T("pdf.ocr.simplifiedChineseEnglish")},
						{Value: "chi_tra+eng", Label: i18n.T("pdf.ocr.traditionalChineseEnglish")},
						{Value: "eng", Label: i18n.T("pdf.ocr.englishOnly")},
					}).A11yLabel(i18n.T("pdf.parity.ocrLanguage"))
					if ui.Button(c, i18n.T("ribbon.toolbar.addPicture")).Disabled(d.busy || s.pdf.pickImage == nil).Clicked() {
						s.runPDFPictureOCR(d)
					}
				}, layout.Middle(), layout.Gap(8))
				if d.busy {
					label(c, i18n.T("pdf.parity.recognizing"), 12, s.palette().Ink2)
				}
				if d.err != "" {
					label(c, d.err, 12, s.palette().Err)
				}
				ui.TextArea(c, &d.text).ReadOnly().A11yLabel(i18n.T("pdf.parity.pictureText")).Layout(layout.H(170))
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			if d.text != "" && !d.busy {
				c.Window().WriteClipboard(d.text)
			}
			return false
		}}, &d.open)
	if !d.open && d.cancel != nil {
		d.cancel()
	}
}

func (s *Shell) runPDFPictureOCR(d *pdfPictureOCR) {
	raw, err := s.pdf.pickImage()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel, d.busy, d.text, d.err = cancel, true, "", ""
	language := d.language
	work := func() {
		defer cancel()
		value, err := recognizePDFPicture(ctx, raw, language)
		finish := func() {
			d.busy, d.cancel = false, nil
			if err != nil {
				d.err = err.Error()
				return
			}
			d.text = value
		}
		if s.pdf.post != nil {
			s.pdf.post(finish)
		} else {
			finish()
		}
	}
	if s.pdf.post != nil {
		go work()
	} else {
		work()
	}
}

func recognizePDFPicture(ctx context.Context, raw []byte, language string) (string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 24_000_000/cfg.Height {
		return "", i18n.Error("pdf.parity.ocrPictureTooLarge")
	}
	im, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	models, err := pdfOCRModels()
	if err != nil {
		return "", err
	}
	if err := models.Fetch(ctx, language, nil); err != nil {
		return "", err
	}
	lines, err := (ocr.Tesseract{Models: models}).Recognize(ctx, im, language)
	if err != nil {
		return "", err
	}
	text := make([]string, len(lines))
	for i, line := range lines {
		text[i] = line.Text
	}
	return strings.Join(text, "\n"), nil
}
