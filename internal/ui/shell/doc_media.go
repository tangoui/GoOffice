package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	systemshell "github.com/tangoui/tango/sys/shell"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) bindWordMedia(app *tango.App, parent *tango.Surface) {
	s.docSave.mediaPick = func(video bool) (string, error) {
		patterns, title := pptAudioFiles, i18n.T("ribbon.toolbar.audio")
		if video {
			patterns, title = pptVideoFiles, i18n.T("ribbon.toolbar.video")
		}
		files, err := dialog.Open(app, dialog.FileOptions{Parent: parent, Title: title,
			Filters: []dialog.FileFilter{{Name: title, Patterns: patterns}}})
		if err != nil {
			return "", err
		}
		if len(files) == 0 {
			return "", dialog.ErrCanceled
		}
		return files[0], nil
	}
	s.docSave.mediaOpen = func(path string) error { return systemshell.OpenPath(app, path) }
	parent.OnClosed(s.cleanWordMedia)
}

func (s *Shell) cleanWordMedia() {
	if s.docSave.mediaTemp != "" {
		_ = os.RemoveAll(s.docSave.mediaTemp)
		s.docSave.mediaTemp = ""
	}
}

func isWordMedia(name string) bool {
	ext := "*" + strings.ToLower(filepath.Ext(name))
	return slices.Contains(pptAudioFiles, ext) || slices.Contains(pptVideoFiles, ext)
}

func (s *Shell) insertWordMedia(v *wordDocument, video bool) {
	if s.docSave.mediaPick == nil {
		return
	}
	patterns := pptAudioFiles
	if video {
		patterns = pptVideoFiles
	}
	s.insertWordFile(v, func() (string, error) { return s.docSave.mediaPick(video) }, func(name string, data []byte) (*docx.Attachment, error) {
		if !slices.Contains(patterns, "*"+strings.ToLower(filepath.Ext(name))) {
			return nil, i18n.Error("doc.parity.attachmentReadError")
		}
		return v.editor.Document.AddAttachment(name, data)
	}, "doc.parity.attachmentReadError")
	v.attachmentOpen = true
}

func (s *Shell) playWordMedia(v *wordDocument, entry *docx.Attachment) {
	if s.docSave.mediaOpen == nil || !isWordMedia(entry.Name) {
		return
	}
	content, err := v.editor.Document.AttachmentData(entry)
	if err == nil {
		err = s.openWordMediaFile(filepath.Ext(entry.Name), content)
	}
	if err != nil {
		widget.Toast(i18n.T("slides.media_show.couldnTPlayMedia") + err.Error())
	}
}

func (s *Shell) openWordMediaFile(ext string, content []byte) error {
	var err error
	if s.docSave.mediaTemp == "" {
		s.docSave.mediaTemp, err = os.MkdirTemp("", "onepage-office-doc-media-")
		if err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(s.docSave.mediaTemp, "clip-*"+strings.ToLower(ext))
	if err != nil {
		return err
	}
	_, writeErr := f.Write(content)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return s.docSave.mediaOpen(f.Name())
}
