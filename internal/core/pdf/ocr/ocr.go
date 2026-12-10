package ocr

import (
	"context"
	"errors"
	"image"
	"image/draw"
	"math"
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

func RenderRegion(ctx context.Context, doc engine.Doc, page int, region engine.Rect) (image.Image, error) {
	if page < 0 || page >= doc.PageCount() {
		return nil, engine.ErrPage
	}
	w, h := doc.PageSize(page)
	if !(region.Min.X >= 0 && region.Min.Y >= 0 && region.Max.X <= w && region.Max.Y <= h &&
		region.Max.X > region.Min.X && region.Max.Y > region.Min.Y) {
		return nil, errors.New("pdf: invalid OCR region")
	}
	im, err := doc.Render(ctx, page, 200.0/72, engine.RenderOpt{MaxPixels: 20_000_000, SkipCache: true})
	if err != nil {
		return nil, err
	}
	b := im.Bounds()
	sx, sy := float64(b.Dx())/w, float64(b.Dy())/h
	crop := image.Rect(
		b.Min.X+int(math.Floor(region.Min.X*sx)), b.Min.Y+int(math.Floor(region.Min.Y*sy)),
		b.Min.X+int(math.Ceil(region.Max.X*sx)), b.Min.Y+int(math.Ceil(region.Max.Y*sy)),
	).Intersect(b)
	out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	draw.Draw(out, out.Bounds(), im, crop.Min, draw.Src)
	return out, nil
}

func RecognizePicture(ctx context.Context, im image.Image, recognizer Recognizer, language string) (string, error) {
	lines, err := recognizer.Recognize(ctx, im, language)
	if err != nil {
		return "", err
	}
	text := make([]string, len(lines))
	for i, line := range lines {
		text[i] = line.Text
	}
	return strings.Join(text, "\n"), nil
}

func RecognizeRegion(ctx context.Context, doc engine.Doc, page int, region engine.Rect, recognizer Recognizer, language string) (string, error) {
	im, err := RenderRegion(ctx, doc, page, region)
	if err != nil {
		return "", err
	}
	return RecognizePicture(ctx, im, recognizer, language)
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
