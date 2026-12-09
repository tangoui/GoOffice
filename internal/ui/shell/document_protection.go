package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/ooxml/agile"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/pdf/ops"
	"gooffice/internal/core/sheet"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/docview"
	wordlayout "gooffice/internal/ui/layout"
	"gooffice/internal/ui/widget"
)

type documentProtection struct {
	open, permissions                   bool
	openPassword, confirm, previous     string
	noPrint, noCopy, noAnnotate, noEdit bool
	doc                                 *workspace.Doc
}
type lockedOffice struct {
	open              bool
	password, message string
	paths             []string
}

func (s *Shell) queueProtectedOffice(path string) bool {
	if s.ws.FindPath(path) != nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	var header [8]byte
	_, err = f.Read(header[:])
	_ = f.Close()
	if err != nil || !agile.IsEncrypted(header[:]) {
		return false
	}
	s.enqueueOfficePassword(path)
	return true
}

func (s *Shell) enqueueOfficePassword(path string) {
	for _, current := range s.lockedOffice.paths {
		if current == path {
			return
		}
	}
	s.lockedOffice.paths = append(s.lockedOffice.paths, path)
	s.lockedOffice.open = true
}

func (s *Shell) advanceOfficePassword() {
	state := &s.lockedOffice
	if len(state.paths) == 0 {
		return
	}
	path := state.paths[0]
	if task := s.legacy.tasks[path]; task != nil {
		task.cancel()
		delete(s.legacy.tasks, path)
	}
	delete(s.legacy.locked, path)
	state.password, state.message = "", ""
	state.paths = state.paths[1:]
	state.open = len(state.paths) > 0
}

func (s *Shell) openProtectedOffice(path, password string) error {
	ctx := context.Background()
	fileKind, _ := kind.FromPath(path)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	var attach func(*workspace.Doc)
	switch fileKind {
	case kind.DOC:
		d, err := docx.OpenWithPassword(ctx, path, password)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) {
			tab.Payload = &wordDocument{origin: info, editor: docview.New(d, docShaper{}, wordlayout.Options{Revisions: wordlayout.Markup}), review: wordReviewState{mode: wordlayout.Markup}}
		}
	case kind.PPT:
		p, err := pptx.OpenWithPassword(ctx, path, password)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) {
			v := newPPTDocument(p)
			v.origin, tab.Payload = info, v
		}
	case kind.XLS:
		book, err := sheet.OpenWithPassword(ctx, path, password)
		if err != nil {
			return err
		}
		attach = func(tab *workspace.Doc) {
			v := newXLSDocument(tab, book)
			v.source.info, tab.Payload = info, v
		}
	default:
		return workspace.ErrUnsupported
	}
	tab, err := s.ws.Open(path)
	if err != nil {
		return err
	}
	attach(tab)
	s.officePasswords[tab] = password
	s.addRecent(path)
	return nil
}

func (s *Shell) drawLockedOffice(c *ui.Context) {
	state := &s.lockedOffice
	if len(state.paths) == 0 {
		return
	}
	path := state.paths[0]
	oldOpen := state.open
	widget.Dialog(c, &widget.DialogSpec{
		Title: "打开加密文档", Width: 420, Centered: true, OK: "打开",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, filepath.Base(path), 13, s.palette().Ink2)
				s.protectionInput(c, "打开密码", &state.password)
				if state.message != "" {
					label(c, state.message, 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			if s.legacy.locked[path] {
				if state.password != "" && s.legacy.tasks[path] == nil {
					password := state.password
					state.password, state.message = "", ""
					s.startLegacyOpen(path, password, true)
				}
				return false
			}
			err := s.openProtectedOffice(path, state.password)
			if errors.Is(err, agile.ErrPassword) {
				state.message = "密码不正确，请重试"
				return false
			}
			if err != nil {
				widget.Toast("打开失败：" + err.Error())
			}
			return true
		},
	}, &state.open)
	if oldOpen && !state.open && len(state.paths) > 0 && state.paths[0] == path {
		s.advanceOfficePassword()
	}
}

func (s *Shell) canProtectActive() bool {
	doc := s.ws.Active()
	return s.canSaveDocument() && !strings.EqualFold(filepath.Ext(doc.Path), ".csv")
}

