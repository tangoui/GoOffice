package engine

import (
	"context"
	"errors"
	"image/color"
	"math"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// Graphic is a stroked or filled page path in displayed page coordinates.
type Graphic struct {
	Shape                    string
	From, To                 Point
	Color                    color.NRGBA
	Width                    float64
	RoundCap, Dashed, Filled bool
}

func AddPDFGraphic(ctx context.Context, doc Doc, index int, graphic Graphic) ([]byte, error) {
	if index < 0 || index >= doc.PageCount() {
		return nil, ErrPage
	}
	width, height := doc.PageSize(index)
	for _, point := range []Point{graphic.From, graphic.To} {
		if !(point.X >= 0 && point.Y >= 0 && point.X <= width && point.Y <= height) {
			return nil, errors.New("pdf: path must be inside the page")
		}
	}
	if !(graphic.Width > 0 && graphic.Width <= 100) || graphic.From == graphic.To || graphic.Color.A == 0 {
		return nil, errors.New("pdf: invalid path style")
	}
	points, closed := graphicPoints(graphic)
	if len(points) < 2 || (graphic.Filled && !closed) {
		return nil, errors.New("pdf: invalid path geometry")
	}
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		g, err := d.geometry(index)
		if err != nil {
			return err
		}
		page := d.page(index)
		start := g.toPDF(points[0])
		path, err := d.worker.FPDFPageObj_CreateNewPath(&requests.FPDFPageObj_CreateNewPath{X: float32(start.X), Y: float32(start.Y)})
		if err != nil {
			return err
		}
		ref := path.PageObject
		inserted := false
		defer func() {
			if !inserted {
				_, _ = d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: ref})
			}
		}()
		for _, p := range points[1:] {
			p = g.toPDF(p)
			if _, err := d.worker.FPDFPath_LineTo(&requests.FPDFPath_LineTo{PageObject: ref, X: float32(p.X), Y: float32(p.Y)}); err != nil {
				return err
			}
		}
		if closed {
			if _, err := d.worker.FPDFPath_Close(&requests.FPDFPath_Close{PageObject: ref}); err != nil {
				return err
			}
		}
		c := structs.FPDF_COLOR{R: uint(graphic.Color.R), G: uint(graphic.Color.G), B: uint(graphic.Color.B), A: uint(graphic.Color.A)}
		mode := enums.FPDF_FILLMODE_NONE
		if graphic.Filled {
			mode = enums.FPDF_FILLMODE_WINDING
			if _, err := d.worker.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{PageObject: ref, FillColor: c}); err != nil {
				return err
			}
		} else {
			stroke := float32(graphic.Width)
			if _, err := d.worker.FPDFPageObj_SetStrokeWidth(&requests.FPDFPageObj_SetStrokeWidth{PageObject: ref, StrokeWidth: stroke}); err != nil {
				return err
			}
			if _, err := d.worker.FPDFPageObj_SetStrokeColor(&requests.FPDFPageObj_SetStrokeColor{PageObject: ref, StrokeColor: c}); err != nil {
				return err
			}
			if graphic.RoundCap {
				if _, err := d.worker.FPDFPageObj_SetLineCap(&requests.FPDFPageObj_SetLineCap{PageObject: ref, LineCap: enums.FPDF_LINECAP_ROUND}); err != nil {
					return err
				}
			}
			if graphic.Dashed {
				if _, err := d.worker.FPDFPageObj_SetDashArray(&requests.FPDFPageObj_SetDashArray{PageObject: ref, DashArray: []float32{stroke * 3, stroke * 2}}); err != nil {
					return err
				}
			}
		}
		if _, err := d.worker.FPDFPath_SetDrawMode(&requests.FPDFPath_SetDrawMode{PageObject: ref, FillMode: mode, Stroke: !graphic.Filled}); err != nil {
			return err
		}
		if _, err := d.worker.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: ref}); err != nil {
			return err
		}
		inserted = true
		_, err = d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page})
		return err
	})
}

func graphicPoints(g Graphic) ([]Point, bool) {
	if g.Shape == "line" {
		return []Point{g.From, g.To}, false
	}
	b := normalizedRect(g.From, g.To)
	if b.empty() {
		return nil, false
	}
	left, top, right, bottom := b.Min.X, b.Min.Y, b.Max.X, b.Max.Y
	switch g.Shape {
	case "rect":
		return []Point{{left, top}, {right, top}, {right, bottom}, {left, bottom}}, true
	case "ellipse":
		const steps = 96
		points := make([]Point, steps)
		for i := range points {
			angle := 2 * math.Pi * float64(i) / steps
			points[i] = Point{(left+right)/2 + (right-left)*math.Cos(angle)/2, (top+bottom)/2 + (bottom-top)*math.Sin(angle)/2}
		}
		return points, true
	case "roundRect":
		r := min((right-left)/5, (bottom-top)/5)
		centers := []Point{{right - r, top + r}, {right - r, bottom - r}, {left + r, bottom - r}, {left + r, top + r}}
		points := make([]Point, 0, 36)
		for i, center := range centers {
			for j := 0; j <= 8; j++ {
				angle := (float64(i-1) + float64(j)/8) * math.Pi / 2
				points = append(points, Point{center.X + r*math.Cos(angle), center.Y + r*math.Sin(angle)})
			}
		}
		return points, true
	}
	return nil, false
}
