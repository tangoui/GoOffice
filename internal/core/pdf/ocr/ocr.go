package ocr

import (
	"context"
	"image"
	"strings"

	"onepage-office/internal/core/pdf/engine"
)

type Recognizer interface {
	Recognize(context.Context, image.Image, string) ([]engine.TextOverlay, error)
}

type Options struct {
	Language string
	Pages    []int
	SkipText bool
	Progress func(page, total int)
}

// RecognizePDF returns a copy with invisible text and leaves the input available.
func RecognizePDF(ctx context.Context, doc engine.Doc, recognizer Recognizer, opt Options) ([]byte, error) {
	pages := opt.Pages
	if len(pages) == 0 {
		pages = make([]int, doc.PageCount())
		for i := range pages {
			pages[i] = i
		}
	}
	layers := make(map[int][]engine.TextOverlay, len(pages))
	for i, n := range pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if n < 0 || n >= doc.PageCount() {
			return nil, engine.ErrPage
		}
		if opt.Progress != nil {
			opt.Progress(i+1, len(pages))
		}
		if opt.SkipText {
			p, err := doc.Text(ctx, n)
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(string(p.Runes)) != "" {
				continue
			}
		}
		im, err := doc.Render(ctx, n, 200.0/72, engine.RenderOpt{})
		if err != nil {
			return nil, err
		}
		lines, err := recognizer.Recognize(ctx, im, opt.Language)
		if err != nil {
			return nil, err
		}
		w, h := doc.PageSize(n)
		sx, sy := w/float64(im.Bounds().Dx()), h/float64(im.Bounds().Dy())
		for j := range lines {
			r := &lines[j].Bounds
			r.Min.X, r.Max.X = r.Min.X*sx, r.Max.X*sx
			r.Min.Y, r.Max.Y = r.Min.Y*sy, r.Max.Y*sy
		}
		layers[n] = lines
	}
	return engine.AddTextLayer(ctx, doc, layers)
}
