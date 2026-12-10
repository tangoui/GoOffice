package shell

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/history"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/docview"
	wordlayout "onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

type versionPreview struct {
	index, count int
	page         func(*ui.Context, int)
	close        func()
}

func (s *Shell) openHistoryPreview(doc *workspace.Doc, v history.Version) {
	dir, err := os.MkdirTemp("", "onepage-office-preview-*")
	if err != nil {
		widget.Toast(i18n.T("shell.version_preview.couldnTPreview") + err.Error())
		return
	}
	path := filepath.Join(dir, filepath.Base(doc.Path))
	ctx := context.Background()
	err = s.versions.Extract(ctx, doc.Path, v.ID, path)
	var preview *versionPreview
	if err == nil {
		password := s.officePasswords[doc]
		if v, ok := doc.Payload.(*pdfDocument); ok {
			password = v.Session.Password()
		}
		preview, err = loadVersionPreview(ctx, doc.Kind, path, password)
	}
	if err != nil {
		os.RemoveAll(dir)
		widget.Toast(i18n.T("shell.version_preview.couldnTPreview") + err.Error())
		return
	}
	closeSource := preview.close
	preview.close = func() {
		if closeSource != nil {
			closeSource()
		}
		os.RemoveAll(dir)
	}
	tab := s.ws.New(doc.Kind)
	tab.Title = doc.Title + " · " + historyTime(v.Time)
	tab.Payload = preview
}

func loadVersionPreview(ctx context.Context, k kind.Kind, path, password string) (*versionPreview, error) {
	p := &versionPreview{}
	switch k {
	case kind.DOC:
		var d *docx.Document
		var err error
		if strings.EqualFold(filepath.Ext(path), ".doc") {
			result, loadErr := loadLegacyFile(ctx, path, password, nil)
			d, err = result.word, loadErr
			if err == nil && d == nil {
				err = workspace.ErrUnsupported
			}
		} else {
			d, err = docx.OpenWithPassword(ctx, path, password)
		}
		if err != nil {
			return nil, err
		}
		v := &wordDocument{editor: docview.New(d, docShaper{}, wordlayout.Options{})}
		p.count = len(v.editor.Layout.Pages)
		p.page = imagePreview(func(index int) (image.Image, error) {
			page := wordPrintFrames(v, []int{index + 1}, false)[0]
			return renderWordPrintPage(page, 1, false)
		})
	case kind.PPT:
		d, err := pptx.OpenWithPassword(ctx, path, password)
		if err != nil {
			return nil, err
		}
		p.count = len(d.Slides)
		p.page = imagePreview(func(index int) (image.Image, error) {
			return slidepaint.Thumbnail(d.Slides[index], d, 960, 540, slidepaint.Opt{}), nil
		})
	case kind.XLS:
		book, err := sheet.OpenWithPassword(ctx, path, password)
		if err != nil {
			return nil, err
		}
		v := newXLSDocument(&workspace.Doc{Kind: kind.XLS}, book)
		v.openPrint()
		v.printView.rangeMode = xlsPrintBook
		v.refreshPrint()
		p.count = len(v.printView.pages)
		p.close = func() { _ = book.Close() }
		p.page = func(c *ui.Context, index int) {
			page := v.printView.pages[index]
			ui.Div(c, layout.Size(page.width, page.height), layout.Shrink(0)).Bg(color.NRGBA{R: 255, G: 255, B: 255, A: 255}).
				Shadow(paperShadow()).Paint(func(l *paint.List, r geom.Rect) {
				paintXLSPrintPage(c, l, r, page, true, true, false)
			})
		}
	case kind.PDF:
		eng, err := sharedPDFEngine()
		if err != nil {
			return nil, err
		}
		d, err := eng.Open(ctx, path, password)
		if err != nil {
			return nil, err
		}
		p.count = d.PageCount()
		p.close = func() { _ = d.Close() }
		p.page = imagePreview(func(index int) (image.Image, error) {
			return d.Render(ctx, index, 1, engine.RenderOpt{Annotations: true, MaxPixels: 4_000_000})
		})
	default:
		return nil, workspace.ErrUnsupported
	}
	return p, nil
}

func imagePreview(load func(int) (image.Image, error)) func(*ui.Context, int) {
	page := -1
	var im image.Image
	var err error
	return func(c *ui.Context, index int) {
		if page != index {
			page = index
			im, err = load(index)
		}
		if err != nil {
			ui.Text(c, i18n.T("shell.version_preview.couldnTPreview")+err.Error())
			return
		}
		width := min(c.Size().W-48, float32(im.Bounds().Dx()))
		height := width * float32(im.Bounds().Dy()) / float32(im.Bounds().Dx())
		ui.Image(c, im).Width(width).Height(height)
	}
}

func (s *Shell) drawVersionPreview(c *ui.Context, v *versionPreview) {
	p := s.palette()
	ui.Row(c, func() {
		label(c, i18n.T("shell.version_preview.versionHistoryReadOnly"), 13, p.Ink2).Layout(layout.Grow(1))
		if ui.Button(c, i18n.T("slides.show.previousPage")).Disabled(v.index == 0).Clicked() {
			v.index--
		}
		if ui.Button(c, i18n.T("slides.show.nextPage")).Disabled(v.index+1 >= v.count).Clicked() {
			v.index++
		}
	}, layout.H(42), layout.PadVH(0, 16), layout.Gap(8), layout.Middle()).Bg(p.Panel)
	ui.Scroll(c, func() {
		if v.count == 0 {
			label(c, i18n.T("shell.version_preview.noContentToPreview"), 13, p.Ink3)
			return
		}
		ui.Key(c, v.index, func() { v.page(c, v.index) })
	}, layout.Grow(1), layout.AlignItems(layout.AlignCenter), layout.Pad(20)).Bg(p.Desk)
}

func releaseVersionPreview(doc *workspace.Doc) {
	if v, ok := doc.Payload.(*versionPreview); ok {
		v.close()
		doc.Payload = nil
	}
}
