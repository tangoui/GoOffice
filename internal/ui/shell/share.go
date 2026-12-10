package shell

import (
	"errors"
	"path/filepath"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/share"
	systemshell "github.com/tangoui/tango/sys/shell"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

var errShareRevealed = errors.New("shared by revealing the file")

// bindShare sends files to the system share sheet. Where the desktop has
// none (Windows, Linux), or the sheet cannot open (under tan dev the app
// code runs in a worker process that owns no window to anchor it), the file
// is shown in its folder instead, so it can be dragged into mail or chat.
func (s *Shell) bindShare(app *tango.App) {
	s.shareFile = func(path string) error {
		err := share.Share(app, share.Options{Files: []string{path}, Title: filepath.Base(path)})
		return shareOrReveal(err, func() error { return systemshell.RevealPath(app, path) })
	}
}

func shareOrReveal(err error, reveal func() error) error {
	if err == nil || errors.Is(err, share.ErrCanceled) {
		return err
	}
	if revealErr := reveal(); revealErr != nil {
		return errors.Join(err, revealErr)
	}
	return errShareRevealed
}

func (s *Shell) canShare() bool {
	return s.shareFile != nil && s.ws.Active().ID != "home" && (s.ws.Active().Path != "" || s.canSaveDocument())
}

// shareActive shares the active document's file. Unsaved changes are saved
// first so the recipient gets what is on screen; a new document goes
// through Save As and is shared on the next click.
func (s *Shell) shareActive() {
	if !s.canShare() {
		return
	}
	doc := s.ws.Active()
	if doc.Dirty || doc.Path == "" {
		s.saveActiveDocument(false)
		if doc.Dirty || doc.Path == "" {
			widget.Toast(i18n.T("share.saveFirst"))
			return
		}
	}
	path := doc.Path
	go func() {
		err := s.shareFile(path)
		if err == nil || errors.Is(err, share.ErrCanceled) {
			return
		}
		message := i18n.T("share.failed", "error", err)
		if errors.Is(err, errShareRevealed) {
			message = i18n.T("share.revealed")
		}
		if s.pdf.post != nil {
			s.pdf.post(func() { widget.Toast(message) })
		}
	}()
}
