package engine

import (
	"context"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
)

// ImageRegions reports the displayed rectangles of page image objects.
func ImageRegions(ctx context.Context, doc Doc, index int) ([]Rect, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, nil
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	g, err := d.geometry(index)
	if err != nil {
		return nil, err
	}
	page := d.page(index)
	count, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return nil, err
	}
	var regions []Rect
	for i := range count.Count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		obj, err := d.worker.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return nil, err
		}
		kind, err := d.worker.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: obj.PageObject})
		if err != nil {
			return nil, err
		}
		if kind.Type != enums.FPDF_PAGEOBJ_IMAGE {
			continue
		}
		b, err := d.worker.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: obj.PageObject})
		if err != nil {
			return nil, err
		}
		r := normalizedRect(g.fromPDF(float64(b.Left), float64(b.Bottom)), g.fromPDF(float64(b.Right), float64(b.Top)))
		r.Min.X, r.Min.Y = max(0, r.Min.X), max(0, r.Min.Y)
		r.Max.X, r.Max.Y = min(g.width, r.Max.X), min(g.height, r.Max.Y)
		if !r.empty() {
			regions = append(regions, r)
		}
	}
	return regions, nil
}
