package engine

import (
	"errors"
	"fmt"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

func (d *pdfDoc) clipRedactPath(page requests.Page, index int, object references.FPDF_PAGEOBJECT, bounds Rect, marks []Rect) error {
	mode, err := d.worker.FPDFPath_GetDrawMode(&requests.FPDFPath_GetDrawMode{PageObject: object})
	if err != nil {
		return err
	}
	if mode.Stroke {
		return errors.New("a stroked path crosses the redaction boundary")
	}
	outlines, err := d.redactPathOutlines(object)
	if err != nil {
		return err
	}
	fill, err := d.worker.FPDFPageObj_GetFillColor(&requests.FPDFPageObj_GetFillColor{PageObject: object})
	if err != nil {
		return err
	}
	cells := []Rect{bounds}
	for _, mark := range marks {
		var outside []Rect
		for _, cell := range cells {
			outside = append(outside, subtractRect(cell, mark)...)
		}
		cells = outside
	}
	insert := index + 1
	for _, cell := range cells {
		var pieces [][]Point
		for _, outline := range outlines {
			if poly := clipToRect(outline, cell); len(poly) >= 3 {
				pieces = append(pieces, poly)
			}
		}
		if len(pieces) != 0 {
			if err := d.insertRedactPath(page, insert, mode.FillMode, fill.FillColor, pieces); err != nil {
				return err
			}
			insert++
		}
	}
	return nil
}

func (d *pdfDoc) redactPathOutlines(object references.FPDF_PAGEOBJECT) ([][]Point, error) {
	segments, err := d.worker.FPDFPath_CountSegments(&requests.FPDFPath_CountSegments{PageObject: object})
	if err != nil {
		return nil, err
	}
	matrix, err := d.worker.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: object})
	if err != nil {
		return nil, err
	}
	var outlines [][]Point
	for i := range segments.Count {
		seg, err := d.worker.FPDFPath_GetPathSegment(&requests.FPDFPath_GetPathSegment{PageObject: object, Index: i})
		if err != nil {
			return nil, err
		}
		typ, err := d.worker.FPDFPathSegment_GetType(&requests.FPDFPathSegment_GetType{PathSegment: seg.PathSegment})
		if err != nil {
			return nil, err
		}
		switch typ.Type {
		case enums.FPDF_SEGMENT_MOVETO:
			outlines = append(outlines, nil)
		case enums.FPDF_SEGMENT_LINETO:
		default:
			return nil, fmt.Errorf("a curved path crosses the redaction boundary (segment type %d)", typ.Type)
		}
		p, err := d.worker.FPDFPathSegment_GetPoint(&requests.FPDFPathSegment_GetPoint{PathSegment: seg.PathSegment})
		if err != nil {
			return nil, err
		}
		if len(outlines) == 0 {
			return nil, errors.New("path is missing its initial point")
		}
		last := len(outlines) - 1
		outlines[last] = append(outlines[last], transformPoint(matrix.Matrix, Point{float64(p.X), float64(p.Y)}))
	}
	return outlines, nil
}

func transformPoint(m structs.FPDF_FS_MATRIX, p Point) Point {
	return Point{float64(m.A)*p.X + float64(m.C)*p.Y + float64(m.E),
		float64(m.B)*p.X + float64(m.D)*p.Y + float64(m.F)}
}

func subtractRect(cell, cut Rect) []Rect {
	if !overlaps(cell, cut) {
		return []Rect{cell}
	}
	x0, x1 := max(cell.Min.X, cut.Min.X), min(cell.Max.X, cut.Max.X)
	y0, y1 := max(cell.Min.Y, cut.Min.Y), min(cell.Max.Y, cut.Max.Y)
	var out []Rect
	for _, r := range [...]Rect{
		{cell.Min, Point{x0, cell.Max.Y}},
		{Point{x1, cell.Min.Y}, cell.Max},
		{Point{x0, cell.Min.Y}, Point{x1, y0}},
		{Point{x0, y1}, Point{x1, cell.Max.Y}},
	} {
		if !r.empty() {
			out = append(out, r)
		}
	}
	return out
}

func clipToRect(poly []Point, r Rect) []Point {
	for _, edge := range []struct {
		value float64
		y     bool
		upper bool
	}{{r.Min.X, false, false}, {r.Max.X, false, true}, {r.Min.Y, true, false}, {r.Max.Y, true, true}} {
		if len(poly) == 0 {
			break
		}
		coord := func(p Point) float64 {
			if edge.y {
				return p.Y
			}
			return p.X
		}
		inside := func(v float64) bool {
			if edge.upper {
				return v <= edge.value
			}
			return v >= edge.value
		}
		var result []Point
		from := poly[len(poly)-1]
		for _, to := range poly {
			a, b := coord(from), coord(to)
			if inside(a) != inside(b) {
				t := (edge.value - a) / (b - a)
				result = append(result, Point{from.X + t*(to.X-from.X), from.Y + t*(to.Y-from.Y)})
			}
			if inside(b) {
				result = append(result, to)
			}
			from = to
		}
		poly = result
	}
	return poly
}

func (d *pdfDoc) insertRedactPath(page requests.Page, index int, fillMode enums.FPDF_FILLMODE, fill structs.FPDF_COLOR, pieces [][]Point) error {
	start := pieces[0][0]
	path, err := d.worker.FPDFPageObj_CreateNewPath(&requests.FPDFPageObj_CreateNewPath{X: float32(start.X), Y: float32(start.Y)})
	if err != nil {
		return err
	}
	obj := path.PageObject
	inserted := false
	defer func() {
		if !inserted {
			d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: obj})
		}
	}()
	for i, piece := range pieces {
		if i > 0 {
			if _, err := d.worker.FPDFPath_MoveTo(&requests.FPDFPath_MoveTo{PageObject: obj, X: float32(piece[0].X), Y: float32(piece[0].Y)}); err != nil {
				return err
			}
		}
		for _, p := range piece[1:] {
			if _, err := d.worker.FPDFPath_LineTo(&requests.FPDFPath_LineTo{PageObject: obj, X: float32(p.X), Y: float32(p.Y)}); err != nil {
				return err
			}
		}
		if _, err := d.worker.FPDFPath_Close(&requests.FPDFPath_Close{PageObject: obj}); err != nil {
			return err
		}
	}
	if _, err := d.worker.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{PageObject: obj, FillColor: fill}); err != nil {
		return err
	}
	if _, err := d.worker.FPDFPath_SetDrawMode(&requests.FPDFPath_SetDrawMode{PageObject: obj, FillMode: fillMode}); err != nil {
		return err
	}
	_, err = d.worker.FPDFPage_InsertObjectAtIndex(&requests.FPDFPage_InsertObjectAtIndex{Page: page, PageObject: obj, Index: index})
	inserted = err == nil
	return err
}
