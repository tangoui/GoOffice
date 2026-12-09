package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/cfb"
	"gooffice/internal/core/kind"
	"gooffice/internal/core/legacycrypto"
	"gooffice/internal/core/legacydoc"
	"gooffice/internal/core/legacyppt"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/sheet"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/docview"
	wordLayout "gooffice/internal/ui/layout"
	"gooffice/internal/ui/widget"
)

type legacyOpenState struct {
	tasks    map[string]*legacyOpenTask
	locked   []string
	password string
	open     bool
	retry    bool
}

type legacyOpenTask struct {
	cancel   context.CancelFunc
	progress int
}

type legacyFile struct {
	format  kind.Format
	info    os.FileInfo
	word    *docx.Document
	book    *sheet.Workbook
	deck    *pptx.Presentation
	partial bool
}

func legacyPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".doc", ".xls", ".ppt", ".wps", ".et", ".dps":
		return true
	}
	return false
}

func modernOfficeFormat(path string) kind.Format {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".docx":
		return kind.FormatDOCX
	case ".xlsx", ".xlsm":
		return kind.FormatXLSX
	case ".pptx":
		return kind.FormatPPTX
	}
	return kind.FormatUnknown
}

// openLegacyCandidate handles legacy extensions and Office containers named
// with a different extension. Modern files keep their existing editor paths.
func (s *Shell) openLegacyCandidate(name string) bool {
	path, err := filepath.Abs(name)
	if err != nil {
		return false
	}
	if tab := s.ws.FindPath(path); tab != nil && tab.Payload != nil {
		s.ws.Activate(tab.ID)
		s.addRecent(path)
		return true
	}
	if s.legacy.tasks[path] != nil {
		return true
	}
	for _, locked := range s.legacy.locked {
		if locked == path {
			return true
		}
	}
	if legacyPath(path) {
		s.startLegacyOpen(path, "", false)
		return true
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [8]byte
	_, _ = f.ReadAt(magic[:], 0)
	if string(magic[:]) == cfb.Signature {
		// Existing OOXML password handlers own encrypted OOXML containers.
		if modernOfficeFormat(path) != kind.FormatUnknown {
			format, err := kind.Sniff(f, info.Size(), path)
			if err == nil && format == kind.FormatEncryptedOOXML {
				return false
			}
		}
		s.startLegacyOpen(path, "", false)
		return true
	}
	if string(magic[:4]) == "PK\x03\x04" {
		format, err := kind.Sniff(f, info.Size(), path)
		if err == nil && format != modernOfficeFormat(path) &&
			(format == kind.FormatDOCX || format == kind.FormatXLSX || format == kind.FormatPPTX) {
			s.startLegacyOpen(path, "", false)
			return true
		}
	}
	return false
}

func loadLegacyFile(ctx context.Context, path, password string, progress func(int)) (legacyFile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return legacyFile{}, err
	}
	if !info.Mode().IsRegular() {
		return legacyFile{}, fmt.Errorf("文件不是普通文档")
	}
	f, err := os.Open(path)
	if err != nil {
		return legacyFile{}, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return legacyFile{}, err
	}
	format, err := kind.Sniff(f, info.Size(), path)
	if err != nil {
		return legacyFile{}, err
	}
	got := legacyFile{format: format, info: info}
	switch format {
	case kind.FormatDOC:
		result, e := legacydoc.Read(ctx, f, info.Size(), legacydoc.Options{Password: password, Progress: progress})
		got.word, got.partial, err = result.Document, result.Partial, e
	case kind.FormatXLS:
		result, e := sheet.ReadBIFF8(ctx, f, info.Size(), sheet.BIFFOptions{
			Password: password,
			Progress: func(p sheet.BIFFProgress) {
				progress(int(p.Bytes * 100 / max(1, p.Total)))
			},
		})
		got.book, got.partial, err = result.Workbook, result.Partial, e
	case kind.FormatPPT:
		result, e := legacyppt.Read(ctx, f, info.Size())
		got.deck, got.partial, err = result.Presentation, result.Partial, e
	case kind.FormatDOCX:
		got.word, err = docx.Open(ctx, path)
	case kind.FormatXLSX:
		got.book, err = sheet.OpenXLSX(ctx, path)
	case kind.FormatPPTX:
		got.deck, err = pptx.Open(ctx, path)
	case kind.FormatPDF:
		// Use the ordinary PDF open path, including password handling.
	case kind.FormatCFB:
		err = fmt.Errorf("复合文档中没有可读取的文字、表格或演示内容")
	case kind.FormatRTF, kind.FormatHTML, kind.FormatText:
		err = fmt.Errorf("识别到%s内容，当前打开入口暂不支持该格式", detectedTextFormat(format))
	default:
		err = workspace.ErrUnsupported
	}
	if err == nil {
		err = (xlsSource{info: info}).check(path)
	}
	if err != nil && got.book != nil {
		_ = got.book.Close()
		got.book = nil
	}
	return got, err
}