func (s *Shell) openDocumentProtection(permissions bool) {
	if s.canProtectActive() {
		s.protection = documentProtection{
			open: true, doc: s.ws.Active(), permissions: permissions,
			noPrint: true, noCopy: true, noEdit: true,
		}
	}
}

func (s *Shell) protectionInput(c *ui.Context, title string, value *string) {
	ui.Row(c, func() {
		label(c, title, 13, s.palette().Ink2).Layout(layout.W(80), layout.Shrink(0))
		ui.Input(c, value).Password().A11yLabel(title).Layout(layout.H(29), layout.Grow(1), layout.MinW(0))
	}, layout.Middle(), layout.Gap(10))
}

func (s *Shell) drawDocumentProtection(c *ui.Context) {
	state := &s.protection
	title := "设置打开密码"
	if state.permissions {
		title = "设置编辑和打印权限"
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if state.permissions {
					s.protectionInput(c, "权限密码", &state.openPassword)
					label(c, "不输入密码时", 13, s.palette().Ink2)
					ui.Checkbox(c, "禁止打印", &state.noPrint)
					ui.Checkbox(c, "禁止复制文字和图片", &state.noCopy)
					ui.Checkbox(c, "禁止添加批注", &state.noAnnotate)
					ui.Checkbox(c, "禁止修改内容", &state.noEdit)
				} else {
					s.protectionInput(c, "打开密码", &state.openPassword)
					s.protectionInput(c, "确认密码", &state.confirm)
					ui.Paragraph(c, "忘记密码将无法打开文件，请妥善保管。加密使用 AES-256。").Size(12).Color(s.palette().Ink3)
				}
				if view, ok := state.doc.Payload.(*pdfDocument); ok && view.Session.Security().Encrypted {
					s.protectionInput(c, "原权限密码", &state.previous)
				}
			}, layout.Pad(16), layout.Gap(9))
		},
		OnOK: func() bool {
			if state.openPassword == "" {
				widget.Toast("请输入密码")
				return false
			}
			if !state.permissions && state.openPassword != state.confirm {
				widget.Toast("两次输入的密码不一致")
				return false
			}
			if err := s.applyDocumentProtection(state); err != nil {
				widget.Toast("加密失败：" + err.Error())
				return false
			}
			return true
		},
	}, &state.open)
	if !state.open {
		*state = documentProtection{}
	}
}

func (s *Shell) applyDocumentProtection(state *documentProtection) error {
	doc := state.doc
	if doc != s.ws.Active() {
		return errors.New("请先切换到要加密的文档")
	}
	if v, ok := doc.Payload.(*pdfDocument); ok {
		user, owner := state.openPassword, state.openPassword
		permissions := ops.UnrestrictedPDF
		if state.permissions {
			user = v.Session.Password()
			permissions = ops.PDFPermissions{Print: !state.noPrint, Copy: !state.noCopy, Annotate: !state.noAnnotate, Edit: !state.noEdit}
		}
		oldOwner := state.previous
		if oldOwner == "" {
			oldOwner = v.ownerPassword
		}
		if oldOwner == "" {
			oldOwner = v.Session.Password()
		}
		if err := v.Session.Protect(context.Background(), oldOwner, v.Session.Password(), owner, user, permissions); err != nil {
			return err
		}
		v.ownerPassword = owner
		s.pdfSaved(doc, v, doc.Path)
		widget.Toast("已加密")
		return nil
	}
	old := s.officePasswords[doc]
	s.officePasswords[doc] = state.openPassword
	if !s.saveProtectedOffice(doc) {
		s.officePasswords[doc] = old
		return errors.New("请先保存文档")
	}
	widget.Toast("已加密，打开需要输入密码")
	return nil
}

func (s *Shell) saveProtectedOffice(doc *workspace.Doc) bool {
	switch v := doc.Payload.(type) {
	case *wordDocument:
		return s.saveWord(doc, v, false, false, false)
	case *pptDocument:
		return s.savePPT(doc, v, false, false, false)
	case *xlsDocument:
		if v.calculating {
			return false
		}
		return s.saveXLS(v, false, false)
	}
	return false
}

func (s *Shell) pdfProtectionMenu() []widget.MenuItem {
	return []widget.MenuItem{
		{Label: "设置打开密码…", Icon: "lock", Run: func() { s.openDocumentProtection(false) }},
		{Label: "设置编辑和打印权限…", Icon: "valid", Run: func() { s.openDocumentProtection(true) }},
	}
}
