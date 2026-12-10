package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ofd"
	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) bindOFDOutput(app *tango.App, surface *tango.Surface) {
	s.ofdOutput = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{
			Parent: surface, Title: i18n.T("shell.filemenu.exportAsOfd"), Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{{Name: i18n.T("shell.ofd.ofdFixedLayoutDocument"), Patterns: []string{"*.ofd"}}},
		})
	}
}

func loadFixedLayout(ctx context.Context, path, password string, quick bool) (*pdfDocument, error) {
	if extension(path) != ".ofd" {
		return loadPDF(ctx, path, password, quick)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	doc, err := ofd.Open(path)
	if err != nil {
		return nil, err
	}
	session := pdfview.OpenReadOnly(doc)
	view := &pdfDocument{
		View:  pdfview.View{Session: session},
		bytes: info.Size(), fixed: doc,
		renderer: pdfRenderer{previous: make(map[int]cache.Key)},
	}
	if err := view.LoadPages(); err != nil {
		_ = session.Close()
		return nil, err
	}
	return view, nil
}

func (s *Shell) pdfEditable() bool {
	view := s.activePDF()
	return view != nil && view.fixed == nil
}

func (s *Shell) exportPDFAsOFD(v *pdfDocument) {
	if v.fixed != nil || s.ofdOutput == nil {
		return
	}
	access := v.Session.Security()
	if access.Encrypted && (!access.Copy || !access.Print) {
		widget.Toast(i18n.T("shell.ofd.thisDocumentSPermissionsPreventConversionToOfd"))
		return
	}
	title := s.ws.Active().Title
	name := strings.TrimSuffix(title, filepath.Ext(title)) + ".ofd"
	target, err := s.ofdOutput(name)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if extension(target) != ".ofd" {
		target += ".ofd"
	}
	s.exportFixedLayout(v, target, "OFD", func(doc engine.Doc, path string) error {
		access := engine.SecurityOf(doc)
		if access.Encrypted && (!access.Copy || !access.Print) {
			return i18n.Error("shell.ofd.thisDocumentSPermissionsPreventConversionToOfd")
		}
		return ofd.FromPDF(context.Background(), path, doc)
	})
}

func (s *Shell) exportFixedLayout(v *pdfDocument, target, format string, convert func(engine.Doc, string) error) {
	destination, err := filepath.Abs(target)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if s.ws.FindPath(destination) != nil {
		widget.Toast(i18n.T("shell.ofd.thisFileIsAlreadyOpenInATab"))
		return
	}
	if current, err := os.Stat(s.ws.Active().Path); err == nil {
		if existing, err := os.Stat(destination); err == nil && os.SameFile(current, existing) {
			widget.Toast(i18n.T("shell.ofd.chooseADifferentSaveLocation"))
			return
		}
	}
	if v.exporting {
		widget.Toast(i18n.T("shell.ofd.exporting"))
		return
	}
	v.exporting = true
	work := func() {
		err := v.Session.WithDoc(func(doc engine.Doc) error { return convert(doc, destination) })
		finish := func() {
			v.exporting = false
			if err != nil {
				widget.Toast(i18n.T("shell.ofd.couldnTExport") + err.Error())
			} else {
				widget.Toast(i18n.T("shell.ofd.exported") + format)
			}
		}
		if s.pdf.post != nil {
			s.pdf.post(finish)
		} else {
			finish()
		}
	}
	if s.pdf.post != nil {
		widget.Toast(i18n.T("shell.ofd.exporting2") + format)
		go work()
	} else {
		work()
	}
}

func ofdStatus(doc *ofd.Document) string {
	signatures := doc.Signatures()
	if len(signatures) == 0 {
		return i18n.T("shell.ofd.ofdReadOnly")
	}
	var valid, invalid, pending int
	for _, signature := range signatures {
		switch signature.Status {
		case ofd.SignatureValid:
			valid++
		case ofd.SignatureInvalid:
			invalid++
		default:
			pending++
		}
	}
	switch {
	case invalid > 0:
		return fmt.Sprintf(i18n.T("shell.ofd.ofdReadOnlyDigitalSealsFailedValidation"), invalid)
	case pending > 0:
		return fmt.Sprintf(i18n.T("shell.ofd.ofdReadOnlyDigitalSealsCouldNotBe"), pending)
	default:
		return fmt.Sprintf(i18n.T("shell.ofd.ofdReadOnlyDigitalSealsPassedTheIntegrity"), valid)
	}
}

func (s *Shell) drawOFDSignatures(c *ui.Context, doc *ofd.Document) {
	signatures := doc.Signatures()
	if len(signatures) == 0 {
		return
	}
	p := s.palette()
	label(c, i18n.T("shell.ofd.digitalSeals"), 11.5, p.Ink3).Layout(layout.PadSE(10, 12, 12))
	ui.Scroll(c, func() {
		for i, sign := range signatures {
			name := sign.Signer
			if name == "" {
				name = fmt.Sprintf(i18n.T("shell.ofd.seal"), i+1)
			}
			status := i18n.T("shell.ofd.unableToValidate")
			switch sign.Status {
			case ofd.SignatureValid:
				status = i18n.T("shell.ofd.signatureMatchesTheFileDigest")
			case ofd.SignatureInvalid:
				status = i18n.T("shell.ofd.integrityCheckFailed")
			}
			label(c, name, 12, p.Ink).Ellipsis()
			label(c, status, 11.5, p.Ink3).Ellipsis()
		}
	}, layout.PadVH(8, 12), layout.Gap(5), layout.Grow(1), layout.MinH(0))
}
