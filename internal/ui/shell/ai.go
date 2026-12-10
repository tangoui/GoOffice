package shell

import (
	"context"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/convert/markdown"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

type aiView struct {
	path, output, failure string
	options               markdown.Options
	pending               bool
	cancel                context.CancelFunc
	preview               *image.RGBA
	word                  *wordDocument
	ppt                   *pptDocument
}

func (s *Shell) openAI() {
	tab := s.ws.Active()
	path := tab.Path
	s.pdf.ai.word, s.pdf.ai.ppt = nil, nil
	if s.xlsReady() {
		s.openXLSAI(s.activeXLS())
		return
	}
	s.pdf.ai.ppt = s.activePPT()
	if s.pdf.ai.ppt != nil {
		if path == "" {
			path = pptName(tab.Title)
		}
		s.pdf.ai.path = path
	}
	if v := s.activeDocument(); v != nil && v.editor != nil {
		s.pdf.ai.word = v
		if path == "" {
			path = wordDocumentDefaultName(tab.Title)
		}
		s.pdf.ai.path = path
	}
	s.ws.OpenPanel(kind.AI)
	if path != "" {
		s.convertAI(path)
	}
}

func (s *Shell) convertAI(path string) {
	a := &s.pdf.ai
	if a.cancel != nil {
		a.cancel()
	}
	if _, ok := kind.FromPath(path); !ok {
		widget.Toast(i18n.T("shell.ai.thisFormatIsnTSupportedYet"))
		return
	}
	word := a.word
	ppt := a.ppt
	if path != a.path {
		word, ppt = nil, nil
		a.word, a.ppt = nil, nil
	}
	if doc := s.ws.FindPath(path); doc != nil {
		if v, ok := doc.Payload.(*pptDocument); ok {
			ppt = v
			a.ppt = v
		}
		if view, ok := doc.Payload.(*wordDocument); ok && view.editor != nil {
			word = view
			a.word = view
		}
	}
	a.path, a.output, a.failure, a.pending, a.preview = path, "", "", true, nil
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	opts, post := a.options, s.pdf.post
	if ppt != nil {
		output, err := convertPPTSnapshot(ctx, ppt, opts)
		a.pending, a.output = false, output
		if err != nil {
			a.failure = err.Error()
		}
		if len(ppt.p.Slides) > 0 {
			a.preview = slidepaint.Thumbnail(ppt.p.Slides[0], ppt.p, 360, 203, slidepaint.Opt{})
		}
		return
	}
	if word != nil && word.editor != nil {
		output, aerr := convertWordSnapshot(ctx, word, func(ctx context.Context, snapshot string) (string, error) {
			return markdown.Convert(ctx, snapshot, opts)
		})
		a.pending, a.output = false, output
		if aerr != nil {
			a.failure = aerr.Error()
		}
		return
	}
	var active *pdfDocument
	if d := s.ws.FindPath(path); d != nil {
		active, _ = d.Payload.(*pdfDocument)
	}
	work := func() {
		var preview *image.RGBA
		var output string
		var err error
		if active != nil {
			err = active.Session.WithDoc(func(doc engine.Doc) error {
				output, err = markdown.PDF(ctx, doc, opts)
				if err == nil {
					preview, _ = doc.Render(ctx, 0, .71, engine.RenderOpt{Annotations: true, MaxPixels: 1_000_000})
				}
				return err
			})
		} else if k, _ := kind.FromPath(path); k == kind.PDF {
			eng, e := sharedPDFEngine()
			err = e
			if err == nil {
				doc, e := eng.Open(ctx, path, "")
				err = e
				if err == nil {
					defer doc.Close()
					output, err = markdown.PDF(ctx, doc, opts)
					if err == nil {
						preview, _ = doc.Render(ctx, 0, .71, engine.RenderOpt{Annotations: true, MaxPixels: 1_000_000})
					}
				}
			}
		} else {
			output, err = markdown.Convert(ctx, path, opts)
		}
		complete := func() {
			if ctx.Err() != nil {
				return
			}
			a.pending, a.output, a.preview = false, output, preview
			if err != nil {
				a.failure = err.Error()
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
		go work()
	}
}

func (s *Shell) pickAIFile() {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(kind.Home)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) > 0 {
		s.convertAI(paths[0])
	}
}

func (s *Shell) saveAI() {
	a := &s.pdf.ai
	if a.output == "" || s.pdf.markdownOutput == nil {
		return
	}
	name := strings.TrimSuffix(filepath.Base(a.path), filepath.Ext(a.path)) + ".md"
	path, err := s.pdf.markdownOutput(name)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".md") {
		path += ".md"
	}
	if err := atomicfile.Write(context.Background(), path, func(w io.Writer) error { _, err := io.WriteString(w, a.output); return err }); err != nil {
		widget.Toast(err.Error())
		return
	}
	widget.Toast(i18n.T("shell.ai.savedAs") + filepath.Base(path))
}

func (s *Shell) drawAI(c *ui.Context) {
	a := &s.pdf.ai
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() {
			ui.Row(c, func() { label(c, "MD", 9, white) }, layout.Size(26, 18), layout.Center(), layout.Middle()).Bg(p.Kind(kind.AI)).Radius(4)
			label(c, i18n.T("shell.ai.convertToAiReadableMarkdown"), 13.5, p.Ink).Weight(text.Weight(600))
			options := []ui.Option{}
			seen := make(map[string]bool)
			if a.path != "" {
				options = append(options, ui.Option{Label: filepath.Base(a.path), Value: a.path})
				seen[a.path] = true
			}
			for _, d := range s.ws.Docs() {
				if d.Path != "" && !seen[d.Path] {
					options = append(options, ui.Option{Label: d.Title, Value: d.Path})
					seen[d.Path] = true
				}
			}
			if len(options) > 0 {
				path := a.path
				if ui.Select(c, &path, options).A11yLabel(i18n.T("shell.ai.sourceFile")).Placeholder(i18n.T("shell.ai.sourceFile")).Width(230).Changed() {
					s.convertAI(path)
				}
			}
			if ui.Button(c, i18n.T("shell.ai.chooseFile")).Clicked() {
				s.pickAIFile()
			}
			ui.Div(c, layout.Grow(1))
			if ui.Button(c, i18n.T("shell.ai.saveAsMd")).Disabled(a.output == "" || a.pending).Clicked() {
				s.saveAI()
			}
			if ui.Button(c, i18n.T("shell.ai.copyAll")).Primary().Disabled(a.output == "" || a.pending).Clicked() {
				c.Window().WriteClipboard(a.output)
				widget.Toast(i18n.T("shell.ai.copiedReadyToPasteIntoAnAiTool"))
			}
		}, layout.H(41), layout.Middle(), layout.Gap(8), layout.PadVH(0, 12)).Bg(p.Panel)
		ui.Div(c, layout.H(1)).Bg(p.Line)
		ui.Row(c, func() {
			ui.Scroll(c, func() {
				if a.preview != nil {
					preview := a.preview
					w := min(420, c.Size().W/2-42)
					h := w * float32(preview.Bounds().Dy()) / float32(preview.Bounds().Dx())
					ui.Div(c, layout.Size(w, h)).Bg(p.Paper).Shadow(paperShadow()).Paint(func(l *paint.List, r geom.Rect) { l.DrawImage(preview, r, geom.Rad(0)) })
				} else if a.path != "" {
					label(c, filepath.Base(a.path), 14, p.Ink).Layout(layout.Pad(14))
				} else {
					label(c, i18n.T("shell.ai.dropAFileHereToOpenIt"), 13, p.Ink3).Layout(layout.Pad(14))
				}
			}, layout.Grow(1), layout.MinW(0), layout.MinH(0), layout.Pad(20), layout.AlignItems(layout.AlignCenter)).Bg(p.Desk)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			ui.Column(c, func() {
				ui.Row(c, func() {
					table, images := !a.options.PlainTables, !a.options.OmitImages
					changed := ui.Checkbox(c, i18n.T("shell.ai.keepTablesAsTables"), &table).Changed()
					changed = ui.Checkbox(c, i18n.T("shell.ai.convertChartsToText"), &images).Changed() || changed
					changed = ui.Checkbox(c, i18n.T("shell.ai.includeComments"), &a.options.IncludeAnnots).Changed() || changed
					changed = ui.Checkbox(c, i18n.T("shell.ai.includePageNumbers"), &a.options.PageMarkers).Changed() || changed
					if changed {
						a.options.PlainTables, a.options.OmitImages = !table, !images
						if a.path != "" {
							s.convertAI(a.path)
						}
					}
				}, layout.Gap(10), layout.PadVH(10, 14), layout.Middle())
				ui.Div(c, layout.H(1)).Bg(p.Line)
				preview := a.output
				if a.pending {
					preview = i18n.T("shell.ai.converting")
				} else if a.failure != "" {
					preview = a.failure
				}
				ui.Scroll(c, func() {
					label(c, preview, 12.5, p.Ink2).Code().Layout(layout.MinW(0))
				}, layout.Grow(1), layout.MinH(0), layout.PadVH(16, 18))
				ui.Div(c, layout.H(1)).Bg(p.Line)
				ui.Row(c, func() {
					label(c, fmt.Sprintf(i18n.T("shell.ai.characters"), utf8.RuneCountInString(a.output)), 12, p.Ink3)
					ui.Div(c, layout.Grow(1))
					label(c, i18n.T("shell.ai.convertsOnThisDeviceWithoutUsingOnlineServices"), 12, p.Ink3)
				}, layout.PadVH(10, 14), layout.Middle())
			}, layout.Grow(1), layout.MinW(0), layout.MinH(0), layout.Stretch()).Bg(p.Panel)
		}, layout.Grow(1), layout.MinH(0), layout.Stretch())
	}, layout.Grow(1), layout.MinH(0), layout.Stretch())
}
