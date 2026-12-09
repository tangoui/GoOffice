package shell

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/ofd"
	"gooffice/internal/core/pdf/cache"
	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/pdfview"
	"gooffice/internal/ui/theme"
	"gooffice/internal/ui/widget"
)

var sharedPDFEngine = sync.OnceValues(func() (engine.Engine, error) {
	start := time.Now()
	eng, err := engine.New(engine.Options{Interpreter: true})
	log.Printf("PDFium initialization: %s", time.Since(start))
	return eng, err
})

type pdfShell struct {
	post                                         func(func())
	images                                       *cache.Cache
	opening                                      map[string]bool
	locked                                       []string
	passwordOpen, passwordRetry, passwordPending bool
	password                                     string
	loads                                        sync.WaitGroup
	sessions                                     sync.Map
	pickImage                                    func() ([]byte, error)
	openURL                                      func(string) error
	signAfterOpen                                bool
	output                                       func(title, name string, folder bool) (string, error)
	conflict                                     *workspace.Doc
	conflictOpen, closeAfterSave                 bool
	print                                        func([]byte, int) error
	tools                                        pdfToolView
	ai                                           aiView
	markdownOutput                               func(string) (string, error)
	exportOutput                                 func(name, ext string) (string, error)
}

type pdfDocument struct {
	fixed     *ofd.Document
	exporting bool
	pdfview.View
	id                       string
	bytes                    int64
	renderer                 pdfRenderer
	renderError              string
	closed                   bool
	thumbOffset              float32
	thumbDrag                int
	thumbDragging            bool
	thumbY                   float32
	thumbDrop                int
	thumbs                   pdfRenderer
	findCancel               context.CancelFunc
	findFocus                bool
	findResultsQuery         string
	pageTexts                map[int]engine.PageText
	selectPage               int
	selectStart              engine.Point
	selecting                bool
	annotations              []pdfAnnotation
	annotationsRev           int
	filterType, filterAuthor string
	exportOpen               bool
	annotGesture             *pdfGesture
	annotDraft               *pdfAnnotation
	annotEditor              string
	inlineText               *pdfInlineText
	annotLinkType            string
	annotOpen                bool
	deleteAllAnnots          bool
	toolInk                  color.NRGBA
	toolWidth                float64
	panX, panY               float32
	panOrigin                geom.Point
	panning                  bool
	annotationFieldFocused   bool
	signature                pdfSignature
	stamp                    pdfStamp
	stampName                string
	stampOpen                bool
	pagesDialog              pdfPagesDialog
	printView                pdfPrintView
	geometryPending          bool
	geometryCancel           context.CancelFunc
	exportFormat             string
	infoOpen                 bool
	redact                   pdfRedactView
	advanced                 pdfAdvanced
	appearance               pdfAppearance
	conversion               pdfConvertView
	ownerPassword            string
}

func (s *Shell) BindRunner(runner *ui.Runner) {
	s.pdf.post = runner.Post
}

func (s *Shell) activePDF() *pdfDocument {
	d, _ := s.ws.Active().Payload.(*pdfDocument)
	return d
}

func (s *Shell) openPDF(filename string) {
	path, err := filepath.Abs(filename)
	if err != nil {
		widget.Toast("打开失败：" + err.Error())
		return
	}
	if d := s.ws.FindPath(path); d != nil && d.Payload != nil {
		s.ws.Activate(d.ID)
		s.addRecent(path)
		return
	}
	if s.pdf.opening[path] {
		return
	}
	if s.pdf.opening == nil {
		s.pdf.opening = make(map[string]bool)
		s.pdf.images = cache.New(144 << 20)
	}
	s.tryOpenPDF(path, "", false)
}

