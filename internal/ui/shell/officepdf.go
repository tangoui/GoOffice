package shell

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	convert "onepage-office/internal/core/convert/pdf"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) exportOfficeImages(doc *workspace.Doc) {
	if s.pdf.output == nil {
		return
	}
	folder, err := s.pdf.output(i18n.T("shell.filemenu.exportAsImages"), "", true)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	base := strings.TrimSuffix(doc.Title, filepath.Ext(doc.Title))
	dir, err := os.MkdirTemp(folder, base+"-")
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if err := s.writeOfficeImages(context.Background(), doc, filepath.Join(dir, base+".png")); err != nil {
		_ = os.Remove(dir)
		s.pdfDialogError(err)
		return
	}
	widget.Toast(dir)
}

func (s *Shell) writeOfficeImages(ctx context.Context, doc *workspace.Doc, path string) error {
	dir, err := os.MkdirTemp("", "onepage-office-images-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	pdf := filepath.Join(dir, "pages.pdf")
	if _, err := s.writeOfficePDFDocument(ctx, doc, pdf); err != nil {
		return err
	}
	eng, err := sharedPDFEngine()
	if err != nil {
		return err
	}
	source, err := eng.Open(ctx, pdf, "")
	if err != nil {
		return err
	}
	defer source.Close()
	_, err = convert.Convert(ctx, source, path, convert.Options{Kind: convert.Images, ImageFormat: "png"})
	return err
}

func (s *Shell) exportOfficePDF() {
	if s.pdf.output == nil {
		return
	}
	name := s.ws.Active().Title
	name = strings.TrimSuffix(name, filepath.Ext(name)) + ".pdf"
	path, err := s.pdf.output(i18n.T("shell.filemenu.exportAsPdf"), name, false)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if filepath.Ext(path) == "" {
		path += ".pdf"
	}
	s.saveOfficePDFPath(s.ws.Active(), path)
}

func (s *Shell) saveOfficePDFPath(source *workspace.Doc, path string) bool {
	path, err := filepath.Abs(path)
	if err != nil {
		s.pdfDialogError(err)
		return false
	}
	if s.ws.FindPath(path) != nil {
		widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
		return false
	}
	if view, ok := source.Payload.(*pdfDocument); ok && view.fixed != nil {
		s.exportFixedLayout(view, path, "PDF", func(doc engine.Doc, path string) error {
			return doc.Save(context.Background(), path)
		})
		return true
	}
	if _, err := s.writeOfficePDFDocument(context.Background(), source, path); err != nil {
		widget.Toast(i18n.T("shell.ofd.couldnTExport") + err.Error())
		return false
	}
	widget.Toast(i18n.T("shell.officepdf.pdfExported"))
	return true
}

func (s *Shell) writeOfficePDF(ctx context.Context, path string) (int, error) {
	return s.writeOfficePDFDocument(ctx, s.ws.Active(), path)
}

func (s *Shell) writeOfficePDFDocument(ctx context.Context, source *workspace.Doc, path string) (int, error) {
	var bitmap []byte
	var err error
	layers := make(map[int][]engine.TextOverlay)
	count := 0
	switch v := source.Payload.(type) {
	case *diagramDocument:
		data, err := diagramPDF(ctx, v)
		if err != nil {
			return 0, err
		}
		if err := atomicfile.Write(ctx, path, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
			return 0, err
		}
		return 1, nil
	case *wordDocument:
		if v.editor == nil {
			return 0, errors.New(i18n.T("shell.officepdf.theWordDocumentIsStillLoading"))
		}
		pages := v.editor.Layout.Pages
		count = len(pages)
		order := make([]int, count)
		for i, page := range pages {
			order[i] = i + 1
			for _, section := range [][]layout.Box{page.Header, page.Body, page.Footnotes, page.Footer} {
				layers[i] = append(layers[i], wordPDFText(section)...)
			}
		}
		bitmap, err = buildWordPrintPDF(ctx, wordPrintFrames(v, order, false), false)
	case *xlsDocument:
		if v.book == nil || v.calculating {
			return 0, errors.New(i18n.T("shell.officepdf.waitForTheWorkbookToFinishCalculating"))
		}
		if !v.commitBeforeSave() {
			return 0, errors.New(i18n.T("shell.officepdf.finishEditingTheCurrentCell"))
		}
		previous := v.printView
		v.printView = xlsPrintView{rangeMode: xlsPrintBook, scaling: xlsNoFit, paper: xlsA4}
		v.refreshPrint()
		pages := v.printView.pages
		v.printView = previous
		count = len(pages)
		for i, page := range pages {
			layers[i] = sheetPDFText(page)
		}
		bitmap, err = makeXLSPrintPDF(pages, true, false, false)
	case *pptDocument:
		if v.poster {
			count = 1
			bitmap, err = buildWordPrintPDF(ctx, []wordPrintFrame{posterFrame(v)}, false)
			layers[0] = slidePDFText(v.current().Shapes, 0, 0)
			break
		}
		frames := pptHandouts(v, 1, false)
		count = len(frames)
		p := 0
		for _, slide := range v.p.Slides {
			if slide.Hidden {
				continue
			}
			layers[p] = slidePDFText(slide.Shapes, 30, 30)
			p++
		}
		bitmap, err = buildWordPrintPDF(ctx, frames, false)
	default:
		return 0, errors.New(i18n.T("shell.officepdf.thisDocumentCanTBeExportedAsPdf"))
	}
	if err != nil {
		return 0, err
	}
	eng, err := compiledPDFEngine()
	if err != nil {
		return 0, err
	}
	doc, err := eng.OpenBytes(ctx, bitmap, "")
	if err != nil {
		return 0, err
	}
	defer doc.Close()
	for i := range layers {
		// System print maps image pixels to PDF dimensions.
		w, h := doc.PageSize(i)
		if _, ok := source.Payload.(*xlsDocument); ok {
			page := layers[i]
			for j := range page {
				r := &page[j].Bounds
				r.Min.X, r.Max.X = min(w-1, r.Min.X), min(w, r.Max.X)
				r.Min.Y, r.Max.Y = min(h-1, r.Min.Y), min(h, r.Max.Y)
			}
		}
	}
	data, err := engine.AddTextLayer(ctx, doc, layers)
	if err != nil {
		return 0, err
	}
	if err := atomicfile.Write(ctx, path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return 0, err
	}
	return count, nil
}

func wordPDFText(boxes []layout.Box) []engine.TextOverlay {
	var lines []engine.TextOverlay
	for _, b := range boxes {
		switch b := b.(type) {
		case layout.ParaBox:
			var text strings.Builder
			for _, r := range b.Runs {
				text.WriteString(r.Text)
			}
			runes := []rune(text.String())
			for _, l := range b.Lines {
				start, end := min(l.Start, len(runes)), min(l.End, len(runes))
				if end > start {
					lines = append(lines, pdfOverlay(string(runes[start:end]), b.X+l.X, b.Y+l.Y, l.Width, l.Height))
				}
			}
		case layout.TableBox:
			for _, cell := range b.Cells {
				lines = append(lines, wordPDFText(cell.Content)...)
			}
		case layout.TextBoxBox:
			lines = append(lines, wordPDFText(b.Content)...)
		}
	}
	return lines
}

func sheetPDFText(p xlsPrintPage) []engine.TextOverlay {
	var lines []engine.TextOverlay
	y := p.top
	for _, row := range p.rows {
		x := p.left
		for _, col := range p.columns {
			c := p.ws.Cell(row.index, col.index)
			var format string
			if p.book != nil {
				format = p.book.Style(c.StyleID).NumFmt
			}
			if text := xlsDisplay(c.Value, format); text != "" {
				lines = append(lines, pdfOverlay(text, float64(x+2), float64(y+1), float64(col.size*p.scale-4), float64(row.size*p.scale-2)))
			}
			x += col.size * p.scale
		}
		y += row.size * p.scale
	}
	return lines
}

func slidePDFText(shapes []pptx.Shape, x, y float64) []engine.TextOverlay {
	var lines []engine.TextOverlay
	for _, shape := range shapes {
		switch shape := shape.(type) {
		case *pptx.SpShape:
			if shape.Text == nil {
				continue
			}
			for _, p := range shape.Text.Paras {
				var t strings.Builder
				for _, r := range p.Runs {
					t.WriteString(r.Text)
				}
				if t.Len() != 0 {
					lines = append(lines, pdfOverlay(t.String(), x, y, min(510, float64(t.Len())*6), 10))
					y += 12
				}
			}
		case *pptx.Group:
			nested := slidePDFText(shape.Shapes, x, y)
			lines = append(lines, nested...)
			y += float64(len(nested)) * 12
		}
	}
	return lines
}

func pdfOverlay(text string, x, y, w, h float64) engine.TextOverlay {
	return engine.TextOverlay{Text: text, Bounds: engine.Rect{
		Min: engine.Point{X: x, Y: y}, Max: engine.Point{X: x + max(1, w), Y: y + max(1, h)},
	}}
}
