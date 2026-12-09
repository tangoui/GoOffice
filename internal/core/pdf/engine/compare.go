package engine

import (
	"context"
	"image"
	"image/color"
	"math"
	"strings"
)

type PDFPageComparison struct {
	LeftText, RightText   string
	LeftImage, RightImage *image.RGBA
	Difference            *image.RGBA
	ChangedPixels         int
}

// ComparePDFPage compares a pair in page order. Missing pages have nil images.
func ComparePDFPage(ctx context.Context, left, right Doc, page int) (PDFPageComparison, error) {
	var result PDFPageComparison
	if page < 0 || page >= max(left.PageCount(), right.PageCount()) {
		return result, ErrPage
	}
	var err error
	result.LeftText, result.LeftImage, err = comparisonPage(ctx, left, page)
	if err != nil {
		return PDFPageComparison{}, err
	}
	result.RightText, result.RightImage, err = comparisonPage(ctx, right, page)
	if err != nil {
		return PDFPageComparison{}, err
	}
	a, b := result.LeftImage, result.RightImage
	var bounds image.Rectangle
	for _, img := range []*image.RGBA{a, b} {
		if img != nil {
			bounds = bounds.Union(img.Bounds())
		}
	}
	result.Difference = image.NewRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return PDFPageComparison{}, err
		}
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			point := image.Pt(x, y)
			inLeft := a != nil && point.In(a.Bounds())
			inRight := b != nil && point.In(b.Bounds())
			if inLeft != inRight || inLeft && a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				result.Difference.SetRGBA(x, y, color.RGBA{R: 214, G: 57, B: 71, A: 255})
				result.ChangedPixels++
			} else {
				result.Difference.SetRGBA(x, y, color.RGBA{R: 248, G: 248, B: 248, A: 255})
			}
		}
	}
	return result, nil
}

func comparisonPage(ctx context.Context, doc Doc, page int) (string, *image.RGBA, error) {
	if page >= doc.PageCount() {
		return "", nil, nil
	}
	text, err := doc.Text(ctx, page)
	if err != nil {
		return "", nil, err
	}
	w, h := doc.PageSize(page)
	scale := math.Min(1, 900/math.Max(w, h))
	preview, err := doc.Render(ctx, page, scale, RenderOpt{Annotations: true, MaxPixels: 810000})
	return strings.TrimSpace(strings.ReplaceAll(string(text.Runes), "\r\n", "\n")), preview, err
}