func (s *Shell) tryOpenPDF(path, password string, retry bool) {
	s.pdf.opening[path] = true
	post := s.pdf.post
	work := func() {
		view, err := loadFixedLayout(path, password, post != nil)
		if view != nil {
			s.pdf.sessions.Store(view.Session, struct{}{})
		}
		complete := func() {
			delete(s.pdf.opening, path)
			if retry {
				s.pdf.passwordPending = false
				s.pdf.password = ""
				if !s.pdf.passwordOpen {
					s.finishPDFPassword()
					if view != nil {
						s.pdf.sessions.Delete(view.Session)
						_ = view.Session.Close()
					}
					return
				}
			}
			if errors.Is(err, engine.ErrPassword) {
				if retry {
					s.pdf.passwordRetry = true
				} else {
					s.pdf.locked = append(s.pdf.locked, path)
					s.pdf.passwordOpen = true
				}
				return
			}
			if retry {
				s.finishPDFPassword()
			}
			if err != nil {
				widget.Toast("打开失败：" + err.Error())
				return
			}
			doc, err := s.ws.OpenAs(path, kind.PDF)
			if err != nil {
				s.pdf.sessions.Delete(view.Session)
				_ = view.Session.Close()
				widget.Toast("打开失败：" + err.Error())
				return
			}
			view.id = doc.ID
			doc.Payload = view
			s.addRecent(path)
			if s.pdf.signAfterOpen && view.fixed == nil {
				s.pdf.signAfterOpen = false
				s.initPDFSignature(view)
			}
		}
		if post == nil {
			complete()
		} else {
			post(complete)
		}
	}
	if post == nil {
		work()
	} else {
		s.pdf.loads.Go(work)
	}
}

func loadPDF(path, password string, quick bool) (*pdfDocument, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	eng, err := sharedPDFEngine()
	if err != nil {
		return nil, err
	}
	session, err := pdfview.Open(context.Background(), eng, path, password)
	if err != nil {
		return nil, err
	}
	doc := &pdfDocument{View: pdfview.View{Session: session}, bytes: st.Size(), renderer: pdfRenderer{previous: make(map[int]cache.Key)}}
	load := doc.LoadPages
	if quick {
		load = doc.LoadFirstPage
	}
	if err := load(); err != nil {
		_ = session.Close()
		return nil, err
	}
	doc.geometryPending = quick && len(doc.Sizes) > 1
	return doc, nil
}

func (s *Shell) finishPDFPassword() {
	s.pdf.locked = s.pdf.locked[1:]
	s.pdf.passwordOpen = len(s.pdf.locked) != 0
	s.pdf.passwordRetry = false
	s.pdf.password = ""
}

func (s *Shell) drawPDFPassword(c *ui.Context) {
	if len(s.pdf.locked) == 0 {
		return
	}
	path := s.pdf.locked[0]
	submit := func() bool {
		if !s.pdf.passwordPending {
			s.pdf.passwordPending = true
			s.tryOpenPDF(path, s.pdf.password, true)
		}
		return false
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: "输入密码", Width: 420, OK: "打开",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, filepath.Base(path), 13, s.palette().Ink2)
				entry := ui.Input(c, &s.pdf.password).Password().A11yLabel("打开密码").Placeholder("打开密码").Layout(layout.Self(layout.AlignStretch))
				if entry.Submitted() {
					submit()
				}
				if s.pdf.passwordRetry {
					label(c, "密码不正确，请重试", 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: submit,
	}, &s.pdf.passwordOpen)
	if !s.pdf.passwordOpen && len(s.pdf.locked) != 0 && s.pdf.locked[0] == path && !s.pdf.passwordPending {
		s.finishPDFPassword()
	}
}

func (s *Shell) ClosePDFs() {
	s.cancelPDFTool()
	if s.pdf.ai.cancel != nil {
		s.pdf.ai.cancel()
	}
	s.pdf.loads.Wait()
	for _, d := range s.ws.Docs() {
		s.releasePDF(d)
	}
	s.pdf.sessions.Range(func(k, _ any) bool {
		_ = k.(*pdfview.Session).Close()
		s.pdf.sessions.Delete(k)
		return true
	})
}

func (s *Shell) releasePDF(d *workspace.Doc) {
	if view, ok := d.Payload.(*pdfDocument); ok {
		view.closed = true
		if view.conversion.cancel != nil {
			view.conversion.cancel()
		}
		view.renderer.queue.stop()
		if view.geometryCancel != nil {
			view.geometryCancel()
		}
		view.thumbs.queue.stop()
		if view.findCancel != nil {
			view.findCancel()
		}
		s.pdf.images.Purge(view.id)
		_ = view.Session.Close()
		s.pdf.sessions.Delete(view.Session)
		d.Payload = nil
	}
}

