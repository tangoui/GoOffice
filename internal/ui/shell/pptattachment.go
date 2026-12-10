package shell

import (
	"io"
	"os"
	"path/filepath"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	systemshell "github.com/tangoui/tango/sys/shell"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/widget"
)

type pptAttachmentFiles struct {
	pick func(title string) (string, error)
	save func(name string) (string, error)
	open func(path string) error
}

func (s *Shell) bindPPTAttachments(app *tango.App, surface *tango.Surface) {
	s.pptSave.attachments = pptAttachmentFiles{
		pick: func(title string) (string, error) {
			paths, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: title})
			if err != nil {
				return "", err
			}
			if len(paths) != 1 {
				return "", dialog.ErrCanceled
			}
			return paths[0], nil
		},
		save: func(name string) (string, error) {
			return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: i18n.T("word.save.saveAs"), Filename: name, CanCreateDirs: true})
		},
		open: func(path string) error { return systemshell.OpenPath(app, path) },
	}
}

func (s *Shell) insertPPTAttachment(v *pptDocument, title string) {
	pick := s.pptSave.attachments.pick
	if pick == nil {
		return
	}
	path, err := pick(title)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, pptx.MaxAttachmentSize+1))
	if err != nil || len(data) > pptx.MaxAttachmentSize {
		widget.Toast(i18n.T("slides.parity.attachmentError"))
		return
	}
	view := v.view()
	view.Checkpoint()
	attachment, err := v.current().AddAttachment(filepath.Base(path), data, v.fraction(.30, .35, .40, .24))
	if err != nil {
		widget.Toast(i18n.T("slides.parity.attachmentError"))
		return
	}
	view.Selected = []int{attachment.ID}
	v.changed(s.ws.Active())
}

func (v *pptDocument) openAttachment(id int) bool {
	shape, ok := v.view().Shape(id).(*pptx.GraphicFrame)
	if !ok || shape.Attachment == nil {
		return false
	}
	v.wps.mode, v.wps.open, v.wps.attachment = "attachment", true, shape
	return true
}

func (s *Shell) drawPPTAttachment(c *ui.Context, v *pptDocument) {
	state := &v.wps
	item := state.attachment
	files := s.pptSave.attachments
	action := func(open bool) bool {
		name, data, err := v.current().AttachmentData(item)
		if err != nil {
			widget.Toast(i18n.T("slides.parity.attachmentError"))
			return false
		}
		if open {
			err = files.openCopy(name, data)
		} else if files.save != nil {
			var path string
			path, err = files.save(name)
			if err == nil {
				err = os.WriteFile(path, data, 0600)
			}
		} else {
			return false
		}
		if err != nil {
			s.pdfDialogError(err)
			return false
		}
		state.attachment = nil
		return true
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("slides.parity.attachment"), Width: 440, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() { ui.Text(c, item.Attachment.Name) }, layout.Pad(16))
		},
		OK: i18n.T("slides.parity.openAttachment"), Alternate: i18n.T("word.save.saveAs"),
		OnOK: func() bool { return action(true) }, OnAlternate: func() bool { return action(false) },
	}, &state.open)
}

func (f pptAttachmentFiles) openCopy(name string, data []byte) error {
	if f.open == nil {
		return dialog.ErrCanceled
	}
	dir, err := os.MkdirTemp("", "onepage-attachment-")
	if err != nil {
		return err
	}
	file := filepath.Join(dir, name)
	err = os.WriteFile(file, data, 0600)
	if err == nil {
		err = f.open(file)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
	}
	return err
}
