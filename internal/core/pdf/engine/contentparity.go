package engine

import (
	"context"
	"errors"
	"math"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// PageContent adds native PDF page objects in display coordinates.
type PageContent struct {
	Bounds        Rect
	Text          string
	Rows, Columns int
	Whiteout      bool
}

func AddPageContent(ctx context.Context, doc Doc, index int, content PageContent) ([]byte, error) {
	if index < 0 || index >= doc.PageCount() {
		return nil, ErrPage
	}
	w, h := doc.PageSize(index)
	b := content.Bounds
	text := cleanOverlayText(content.Text)
	grid := content.Rows > 0 && content.Columns > 0
	if b.empty() || !encloses(Rect{Max: Point{w, h}}, b) || math.IsNaN(w+h) ||
		(content.Rows == 0) != (content.Columns == 0) || content.Rows < 0 || content.Columns < 0 ||
		content.Rows > 50 || content.Columns > 50 || (!grid && !content.Whiteout && text == "") {
		return nil, errors.New("pdf: invalid page content bounds or values")
	}
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		g, err := d.geometry(index)
		if err != nil {
			return err
		}
		p := d.page(index)
		if content.Whiteout {
			rect := normalizedRect(g.toPDF(b.Min), g.toPDF(b.Max))
			if err := d.insertPDFCover(p, rect, structs.FPDF_COLOR{R: 255, G: 255, B: 255, A: 255}); err != nil {
				return err
			}
		}
		if grid {
			if err := d.insertPDFGrid(p, g, b, content.Rows, content.Columns); err != nil {
				return err
			}
		}
		if text != "" {
			font, err := d.loadFallbackFont(text)
			if err != nil {
				return err
			}
			defer d.worker.FPDFFont_Close(&requests.FPDFFont_Close{Font: font})
			b.Max.Y = min(b.Max.Y, b.Min.Y+14)
			if err := d.appendTextRun(p, g, font, text, b, enums.FPDF_TEXTRENDERMODE_FILL); err != nil {
				return err
			}
		}
		_, err = d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: p})
		return err
	})
}

func (d *pdfDoc) insertPDFGrid(page requests.Page, geometry pageGeometry, bounds Rect, rows, columns int) error {
	var rules [][2]Point
	for i := 0; i <= rows; i++ {
		y := bounds.Min.Y + float64(i)*(bounds.Max.Y-bounds.Min.Y)/float64(rows)
		rules = append(rules, [2]Point{{bounds.Min.X, y}, {bounds.Max.X, y}})
	}
	for i := 0; i <= columns; i++ {
		x := bounds.Min.X + float64(i)*(bounds.Max.X-bounds.Min.X)/float64(columns)
		rules = append(rules, [2]Point{{x, bounds.Min.Y}, {x, bounds.Max.Y}})
	}
	_, err := d.insertPDFRules(page, geometry, rules)
	return err
}

func (d *pdfDoc) insertPDFRules(page requests.Page, geometry pageGeometry, rules [][2]Point) (references.FPDF_PAGEOBJECT, error) {
	start := geometry.toPDF(rules[0][0])
	path, err := d.worker.FPDFPageObj_CreateNewPath(&requests.FPDFPageObj_CreateNewPath{X: float32(start.X), Y: float32(start.Y)})
	if err != nil {
		return "", err
	}
	ref := path.PageObject
	inserted := false
	defer func() {
		if !inserted {
			d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: ref})
		}
	}()
	line := func(a, b Point) error {
		a, b = geometry.toPDF(a), geometry.toPDF(b)
		if _, err := d.worker.FPDFPath_MoveTo(&requests.FPDFPath_MoveTo{PageObject: ref, X: float32(a.X), Y: float32(a.Y)}); err != nil {
			return err
		}
		_, err := d.worker.FPDFPath_LineTo(&requests.FPDFPath_LineTo{PageObject: ref, X: float32(b.X), Y: float32(b.Y)})
		return err
	}
	for _, rule := range rules {
		if err := line(rule[0], rule[1]); err != nil {
			return "", err
		}
	}
	if _, err := d.worker.FPDFPageObj_SetStrokeColor(&requests.FPDFPageObj_SetStrokeColor{PageObject: ref, StrokeColor: structs.FPDF_COLOR{A: 255}}); err != nil {
		return "", err
	}
	if _, err := d.worker.FPDFPageObj_SetStrokeWidth(&requests.FPDFPageObj_SetStrokeWidth{PageObject: ref, StrokeWidth: 1}); err != nil {
		return "", err
	}
	if _, err := d.worker.FPDFPath_SetDrawMode(&requests.FPDFPath_SetDrawMode{PageObject: ref, Stroke: true}); err != nil {
		return "", err
	}
	_, err = d.worker.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: ref})
	inserted = err == nil
	return ref, err
}
