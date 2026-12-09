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

	"gooffice/internal/core/convert/markdown"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/widget"
)

type pptSaveState struct {
	media            pptMediaWindow
	pick             func(string) (string, error)
	doc              *workspace.Doc
	open, closeAfter bool
}

func (s *Shell) bindPPTSave(app *tango.App, surface *tango.Surface) {
	s.pptSave.media.app, s.pptSave.media.surface = app, surface
	s.pptSave.pick = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{Parent: surface, Title: "另存为", Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{{Name: "PowerPoint 演示文稿", Patterns: []string{"*.pptx"}}, {Name: "OpenDocument 演示", Patterns: []string{"*.odp"}}, {Name: "PDF", Patterns: []string{"*.pdf"}}}})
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
	if promptLegacySave(tab, saveAs, ".pptx") || path == "" {
		if s.pptSave.pick == nil {
			return false
		}
		defaultName := formatDefaultName(tab.Title, tab.Path, ".pptx", ".odp")
		if tab.ConvertOnSave {
			defaultName = legacySaveName(tab, ".pptx")
		}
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
			widget.Toast("保存失败：" + err.Error())
			return false
		}
		if other := s.ws.FindPath(path); other != nil && other != tab {
			widget.Toast("该文件已在其他标签中打开")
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
		widget.Toast("保存失败：" + err.Error())
		return false
	}
	tab.Path, tab.Title, tab.Dirty = path, filepath.Base(path), false
	tab.ConvertOnSave = false
	v.origin, _ = os.Stat(path)
	s.addRecent(path)
	widget.Toast("所有修改已保存")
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
	widget.Dialog(c, &widget.DialogSpec{Title: "文件已被其他程序修改", Width: 420, Centered: true, OK: "另存为", Alternate: "覆盖",
		Body:        func(c *ui.Context, _ int) { label(c, tab.Title, 13, s.palette().Ink2).Layout(layout.Pad(16)) },
		OnOK:        func() bool { return s.savePPT(tab, v, true, true, state.closeAfter) },
		OnAlternate: func() bool { return s.savePPT(tab, v, false, true, state.closeAfter) },
	}, &state.open)
	if !state.open {
		state.doc = nil
	}
}

func convertPPTSnapshot(ctx context.Context, v *pptDocument, options markdown.Options) (string, error) {
	dir, err := os.MkdirTemp("", "gooffice-pptx-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "presentation.pptx")
	if v == nil {
		return "", errors.New("没有可转换的演示文稿")
	}
	if err := v.p.Save(ctx, path); err != nil {
		return "", err
	}
	return markdown.Convert(ctx, path, options)
}
