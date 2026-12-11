package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/convert/markdown"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type pptSaveState struct {
	media            pptMediaWindow
	attachments      pptAttachmentFiles
	pick             func(string) (string, error)
	doc              *workspace.Doc
	open, closeAfter bool
}

func (s *Shell) bindPPTSave(app *tango.App, surface *tango.Surface) {
	media := &s.pptSave.media
	media.app, media.surface = app, surface
	media.openFile = func(options dialog.FileOptions) ([]string, error) { return dialog.Open(app, options) }
	media.saveFile = func(options dialog.FileOptions) (string, error) { return dialog.Save(app, options) }
	media.message = func(options dialog.MessageOptions) (int, error) { return dialog.Message(app, options) }
	s.bindPPTAttachments(app, surface)
	s.pptSave.pick = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: i18n.T("word.save.saveAs"), Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{{Name: i18n.T("slides.save.powerpointPresentation"), Patterns: []string{"*.pptx"}}, {Name: i18n.T("slides.save.opendocumentPresentation"), Patterns: []string{"*.odp"}}, {Name: "PDF", Patterns: []string{"*.pdf"}}}})
	}
}

func pptName(name string) string {
	if !strings.EqualFold(filepath.Ext(name), ".pptx") {
		name += ".pptx"
	}
	return name
}

func (s *Shell) savePPT(tab *workspace.Doc, v *pptDocument, saveAs, overwrite, closeAfter bool) bool {
	path := tab.Path
	if promptLegacySave(tab, saveAs, ".pptx") || path == "" || checkMacroSave(path, slideMacroExtension(v.p)) != nil {
		if s.pptSave.pick == nil {
			return false
		}
		defaultName := formatDefaultName(tab.Title, tab.Path, ".pptx", ".odp")
		if tab.ConvertOnSave || checkMacroSave(defaultName, slideMacroExtension(v.p)) != nil {
			defaultName = legacySaveName(tab, ".pptx")
		}
		ext := extension(defaultName)
		defaultName = strings.TrimSuffix(defaultName, ext) + s.managedSaveExtension(kind.PPT, ext)
		picked, err := s.pptSave.pick(defaultName)
		if err != nil {
			s.pdfDialogError(err)
			return false
		}
		if saveAs && !closeAfter && strings.EqualFold(filepath.Ext(picked), ".pdf") {
			return s.saveOfficePDFPath(tab, picked)
		}
		if ext := extension(picked); ext != ".pptx" && ext != ".odp" {
			picked += extension(defaultName)
		}
		path, err = filepath.Abs(picked)
		if err != nil {
			widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
			return false
		}
		if other := s.ws.FindPath(path); other != nil && other != tab {
			widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
			return false
		}
	}
	if path == tab.Path && !overwrite && v.origin != nil {
		info, err := os.Stat(path)
		if err != nil || !os.SameFile(info, v.origin) || info.Size() != v.origin.Size() || !info.ModTime().Equal(v.origin.ModTime()) {
			s.pptSave.doc, s.pptSave.open, s.pptSave.closeAfter = tab, true, closeAfter
			return false
		}
	}
	if err := writePresentationFile(context.Background(), path, v.p, s.officePasswords[tab]); err != nil {
		widget.Toast(i18n.T("word.save.couldnTSave") + err.Error())
		return false
	}
	tab.Path, tab.Title, tab.Dirty = path, filepath.Base(path), false
	tab.ConvertOnSave = false
	v.origin, _ = os.Stat(path)
	s.addRecent(path)
	widget.Toast(i18n.T("word.save.allChangesSaved"))
	s.recordVersion(path)
	if closeAfter {
		s.finishClose(tab)
	}
	return true
}

func (s *Shell) drawPPTSaveConflict(c *ui.Context) {
	state := &s.pptSave
	tab := state.doc
	if !state.open || tab == nil {
		return
	}
	v, ok := tab.Payload.(*pptDocument)
	if !ok {
		state.open = false
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdfview.theFileWasModifiedByAnotherProgram"), Width: 420, Centered: true, OK: i18n.T("word.save.saveAs"), Alternate: i18n.T("word.save.overwrite"),
		Body:        func(c *ui.Context, _ int) { label(c, tab.Title, 13, s.palette().Ink2).Layout(layout.Pad(16)) },
		OnOK:        func() bool { return s.savePPT(tab, v, true, true, state.closeAfter) },
		OnAlternate: func() bool { return s.savePPT(tab, v, false, true, state.closeAfter) },
	}, &state.open)
	if !state.open {
		state.doc = nil
	}
}

func convertPPTSnapshot(ctx context.Context, v *pptDocument, options markdown.Options) (string, error) {
	dir, err := os.MkdirTemp("", "onepage-office-pptx-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "presentation.pptx")
	if v == nil {
		return "", errors.New(i18n.T("slides.save.noPresentationAvailableToConvert"))
	}
	if err := v.p.Save(ctx, path); err != nil {
		return "", err
	}
	return markdown.Convert(ctx, path, options)
}
