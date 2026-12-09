package shell

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	uiLayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/docview"
	"gooffice/internal/ui/layout"
	"gooffice/internal/ui/slidepaint"
)

// FidelityDocument shares the editors' headless pagination and painting paths.
// Render takes a zero-based page index and is valid for sequential use.
type FidelityDocument struct {
	Pages  int
	Text   string
	Render func(int) (image.Image, error)
}

func InspectFidelity(ctx context.Context, path string) (FidelityDocument, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".docx":
		return inspectWordFidelity(ctx, path)
	case ".xlsx":
		return inspectSheetFidelity(ctx, path)
	case ".pptx":
		return inspectSlideFidelity(ctx, path)
	default:
		return FidelityDocument{}, fmt.Errorf("unsupported office format %q", filepath.Ext(path))
	}
}

func inspectWordFidelity(ctx context.Context, path string) (FidelityDocument, error) {
	d, err := docx.Open(ctx, path)
	if err != nil {
		return FidelityDocument{}, err
	}
	view := &wordDocument{editor: docview.New(d, docShaper{}, layout.Options{Revisions: layout.Markup})}
	var extracted strings.Builder
	writeWordBlocks(&extracted, d.Body)
	return FidelityDocument{
		Pages: len(view.editor.Layout.Pages), Text: extracted.String(),
		Render: func(i int) (image.Image, error) {
			frame := wordPrintFrames(view, []int{i + 1}, false)[0]
			return renderWordPrintPage(frame, .8, false)
		},
	}, nil
}

func writeWordBlocks(out *strings.Builder, blocks []docx.Block) {
	for _, block := range blocks {
		switch node := block.(type) {
		case *docx.Paragraph:
			out.WriteString(node.Text())
			out.WriteByte('\n')
		case *docx.Table:
			for _, row := range node.Rows {
				for _, cell := range row.Cells {
					writeWordBlocks(out, cell.Blocks)
				}
			}
		}
	}
}

func inspectSheetFidelity(ctx context.Context, path string) (FidelityDocument, error) {
	book, err := sheet.Open(ctx, path)
	if err != nil {
		return FidelityDocument{}, err
	}
	view := newXLSDocument(nil, book)
	view.printView = xlsPrintView{rangeMode: xlsPrintBook, scaling: xlsNoFit, paper: xlsA4}
	view.refreshPrint()
	var extracted strings.Builder
	for _, ws := range book.Sheets() {
		rows, cols := ws.Bounds()
		extracted.WriteString(ws.Name())
		extracted.WriteByte('\n')
		if rows == 0 || cols == 0 {
			continue
		}
		ws.Iter(xlsRange(0, 0, rows-1, cols-1), func(_, _ int, cell sheet.Cell) bool {
			extracted.WriteString(xlsDisplay(cell.Value, book.Style(cell.StyleID).NumFmt))
			extracted.WriteByte('\n')
			return ctx.Err() == nil
		})
	}
	return FidelityDocument{
		Pages: len(view.printView.pages), Text: extracted.String(),
		Render: func(i int) (image.Image, error) {
			page := view.printView.pages[i]
			driver := ui.NewDriver(func(c *ui.Context) {
				ui.Div(c, uiLayout.Fill()).Bg(color.NRGBA{R: 255, G: 255, B: 255, A: 255}).
					Paint(func(l *paint.List, r geom.Rect) { paintXLSPrintPage(c, l, r, page, false, false, false) })
			}, ui.DriverOptions{Width: page.width, Height: page.height, Theme: NewTangoTheme(false, nil)})
			defer driver.Runner().Close()
			return driver.Settle(), nil
		},
	}, ctx.Err()
}

func inspectSlideFidelity(ctx context.Context, path string) (FidelityDocument, error) {
	pres, err := pptx.Open(ctx, path)
	if err != nil {
		return FidelityDocument{}, err
	}
	var extracted strings.Builder
	var slides []*pptx.Slide
	for _, slide := range pres.Slides {
		if !slide.Hidden {
			slides = append(slides, slide)
			writeSlideShapes(&extracted, slide.Shapes)
		}
	}
	w, h := slidepaint.SlideSize(pres)
	if w <= 0 || h <= 0 {
		return FidelityDocument{}, fmt.Errorf("invalid slide dimensions")
	}
	assets := make(map[string]image.Image)
	return FidelityDocument{
		Pages: len(slides), Text: extracted.String(),
		Render: func(i int) (image.Image, error) {
			scale := float32(math.Min(1, 1024/float64(max(w, h))))
			frame := wordPrintFrame{size: geom.Size{W: w * scale, H: h * scale}}
			frame.list.Background = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			slidepaint.Paint(&frame.list, slides[i], pres, scale, slidepaint.Opt{Assets: assets})
			return renderWordPrintPage(frame, 1, false)
		},
	}, nil
}

func writeSlideShapes(out *strings.Builder, shapes []pptx.Shape) {
	for _, shape := range shapes {
		switch node := shape.(type) {
		case *pptx.SpShape:
			writeSlideText(out, node.Text)
		case *pptx.Group:
			writeSlideShapes(out, node.Shapes)
		case *pptx.GraphicFrame:
			if node.Table != nil {
				for _, row := range node.Table.Rows {
					for _, cell := range row.Cells {
						writeSlideText(out, cell.Text)
					}
				}
			}
		}
	}
}

func writeSlideText(out *strings.Builder, body *dml.TextBody) {
	if body == nil {
		return
	}
	for _, para := range body.Paras {
		for _, run := range para.Runs {
			out.WriteString(run.Text)
		}
		out.WriteByte('\n')
	}
}
