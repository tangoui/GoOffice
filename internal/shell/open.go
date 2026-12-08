package shell

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	systemshell "github.com/tangoui/tango/sys/shell"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/kind"
	"gooffice/internal/widget"
	"gooffice/internal/workspace"
)

func (s *Shell) BindWindow(app *tango.App, surface *tango.Surface) {
	s.revealPath = func(path string) error { return systemshell.RevealPath(app, path) }
	s.opener = func(k kind.Kind) ([]string, error) {
		filters := []dialog.FileFilter{{Name: "支持的文档", Patterns: []string{"*.pdf", "*.docx", "*.xlsx", "*.xlsm", "*.csv", "*.pptx"}}}
		if k == kind.PDF {
			filters = []dialog.FileFilter{{Name: "PDF", Patterns: []string{"*.pdf"}}}
		}
		return dialog.Open(app, dialog.FileOptions{Parent: surface, Title: "打开", Multiple: true, Filters: filters})
	}
}

func (s *Shell) chooseFiles(k kind.Kind) {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(k)
	if errors.Is(err, dialog.ErrCanceled) {
		return
	}
	if err != nil {
		widget.Toast("打开失败：" + err.Error())
		return
	}
	s.OpenPaths(paths)
}

func (s *Shell) OpenPaths(paths []string) {
	var unsupported []string
	for _, p := range paths {
		if k, _ := kind.FromPath(p); k == kind.PDF {
			s.openPDF(p)
			continue
		}
		d, err := s.ws.Open(p)
		switch {
		case errors.Is(err, workspace.ErrUnsupported):
			unsupported = append(unsupported, filepath.Base(p))
		case err != nil:
			widget.Toast("打开失败：" + err.Error())
		default:
			s.addRecent(d.Path)
		}
	}
	if len(unsupported) > 0 {
		widget.Toast("暂不支持此格式：" + strings.Join(unsupported, "、"))
	}
}

func (s *Shell) addRecent(path string) {
	if err := s.st.AddRecent(path); err != nil {
		widget.Toast("无法保存最近文件：" + err.Error())
	}
}

func (s *Shell) openRecent(path string, missing bool) {
	if missing {
		s.missingPath, s.missingOpen = path, true
		return
	}
	s.OpenPaths([]string{path})
}

func (s *Shell) drawMissing(c *ui.Context) {
	widget.Dialog(c, &widget.DialogSpec{
		Title: "文件已移动或删除", OK: "从列表中移除",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() { ui.Text(c, s.missingPath).Color(s.palette().Ink).Size(13) }, layout.Pad(16))
		},
		OnOK: func() bool { s.removeRecent(s.missingPath); return true },
	}, &s.missingOpen)
}

func (s *Shell) removeRecent(path string) {
	if err := s.st.RemoveRecent(path); err != nil {
		widget.Toast("无法更新最近文件：" + err.Error())
		return
	}
	widget.Toast("已从最近列表移除，文件本身不受影响")
}

func (s *Shell) captureKey(event input.Event) bool {
	key, ok := event.(input.KeyEvent)
	if !ok {
		return false
	}
	if s.paletteOpen && (key.Key == input.KeyDown || key.Key == input.KeyUp) {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if view := s.activePDF(); view != nil && (view.Reading || view.FindOpen) && key.Key == input.KeyEscape {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	if !key.Mods.Has(input.ModMeta) && !key.Mods.Has(input.ModCtrl) {
		return false
	}
	if view := s.activePDF(); view != nil && (key.Key == input.KeyF || key.Key == input.KeyC && !view.FindOpen && view.Selection.Text != "") {
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	switch key.Key {
	case input.KeyO, input.KeyN, input.KeyW, input.KeyS, input.KeyK, input.KeyComma, input.KeyEqual, input.KeyMinus, input.Key0, input.KeyTab:
		if key.Down {
			s.queuedKeys = append(s.queuedKeys, key)
		}
		return true
	}
	return false
}

func (s *Shell) handleShortcut(c *ui.Context, key input.KeyEvent) {
	if s.paletteOpen {
		switch key.Key {
		case input.KeyDown:
			s.paletteIndex++
		case input.KeyUp:
			s.paletteIndex--
		case input.KeyK:
			s.paletteOpen = false
		}
		return
	}
	if s.settingsOpen || s.closeOpen || s.missingOpen || s.pdf.passwordOpen || widget.MenuOpen(c) {
		return
	}
	if view := s.activePDF(); view != nil {
		switch key.Key {
		case input.KeyEscape:
			if view.Reading {
				view.Reading = false
			} else {
				s.closePDFFind(view)
			}
			c.Invalidate()
			return
		case input.KeyF:
			s.run(c, "find")
			return
		case input.KeyC:
			copyPDFSelection(view, c.Window().WriteClipboard)
			return
		}
	}
	d := s.ws.Active()
	switch key.Key {
	case input.KeyO:
		s.run(c, "open")
	case input.KeyN:
		s.run(c, "new")
	case input.KeyW:
		s.run(c, "close")
	case input.KeyS:
		if !key.Mods.Has(input.ModShift) {
			s.run(c, "save")
		}
	case input.KeyK:
		s.run(c, "palette")
	case input.KeyComma:
		s.run(c, "settings")
	case input.KeyEqual:
		s.ws.SetZoom(d.ID, d.Zoom+workspace.ZoomStep)
	case input.KeyMinus:
		s.ws.SetZoom(d.ID, d.Zoom-workspace.ZoomStep)
	case input.Key0:
		s.ws.SetZoom(d.ID, workspace.DefaultZoom)
	case input.KeyTab:
		docs := s.ws.Docs()
		index := slices.Index(docs, d)
		step := 1
		if key.Mods.Has(input.ModShift) {
			step = -1
		}
		s.ws.Activate(docs[(index+step+len(docs))%len(docs)].ID)
	}
}
