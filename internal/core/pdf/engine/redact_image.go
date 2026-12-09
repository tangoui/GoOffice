package engine

import (
	"context"
	"errors"
	"math"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

func (d *pdfDoc) redactImage(ctx context.Context, object references.FPDF_PAGEOBJECT, rects []Rect) error {
	matrix, err := d.worker.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: object})
	if err != nil {
		return err
	}
	m := matrix.Matrix
	det := float64(m.A)*float64(m.D) - float64(m.B)*float64(m.C)
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return errors.New("invalid image matrix")
	}
	bitmap, err := d.worker.FPDFImageObj_GetBitmap(&requests.FPDFImageObj_GetBitmap{ImageObject: object})
	if err != nil {
		return err
	}
	defer d.worker.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bitmap.Bitmap})
	width, err := d.worker.FPDFBitmap_GetWidth(&requests.FPDFBitmap_GetWidth{Bitmap: bitmap.Bitmap})
	if err != nil {
		return err
	}
	height, err := d.worker.FPDFBitmap_GetHeight(&requests.FPDFBitmap_GetHeight{Bitmap: bitmap.Bitmap})
	if err != nil {
		return err
	}
	w, h := float64(width.Width), float64(height.Height)
	toPixel := func(p Point) Point {
		x, y := p.X-float64(m.E), p.Y-float64(m.F)
		u := (float64(m.D)*x - float64(m.C)*y) / det
		v := (float64(m.A)*y - float64(m.B)*x) / det
		return Point{u * w, (1 - v) * h}
	}
	fill := func(left, top, right, bottom int) error {
		if left >= right || top >= bottom {
			return nil
		}
		_, err := d.worker.FPDFBitmap_FillRect(&requests.FPDFBitmap_FillRect{
			Bitmap: bitmap.Bitmap, Left: left, Top: top, Width: right - left, Height: bottom - top, Color: 0xff000000,
		})
		return err
	}
	for _, r := range rects {
		if err := ctx.Err(); err != nil {
			return err
		}
		a, b := toPixel(r.Min), toPixel(r.Max)
		if m.B == 0 && m.C == 0 {
			left, right := pixelCover(a.X, b.X, width.Width)
			top, bottom := pixelCover(a.Y, b.Y, height.Height)
			if err := fill(left, top, right, bottom); err != nil {
				return err
			}
			continue
		}
		p, q := toPixel(Point{r.Min.X, r.Max.Y}), toPixel(Point{r.Max.X, r.Min.Y})
		poly := []Point{a, p, b, q}
		top, bottom := pixelCover(min(a.Y, b.Y, p.Y, q.Y), max(a.Y, b.Y, p.Y, q.Y), height.Height)
		for y := top; y < bottom; y++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			strip := clipToRect(poly, Rect{Point{0, float64(y)}, Point{w, float64(y + 1)}})
			if len(strip) == 0 {
				continue
			}
			x0, x1 := strip[0].X, strip[0].X
			for _, p := range strip[1:] {
				x0, x1 = min(x0, p.X), max(x1, p.X)
			}
			left, right := pixelCover(x0, x1, width.Width)
			if err := fill(left, y, right, y+1); err != nil {
				return err
			}
		}
	}
	_, err = d.worker.FPDFImageObj_SetBitmap(&requests.FPDFImageObj_SetBitmap{ImageObject: object, Bitmap: bitmap.Bitmap})
	return err
}

func pixelCover(a, b float64, size int) (int, int) {
	return int(max(0, min(float64(size), math.Floor(min(a, b))))),
		int(max(0, min(float64(size), math.Ceil(max(a, b)))))
}