func detectedTextFormat(f kind.Format) string {
	switch f {
	case kind.FormatRTF:
		return " RTF "
	case kind.FormatHTML:
		return " HTML "
	default:
		return "纯文本"
	}
}

func (s *Shell) startLegacyOpen(path, password string, retry bool) {
	if s.legacy.tasks == nil {
		s.legacy.tasks = make(map[string]*legacyOpenTask)
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &legacyOpenTask{cancel: cancel}
	s.legacy.tasks[path] = task
	post := s.pdf.post
	dispatch := func(fn func()) {
		if post == nil {
			fn()
		} else {
			post(fn)
		}
	}
	work := func() {
		reported := -5
		progress := func(percent int) {
			if percent >= reported+5 {
				reported = percent
				dispatch(func() { task.progress = percent })
			}
		}
		result, err := loadLegacyFile(ctx, path, password, progress)
		var word *wordDocument
		if err == nil && result.word != nil {
			word = &wordDocument{origin: result.info, review: wordReviewState{mode: wordLayout.Markup}}
			word.editor = docview.New(result.word, docShaper{}, wordLayout.Options{Revisions: wordLayout.Markup})
		}
		if ctx.Err() != nil && result.book != nil {
			_ = result.book.Close()
			return
		}
		dispatch(func() {
			if s.legacy.tasks[path] != task {
				if result.book != nil {
					_ = result.book.Close()
				}
				return
			}
			delete(s.legacy.tasks, path)
			cancel()
			s.finishLegacyOpen(path, result, word, err, retry)
		})
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) finishLegacyOpen(path string, file legacyFile, word *wordDocument, err error, retry bool) {
	switch {
	case errors.Is(err, legacycrypto.ErrPasswordRequired), errors.Is(err, legacycrypto.ErrWrongPassword):
		if retry {
			s.legacy.retry = true
		} else {
			s.legacy.locked = append(s.legacy.locked, path)
		}
		s.legacy.open = true
		return
	case retry:
		s.nextLegacyPassword()
	}
	if err != nil {
		widget.Toast("打开失败：" + err.Error())
		return
	}
	if file.format == kind.FormatPDF {
		s.openPDF(path)
		return
	}
	tab, err := s.ws.OpenAs(path, file.format.Kind())
	if err != nil {
		if file.book != nil {
			_ = file.book.Close()
		}
		widget.Toast("打开失败：" + err.Error())
		return
	}
	tab.ConvertOnSave, tab.PartialContent = true, file.partial
	switch tab.Kind {
	case kind.DOC:
		tab.Payload = word
	case kind.XLS:
		x := newXLSDocument(tab, file.book)
		x.source.info = file.info
		tab.Payload = x
	case kind.PPT:
		view := newPPTDocument(file.deck)
		view.origin = file.info
		tab.Payload = view
	}
	s.addRecent(path)
}

func (s *Shell) nextLegacyPassword() {
	s.legacy.locked = s.legacy.locked[1:]
	s.legacy.password = ""
	s.legacy.open = len(s.legacy.locked) != 0
	s.legacy.retry = false
}

func (s *Shell) drawLegacyPassword(c *ui.Context) {
	if !s.legacy.open || len(s.legacy.locked) == 0 {
		return
	}
	path := s.legacy.locked[0]
	submit := func() bool {
		if s.legacy.tasks[path] == nil && s.legacy.password != "" {
			password := s.legacy.password
			s.legacy.password = ""
			s.startLegacyOpen(path, password, true)
		}
		return false
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: "输入密码", Width: 420, OK: "打开",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, filepath.Base(path), 13, s.palette().Ink2)
				entry := ui.Input(c, &s.legacy.password).Password().A11yLabel("打开密码").Placeholder("打开密码").Layout(layout.Self(layout.AlignStretch))
				if entry.Submitted() {
					submit()
				}
				if s.legacy.retry {
					label(c, "密码不正确，请重试", 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: submit,
	}, &s.legacy.open)
	if !s.legacy.open && len(s.legacy.locked) != 0 && s.legacy.locked[0] == path {
		if task := s.legacy.tasks[path]; task != nil {
			task.cancel()
			delete(s.legacy.tasks, path)
		}
		s.nextLegacyPassword()
	}
}

func (s *Shell) drawLegacyProgress(c *ui.Context) {
	for path, task := range s.legacy.tasks {
		p := s.palette()
		ui.Row(c, func() {
			label(c, fmt.Sprintf("正在打开 %s（%d%%）", filepath.Base(path), task.progress), 12, p.Ink2)
		}, layout.H(26), layout.Middle(), layout.Pad(6)).Bg(p.Panel)
		break
	}
}

func legacySaveName(tab *workspace.Doc, ext string) string {
	return strings.TrimSuffix(tab.Title, filepath.Ext(tab.Title)) + ext
}

func promptLegacySave(tab *workspace.Doc, saveAs bool, ext string) bool {
	if tab.ConvertOnSave && !saveAs {
		widget.Toast("请另存为 " + ext + " 格式")
	}
	return saveAs || tab.ConvertOnSave
}
