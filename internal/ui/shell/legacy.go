package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/legacycrypto"
	"onepage-office/internal/core/legacydoc"
	"onepage-office/internal/core/legacyppt"
	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/textformat"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/docview"
	wordLayout "onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

type legacyOpenState struct {
	tasks  map[string]*legacyOpenTask
	locked map[string]bool
}

type legacyOpenTask struct {
	cancel   context.CancelFunc
	progress int
	preview  *workspace.Doc
}

type legacyFile struct {
	format       kind.Format
	info         os.FileInfo
	word         *docx.Document
	book         *sheet.Workbook
	deck         *pptx.Presentation
	partial      bool
	textFormat   textformat.Format
	textEncoding textformat.Encoding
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
	case ".docx", ".docm":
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
	if s.legacy.locked[path] {
		return true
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
		return legacyFile{}, i18n.Error("legacy.document.notRegularFile")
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
			Password:             password,
			ReportUnknownRecords: strings.EqualFold(filepath.Ext(path), ".et"),
			Progress: func(p sheet.BIFFProgress) {
				if progress != nil {
					progress(int(p.Bytes * 100 / max(1, p.Total)))
				}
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
	case kind.FormatEncryptedOOXML:
		switch k, _ := kind.FromPath(path); k {
		case kind.DOC:
			got.word, err = docx.OpenWithPassword(ctx, path, password)
			got.format = kind.FormatDOCX
		case kind.XLS:
			got.book, err = sheet.OpenWithPassword(ctx, path, password)
			got.format = kind.FormatXLSX
		case kind.PPT:
			got.deck, err = pptx.OpenWithPassword(ctx, path, password)
			got.format = kind.FormatPPTX
		default:
			err = workspace.ErrUnsupported
		}
	case kind.FormatPDF:
		// Use the ordinary PDF open path, including password handling.
	case kind.FormatCFB:
		err = i18n.Error("legacy.document.noSupportedStream")
	case kind.FormatRTF, kind.FormatHTML, kind.FormatText:
		got.word, got.textFormat, got.textEncoding, err = textformat.OpenAs(path, legacyTextFormat(format))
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

func legacyTextFormat(format kind.Format) textformat.Format {
	switch format {
	case kind.FormatRTF:
		return textformat.RTF
	case kind.FormatHTML:
		return textformat.HTML
	default:
		return textformat.TXT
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
		var editor *docview.Editor
		if err == nil && result.word != nil {
			word = &wordDocument{
				origin: result.info, textFormat: result.textFormat, textEncoding: result.textEncoding,
				review: wordReviewState{mode: wordLayout.Markup},
			}
			options := wordLayout.Options{Revisions: wordLayout.Markup}
			if post != nil && !retry {
				options.OnPage = func(index int, page wordLayout.Page) {
					if index != 0 {
						return
					}
					dispatch(func() {
						if s.legacy.tasks[path] != task {
							return
						}
						tab, openErr := s.ws.OpenAs(path, kind.DOC)
						if openErr == nil {
							word.firstPage = &page
							tab.Payload, tab.ConvertOnSave, tab.PartialContent = word, result.textFormat == textformat.Unknown, result.partial
							task.preview = tab
						}
					})
				}
			}
			editor = docview.New(result.word, docShaper{}, options)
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
			if task.preview != nil && s.ws.FindPath(path) != task.preview {
				return
			}
			if word != nil {
				word.firstPage, word.editor = nil, editor
			}
			s.finishLegacyOpen(path, password, result, word, err, retry)
		})
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) finishLegacyOpen(path, password string, file legacyFile, word *wordDocument, err error, retry bool) {
	switch {
	case errors.Is(err, legacycrypto.ErrPasswordRequired), errors.Is(err, legacycrypto.ErrWrongPassword), errors.Is(err, agile.ErrPassword):
		if retry {
			s.lockedOffice.message = i18n.T("legacy.document.invalidPassword")
		} else {
			if s.legacy.locked == nil {
				s.legacy.locked = make(map[string]bool)
			}
			s.legacy.locked[path] = true
			s.enqueueOfficePassword(path)
		}
		return
	case retry:
		s.advanceOfficePassword()
	}

	if err != nil {
		widget.Toast(i18n.T("legacy.document.openError", "error", err))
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
		widget.Toast(i18n.T("legacy.document.openError", "error", err))
		return
	}
	tab.ConvertOnSave, tab.PartialContent = file.textFormat == textformat.Unknown, file.partial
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
	if password != "" {
		s.officePasswords[tab] = password
	}
	s.addRecent(path)
}

func (s *Shell) drawLegacyProgress(c *ui.Context) {
	for path, task := range s.legacy.tasks {
		p := s.palette()
		ui.Row(c, func() {
			label(c, i18n.T("legacy.document.openProgress", "file", filepath.Base(path), "percent", i18n.FormatNumber(task.progress)), 12, p.Ink2)
		}, layout.H(26), layout.Middle(), layout.Pad(6)).Bg(p.Panel)
		break
	}
}

func legacySaveName(tab *workspace.Doc, ext string) string {
	return strings.TrimSuffix(tab.Title, filepath.Ext(tab.Title)) + ext
}

func promptLegacySave(tab *workspace.Doc, saveAs bool, ext string) bool {
	if tab.ConvertOnSave && !saveAs {
		widget.Toast(i18n.T("legacy.document.saveAsFormat", "extension", ext))
	}
	return saveAs || tab.ConvertOnSave
}
