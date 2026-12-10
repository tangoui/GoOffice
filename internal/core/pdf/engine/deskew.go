package engine

import (
	"context"
	"errors"
	"math"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// DeskewPages rotates page content around the center of each displayed page.
func DeskewPages(ctx context.Context, doc Doc, pages []int, clockwise float64) ([]byte, error) {
	if len(pages) == 0 || clockwise == 0 || math.IsNaN(clockwise) || math.Abs(clockwise) > 15 {
		return nil, errors.New("pdf: deskew angle must be within 15 degrees")
	}
	sn, cs := math.Sincos(-clockwise * math.Pi / 180)
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		for _, i := range pages {
			if err := ctx.Err(); err != nil {
				return err
			}
			g, err := d.geometry(i)
			if err != nil {
				return err
			}
			page := d.page(i)
			x, y := (g.left+g.right)/2, (g.bottom+g.top)/2
			matrix := structs.FPDF_FS_MATRIX{
				A: float32(cs), B: float32(sn), C: float32(-sn), D: float32(cs),
				E: float32(x - cs*x + sn*y), F: float32(y - sn*x - cs*y),
			}
			if _, err := d.worker.FPDFPage_TransFormWithClip(&requests.FPDFPage_TransFormWithClip{Page: page, Matrix: &matrix}); err != nil {
				return err
			}
			if _, err := d.worker.FPDFPage_TransformAnnots(&requests.FPDFPage_TransformAnnots{Page: page, Transform: matrix}); err != nil {
				return err
			}
		}
		return nil
	})
}
