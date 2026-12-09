package shell

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/legacydoc"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/widget"
)

type wordSaveState struct {
	pick                     func(name string) (string, error)
	conflict                 *workspace.Doc
	conflictOpen, closeAfter bool
}

func (s *Shell) bindWordSave(app *tango.App, surface *tango.Surface) {
	s.docSave.pick = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: "另存为", Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{
				{Name: "Word 文档", Patterns: []string{"*.docx"}},
				{Name: "Word 97–2003 文档", Patterns: []string{"*.doc"}},
				{Name: "PDF", Patterns: []string{"*.pdf"}},
			}})
	}
}

func (s *Shell) canSaveDocument() bool {
	return s.activePDF() != nil || s.wordReady() || s.xlsReady() || s.activePPT() != nil
}

func (s *Shell) saveActiveDocument(saveAs bool) {
	doc := s.ws.Active()
	if v := s.activePPT(); v != nil {
		s.savePPT(doc, v, saveAs, false, false)
		return
	}
	if v := s.activeDocument(); v != nil && v.editor != nil {
		s.saveWord(doc, v, saveAs, false, false)
	} else if s.xlsReady() {
		s.saveXLS(s.activeXLS(), saveAs, false)
	} else if s.activePDF() != nil {
		s.saveActivePDF(saveAs)
	}
}

func (s *Shell) saveWord(doc *workspace.Doc, v *wordDocument, saveAs, overwrite, closeAfter bool) bool {
	path := doc.Path
	if promptLegacySave(doc, saveAs, ".docx") || path == "" {
		if s.docSave.pick == nil {
			return false
		}
		var err error
		name := wordDocumentDefaultName(doc.Title)
		if doc.ConvertOnSave {
			name = legacySaveName(doc, ".docx")
		}
		path, err = s.docSave.pick(name)
		if err != nil {
			s.pdfDialogError(err)
			return false
		}
		if saveAs && !closeAfter && strings.EqualFold(filepath.Ext(path), ".pdf") {
			return s.saveOfficePDFPath(path)
		}
		if ext := strings.ToLower(filepath.Ext(path)); ext != ".docx" && ext != ".doc" {
			path += ".docx"
		}
		path, err = filepath.Abs(path)
		if err != nil {
			widget.Toast("保存失败：" + err.Error())
			return false
		}
		if other := s.ws.FindPath(path); other != nil && other != doc {
			widget.Toast("该文件已在其他标签中打开")
			return false
		}
	}
	if path == doc.Path && !overwrite && v.origin != nil {
		existing, err := os.Stat(path)
		if err != nil || !os.SameFile(v.origin, existing) || existing.Size() != v.origin.Size() ||
			!existing.ModTime().Equal(v.origin.ModTime()) {
			s.docSave.conflict, s.docSave.conflictOpen, s.docSave.closeAfter = doc, true, closeAfter
			return false
		}
	}
	ctx := context.Background()
	password := s.officePasswords[doc]
	var saveErr error
	if strings.EqualFold(filepath.Ext(path), ".doc") {
		if password != "" {
			widget.Toast("加密文档请另存为 .docx")
			return false
		}
		if path == doc.Path && doc.PartialContent {
			widget.Toast("此文档有部分内容未能导入，请改用新文件名")
			return false
		}
		saveErr = legacydoc.Save(ctx, path, v.editor.Document)
	} else {
		saveErr = v.editor.Document.SaveWithPassword(ctx, path, password)
	}
	if saveErr != nil {
		widget.Toast("保存失败：" + saveErr.Error())
		return false
	}
	v.origin, _ = os.Stat(path)
	v.editor.MarkSaved()
	doc.Path, doc.Title, doc.Dirty = path, filepath.Base(path), false
	doc.ConvertOnSave = false
	s.addRecent(path)
	widget.Toast("所有修改已保存")
	s.recordVersion(path)
	if closeAfter {
		s.finishClose(doc)
	}
	return true
}

func (s *Shell) drawWordSaveConflict(c *ui.Context) {
	state := &s.docSave
	doc := state.conflict
	if !state.conflictOpen || doc == nil {
		return
	}
	v, ok := doc.Payload.(*wordDocument)
	if !ok {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: "文件已被其他程序修改", Width: 420, Centered: true, OK: "另存为", Alternate: "覆盖",
		Body:        func(c *ui.Context, _ int) { label(c, doc.Title, 13, s.palette().Ink2).Layout(layout.Pad(16)) },
		OnOK:        func() bool { return s.saveWord(doc, v, true, true, state.closeAfter) },
		OnAlternate: func() bool { return s.saveWord(doc, v, false, true, state.closeAfter) },
	}, &state.conflictOpen)
	if !state.conflictOpen {
		state.conflict = nil
	}
}