func (s *Shell) drawPDF(c *ui.Context, doc *workspace.Doc, view *pdfDocument) {
	view.annotationFieldFocused = false
	p := s.palette()
	left, right, _ := s.paperGeometry(c.Size().W, doc.Kind)
	height := c.Size().H - theme.TabBarHeight - theme.MenuBarHeight - theme.StatusBarHeight
	if !s.collapsed {
		height -= theme.RibbonHeight
	}
	ui.Row(c, func() {
		if left > 0 {
			s.drawPDFSide(c, view, left)
		}
		ui.Column(c, func() {
			deskHeight := height
			if view.advanced.editing {
				deskHeight -= 39
				s.drawPDFOriginalTextBar(c, view)
			}
			ui.StackBox(c, func() {
				s.drawPDFDesk(c, view, c.Size().W-left-right, deskHeight, doc.Zoom, view.Dual)
			}, layout.Grow(1), layout.MinW(0), layout.MinH(0))
		}, layout.Grow(1), layout.MinW(0), layout.MinH(0))
		if right > 0 {
			s.drawPDFProperties(c, view, right)
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel)
	s.drawPDFAnnotDialog(c, view)
	s.drawPDFExport(c, view)
	s.drawPDFSignature(c, view)
	s.drawPDFStamp(c, view)
	s.drawPDFPageDialogs(c, view)
	s.drawPDFInfoDialog(c, view)
	s.drawPDFRedactionDialogs(c, view)
	s.drawPDFAdvanced(c, view)
	s.drawPDFAppearanceDialogs(c, view)
	s.drawPDFConversion(c, view)
}

func (s *Shell) drawPDFReading(c *ui.Context, doc *workspace.Doc, view *pdfDocument) {
	ui.StackBox(c, func() {
		zoom := int(math.Round(float64(min(820, c.Size().W*.92)) / 6))
		s.drawPDFDesk(c, view, c.Size().W, c.Size().H, zoom, false)
		ui.Row(c, func() {
			label(c, "阅读模式 · 滚动翻页 · Esc 退出", 12, s.palette().Panel)
		}, layout.Abs(layout.Unset, layout.Unset, 18, 18), layout.Pad(8)).Bg(s.palette().Ink).Radius(6)
	}, layout.Fill())
}

func (s *Shell) drawPDFDesk(c *ui.Context, view *pdfDocument, width, height float32, zoom int, dual bool) {
	p := s.palette()
	bg := p.Desk
	if view.Reading {
		bg = color.NRGBA{R: 43, G: 45, B: 49, A: 255}
	}
	view.Place(width, height, zoom, dual)
	if !view.HasJump {
		view.SetScroll(view.ScrollX, view.ScrollY)
	}
	pages := view.Layout.Visible(view.ScrollY, height, 1)
	pixelScale := c.PixelScale()
	s.requestPDFImages(view, pages, pixelScale)
	ui.Key(c, view.id, func() {
		scroll := ui.Scroll(c, func() {
			ui.StackBox(c, func() {
				for _, i := range pages {
					pb := view.Layout.Pages[i]
					img := s.pdfImage(view, i)
					ui.Key(c, i, func() {
						box := ui.Div(c, layout.Abs(pb.X, pb.Y, layout.Unset, layout.Unset), layout.Size(pb.W, pb.H)).Bg(p.Paper)
						if img != nil {
							box.Semantics(a11y.RoleImage, fmt.Sprintf("PDF 第 %d 页", i+1))
						}
						box.Paint(func(l *paint.List, r geom.Rect) {
							paintPDFPaperEdge(l, r)
							if img != nil {
								drawPDFBitmap(l, img, r, pixelScale)
							}
							s.paintPDFText(l, view, pb, r)
							s.paintPDFAnnots(l, view, pb, r)
						})
						s.interactPDFPage(c, view, pb, box)
					})
				}
				s.drawPDFInlineText(c, view)
			}, layout.Size(view.Layout.Width, view.Layout.Height), layout.Shrink(0))
		}, layout.Grow(1), layout.MinW(0), layout.MinH(0)).Both()
		scroll.Bg(bg)
		if view.HasJump {
			view.HasJump = false
			y := view.JumpY()
			scroll.ScrollTo(float64(view.ScrollX), float64(y))
			view.SetScroll(view.ScrollX, y)
			c.Invalidate()
		}
		s.handlePDFPan(c, view, scroll)
		x, y := scroll.Offset()
		if float32(x) != view.ScrollX || float32(y) != view.ScrollY {
			view.SetScroll(float32(x), float32(y))
			c.Invalidate()
		}
	})
	if view.FindOpen && !view.Reading {
		s.drawPDFFind(c, view, width)
	}
	if view.renderError != "" {
		widget.Toast(view.renderError)
		view.renderError = ""
	}
}

func (s *Shell) drawPDFInfo(c *ui.Context, view *pdfDocument, width float32) {
	p := s.palette()
	ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
	ui.Column(c, func() {
		s.drawPDFToolOptions(c, view)
		label(c, "文档信息", 11.5, p.Ink3).Layout(layout.PadSE(10, 12, 12))
		ui.Column(c, func() {
			fields := [][2]string{{"标题", view.Metadata.Title}, {"作者", view.Metadata.Author}, {"页数", fmt.Sprintf("%d 页", len(view.Sizes))}, {"生成工具", view.Metadata.Producer}}
			if !view.Metadata.Created.IsZero() {
				fields = append(fields, [2]string{"创建于", view.Metadata.Created.Local().Format("2006-01-02 15:04")})
			}
			for _, f := range fields {
				ui.Row(c, func() {
					label(c, f[0], 12, p.Ink3).Layout(layout.W(65))
					label(c, strings.TrimSpace(f[1]), 12, p.Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
				}, layout.Gap(8), layout.Middle())
			}
		}, layout.PadVH(8, 12), layout.Gap(8))
		if view.fixed != nil {
			s.drawOFDSignatures(c, view.fixed)
			return
		}
		ui.Column(c, func() {
			ui.Text(c, "点页面上的高亮、下划线或便签，这里会显示颜色和评论。选“高亮”后拖选文字即可加高亮。").Size(12.5).Color(p.Ink2).LineHeight(18).
				Layout(layout.W(width - 45))
			ui.Row(c, func() {
				for _, shortcut := range [][2]string{{"V", "选择"}, {"H", "抓手"}, {"N", "便签"}} {
					ui.Row(c, func() { label(c, shortcut[0], 11, p.Ink2).Code() }, layout.PadVH(2, 4)).Bg(p.Panel).Border(1, p.Line).Radius(4)
					label(c, shortcut[1], 12, p.Ink2)
				}
			}, layout.Gap(5), layout.Middle())
		}, layout.Pad(10), layout.Margin(geom.VH(5, 12)), layout.Gap(12)).Bg(p.Panel2).Radius(8)
	}, layout.W(width-1), layout.Shrink(0)).Bg(p.Panel)
}

func pdfStatus(doc *workspace.Doc, view *pdfDocument) (left, indicators []string) {
	state := "所有修改已保存"
	if view.fixed != nil {
		state = ofdStatus(view.fixed)
	} else if doc.Dirty {
		state = "有未保存的修改"
	}
	size := ""
	if view.Current < len(view.Sizes) {
		w, h := view.Sizes[view.Current][0], view.Sizes[view.Current][1]
		mm := 25.4 / 72
		size = fmt.Sprintf("%.0f × %.0f mm", w*mm, h*mm)
		if math.Abs(min(w, h)*mm-210) < 1 && math.Abs(max(w, h)*mm-297) < 1 {
			size = "A4"
		}
	}
	if view.bytes >= 1<<20 {
		size += fmt.Sprintf(" · %.1f MB", float64(view.bytes)/(1<<20))
	} else {
		size += fmt.Sprintf(" · %.0f KB", float64(view.bytes)/1024)
	}
	selection := "未选中"
	for _, a := range view.annotations {
		if a.ID == view.SelectedAnnot {
			selection = fmt.Sprintf("已选中：%s（第 %d 页）", pdfAnnotLabels[a.Type], a.page+1)
			break
		}
	}
	return []string{fmt.Sprintf("页面 %d / %d", view.Current+1, len(view.Sizes)), selection}, []string{state, size}
}

func pdfDeskTitle(c *ui.Context, title string, p theme.Palette) {
	label(c, title, 12, p.Ink).Weight(text.Weight(600))
}
