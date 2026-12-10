package engine

import (
	"context"
	"errors"

	"github.com/klippa-app/go-pdfium/requests"
)

// BlankPDFPages returns one-based pages with neither content objects nor annotations.
func BlankPDFPages(ctx context.Context, doc Doc) ([]int, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: blank page detection requires PDFium")
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	var blank []int
	for i := range d.count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page := d.page(i)
		objects, err := d.worker.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
		if err != nil {
			return nil, err
		}
		if objects.Count != 0 {
			continue
		}
		annots, err := d.worker.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: page})
		if err != nil {
			return nil, err
		}
		if annots.Count == 0 {
			blank = append(blank, i+1)
		}
	}
	return blank, nil
}
